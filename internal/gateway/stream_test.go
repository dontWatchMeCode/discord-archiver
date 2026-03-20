package gateway

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/ingest"
)

func TestStreamIngestsReadyTextFrame(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	processor := ingest.NewProcessor(slog.New(slog.NewTextHandler(io.Discard, nil)), ingest.NewService(store), 1, 16)
	stream := NewStream(slog.New(slog.NewTextHandler(io.Discard, nil)), processor, "wss://gateway.discord.gg/?v=9&encoding=json")
	payload := []byte(`{"t":"READY","d":{"guilds":[{"id":"123","properties":{"name":"Guild","icon":"iconhash"},"channels":[{"id":"456","name":"general","type":0}]}]}}`)
	frame := textFrame(payload)

	if err := stream.WriteServerBytes(frame, time.Now().UTC()); err != nil {
		t.Fatalf("write gateway bytes: %v", err)
	}
	processor.Close()

	var name, iconURL string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "123").Scan(&name, &iconURL); err != nil {
		t.Fatalf("query guild: %v", err)
	}
	if name != "Guild" {
		t.Fatalf("expected guild name, got %s", name)
	}
	if iconURL != "https://cdn.discordapp.com/icons/123/iconhash.png" {
		t.Fatalf("expected icon url, got %s", iconURL)
	}
	var channelName string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name FROM channels WHERE id = ?", "456").Scan(&channelName); err != nil {
		t.Fatalf("query channel: %v", err)
	}
	if channelName != "general" {
		t.Fatalf("expected channel name, got %s", channelName)
	}
}

func TestStreamIngestsReadyZlibFrame(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	processor := ingest.NewProcessor(slog.New(slog.NewTextHandler(io.Discard, nil)), ingest.NewService(store), 1, 16)
	stream := NewStream(slog.New(slog.NewTextHandler(io.Discard, nil)), processor, "wss://gateway.discord.gg/?v=9&encoding=json&compress=zlib-stream")
	payload := []byte(`{"t":"READY","d":{"guilds":[{"id":"789","properties":{"name":"Compressed Guild","icon_hash":"ziphash"}}]}}`)
	compressed := zlibSyncFlush(payload)

	if err := stream.WriteServerBytes(binaryFrame(compressed), time.Now().UTC()); err != nil {
		t.Fatalf("write compressed gateway bytes: %v", err)
	}
	processor.Close()

	var name, iconURL string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "789").Scan(&name, &iconURL); err != nil {
		t.Fatalf("query compressed guild: %v", err)
	}
	if name != "Compressed Guild" {
		t.Fatalf("expected compressed guild name, got %s", name)
	}
	if iconURL != "https://cdn.discordapp.com/icons/789/ziphash.png" {
		t.Fatalf("expected compressed guild icon, got %s", iconURL)
	}
}

func TestNextFrameUnmasksPayload(t *testing.T) {
	t.Parallel()

	payload := []byte(`{"t":"READY","d":{}}`)
	frame := maskedFrame(0x1, payload, [4]byte{1, 2, 3, 4})

	gotPayload, opcode, fin, consumed, ok, err := nextFrame(frame)
	if err != nil {
		t.Fatalf("next frame: %v", err)
	}
	if !ok {
		t.Fatal("expected complete frame")
	}
	if !fin {
		t.Fatal("expected final frame")
	}
	if opcode != 0x1 {
		t.Fatalf("expected text opcode, got %d", opcode)
	}
	if consumed != len(frame) {
		t.Fatalf("expected consumed bytes %d, got %d", len(frame), consumed)
	}
	if !bytes.Equal(gotPayload, payload) {
		t.Fatalf("expected unmasked payload %q, got %q", payload, gotPayload)
	}
}

func textFrame(payload []byte) []byte {
	return frameWithOpcode(0x1, payload)
}

func binaryFrame(payload []byte) []byte {
	return frameWithOpcode(0x2, payload)
}

func frameWithOpcode(opcode byte, payload []byte) []byte {
	var header []byte
	header = append(header, 0x80|opcode)
	if len(payload) < 126 {
		header = append(header, byte(len(payload)))
	} else if len(payload) <= 0xffff {
		header = append(header, 126)
		tmp := make([]byte, 2)
		binary.BigEndian.PutUint16(tmp, uint16(len(payload)))
		header = append(header, tmp...)
	} else {
		header = append(header, 127)
		tmp := make([]byte, 8)
		binary.BigEndian.PutUint64(tmp, uint64(len(payload)))
		header = append(header, tmp...)
	}
	return append(header, payload...)
}

func maskedFrame(opcode byte, payload []byte, maskKey [4]byte) []byte {
	var header []byte
	header = append(header, 0x80|opcode)
	if len(payload) < 126 {
		header = append(header, 0x80|byte(len(payload)))
	} else if len(payload) <= 0xffff {
		header = append(header, 0x80|126)
		tmp := make([]byte, 2)
		binary.BigEndian.PutUint16(tmp, uint16(len(payload)))
		header = append(header, tmp...)
	} else {
		header = append(header, 0x80|127)
		tmp := make([]byte, 8)
		binary.BigEndian.PutUint64(tmp, uint64(len(payload)))
		header = append(header, tmp...)
	}
	header = append(header, maskKey[:]...)

	masked := bytes.Clone(payload)
	for i := range masked {
		masked[i] ^= maskKey[i%len(maskKey)]
	}

	return append(header, masked...)
}

func zlibSyncFlush(payload []byte) []byte {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	_, _ = w.Write(payload)
	_ = w.Flush()
	_ = w.Close()
	return bytes.Clone(buf.Bytes())
}
