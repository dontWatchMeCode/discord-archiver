package gateway

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/dontWatchMeCode/discord-archiver/internal/ingest"
)

var zlibSuffix = []byte{0x00, 0x00, 0xff, 0xff}

type Stream struct {
	logger            *slog.Logger
	processor         *ingest.Processor
	url               string
	encoding          string
	compression       string
	frameBuffer       []byte
	messageBuffer     []byte
	compressedStream  []byte
	emittedPlainBytes int
	unsupportedLogged bool
}

func NewStream(logger *slog.Logger, processor *ingest.Processor, gatewayURL string) *Stream {
	encoding, compression := parseGatewayURL(gatewayURL)
	return &Stream{
		logger:      logger,
		processor:   processor,
		url:         gatewayURL,
		encoding:    encoding,
		compression: compression,
	}
}

func (s *Stream) WriteServerBytes(payload []byte, observedAt time.Time) error {
	if len(payload) == 0 {
		return nil
	}

	s.frameBuffer = append(s.frameBuffer, payload...)
	for {
		framePayload, opcode, fin, consumed, ok, err := nextFrame(s.frameBuffer)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		s.frameBuffer = s.frameBuffer[consumed:]

		switch opcode {
		case 0x1, 0x2, 0x0:
			s.logger.Debug("gateway frame", "opcode", opcode, "fin", fin, "payload_len", len(framePayload), "url", s.url)
			s.messageBuffer = append(s.messageBuffer, framePayload...)
			if fin {
				s.logger.Debug("gateway message complete", "message_len", len(s.messageBuffer), "url", s.url)
				if err := s.handleMessage(s.messageBuffer, observedAt); err != nil {
					return err
				}
				s.messageBuffer = s.messageBuffer[:0]
			}
		default:
			continue
		}
	}
}

func (s *Stream) handleMessage(message []byte, observedAt time.Time) error {
	if len(message) == 0 {
		return nil
	}

	eventName, _, eventErr := DecodeGatewayJSON(message)
	if eventErr == nil && eventName != "" {
		s.logger.Debug("decoded gateway event", "event", eventName, "url", s.url)
	}

	payloads, err := s.decodePayloads(message)
	if err != nil {
		return fmt.Errorf("decode gateway payload: %w", err)
	}

	for _, payload := range payloads {
		eventName, _, eventErr := DecodeGatewayJSON(payload)
		if eventErr == nil && eventName != "" {
			s.logger.Debug("decoded gateway event", "event", eventName, "url", s.url)
		}
		s.processor.EnqueueGatewayPayload(payload, observedAt)
	}

	return nil
}

func (s *Stream) decodePayloads(message []byte) ([][]byte, error) {
	if s.encoding != "json" && s.encoding != "" {
		s.logUnsupportedOnce("unsupported gateway encoding", "encoding", s.encoding)
		return nil, nil
	}

	switch s.compression {
	case "", "none":
		return [][]byte{bytes.Clone(message)}, nil
	case "zlib-stream":
		return s.decodeZlibStream(message)
	default:
		s.logUnsupportedOnce("unsupported gateway compression", "compression", s.compression)
		return nil, nil
	}
}

func (s *Stream) decodeZlibStream(message []byte) ([][]byte, error) {
	// Discord's zlib-stream transport keeps one logical compression stream open across
	// many websocket messages. We buffer compressed chunks until we see the flush
	// marker, then re-read the whole stream and emit only the newly decompressed tail.
	s.compressedStream = append(s.compressedStream, message...)
	s.logger.Debug("gateway zlib chunk", "chunk_len", len(message), "buffer_len", len(s.compressedStream), "url", s.url)
	if !bytes.Contains(message, zlibSuffix) && !bytes.HasSuffix(s.compressedStream, zlibSuffix) {
		return nil, nil
	}
	s.logger.Debug("gateway zlib flush marker", "buffer_len", len(s.compressedStream), "url", s.url)

	reader, err := zlib.NewReader(bytes.NewReader(s.compressedStream))
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, err
	}
	defer reader.Close()

	plain, err := io.ReadAll(reader)
	if err != nil {
		if !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return nil, err
		}
	}
	if len(plain) < s.emittedPlainBytes {
		return nil, fmt.Errorf("gateway decompressed output shrank unexpectedly")
	}
	if len(plain) == s.emittedPlainBytes {
		return nil, nil
	}

	delta := bytes.Clone(plain[s.emittedPlainBytes:])
	s.emittedPlainBytes = len(plain)
	return [][]byte{delta}, nil
}

func (s *Stream) logUnsupportedOnce(msg string, args ...any) {
	if s.unsupportedLogged {
		return
	}
	s.unsupportedLogged = true
	s.logger.Warn(msg, args...)
}

func parseGatewayURL(rawURL string) (string, string) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", ""
	}
	query := parsed.Query()
	encoding := strings.ToLower(query.Get("encoding"))
	compression := strings.ToLower(query.Get("compress"))
	if compression == "" {
		compression = strings.ToLower(query.Get("compression"))
	}
	return encoding, compression
}

func nextFrame(data []byte) ([]byte, byte, bool, int, bool, error) {
	// WebSocket frames start with FIN/opcode, then mask bit plus payload length,
	// followed by optional extended length and mask key bytes before the payload.
	if len(data) < 2 {
		return nil, 0, false, 0, false, nil
	}

	fin := data[0]&0x80 != 0
	opcode := data[0] & 0x0f
	masked := data[1]&0x80 != 0
	payloadLen := int(data[1] & 0x7f)
	index := 2

	switch payloadLen {
	case 126:
		if len(data) < index+2 {
			return nil, 0, false, 0, false, nil
		}
		payloadLen = int(binary.BigEndian.Uint16(data[index : index+2]))
		index += 2
	case 127:
		if len(data) < index+8 {
			return nil, 0, false, 0, false, nil
		}
		length := binary.BigEndian.Uint64(data[index : index+8])
		if length > 1<<31 {
			return nil, 0, false, 0, false, fmt.Errorf("gateway frame too large: %d", length)
		}
		payloadLen = int(length)
		index += 8
	}

	var maskKey []byte
	if masked {
		if len(data) < index+4 {
			return nil, 0, false, 0, false, nil
		}
		maskKey = data[index : index+4]
		index += 4
	}

	if len(data) < index+payloadLen {
		return nil, 0, false, 0, false, nil
	}

	payload := bytes.Clone(data[index : index+payloadLen])
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}

	return payload, opcode, fin, index + payloadLen, true, nil
}

type TapReadWriter struct {
	Inner     io.ReadWriter
	CloseFunc func() error
	OnRead    func([]byte) error
	OnWrite   func([]byte) error
}

func (t *TapReadWriter) Read(p []byte) (int, error) {
	n, err := t.Inner.Read(p)
	if n > 0 && t.OnRead != nil {
		if hookErr := t.OnRead(p[:n]); hookErr != nil {
			return n, hookErr
		}
	}
	return n, err
}

func (t *TapReadWriter) Write(p []byte) (int, error) {
	if len(p) > 0 && t.OnWrite != nil {
		if err := t.OnWrite(p); err != nil {
			return 0, err
		}
	}
	return t.Inner.Write(p)
}

func (t *TapReadWriter) Close() error {
	if t.CloseFunc != nil {
		return t.CloseFunc()
	}
	if closer, ok := t.Inner.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func DecodeGatewayJSON(payload []byte) (string, json.RawMessage, error) {
	var envelope struct {
		T string          `json:"t"`
		D json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return "", nil, err
	}
	return envelope.T, envelope.D, nil
}
