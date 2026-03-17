package ingest

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Roachbones/discordless/discordless-go/internal/archive"
)

func TestIngestRESTMessagesStoresMessageAndAvoidsDuplicateVersions(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`[
		{
			"id": "175928847299117063",
			"channel_id": "123456789012345678",
			"guild_id": "987654321098765432",
			"timestamp": "2024-01-02T03:04:05.000000+00:00",
			"edited_timestamp": null,
			"content": "hello world",
			"author": {
				"id": "111111111111111111",
				"username": "archiver",
				"global_name": "Archiver",
				"discriminator": "0001",
				"avatar": "avatarhash",
				"bot": false
			},
			"attachments": [
				{
					"id": "222222222222222222",
					"filename": "image.png",
					"url": "https://cdn.discordapp.com/attachments/example/image.png?ex=aaa&is=bbb&hm=ccc",
					"proxy_url": "https://media.discordapp.net/attachments/example/image.png",
					"content_type": "image/png"
				}
			]
		}
	]`)

	observedAt := time.Date(2026, 3, 16, 12, 0, 0, 0, time.UTC)
	count, err := service.IngestRESTMessages(context.Background(), "https://discord.com:443/api/v9/channels/123456789012345678/messages?limit=50", body, observedAt)
	if err != nil {
		t.Fatalf("ingest messages: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 ingested message, got %d", count)
	}

	count, err = service.IngestRESTMessages(context.Background(), "https://discord.com:443/api/v9/channels/123456789012345678/messages?limit=50", body, observedAt.Add(time.Minute))
	if err != nil {
		t.Fatalf("reingest messages: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 ingested message on reingest, got %d", count)
	}

	messageCount, err := store.Queries.GetMessageCount(context.Background())
	if err != nil {
		t.Fatalf("count messages: %v", err)
	}
	if messageCount != 1 {
		t.Fatalf("expected 1 stored message, got %d", messageCount)
	}

	var versionCount int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM message_versions WHERE message_id = ?", "175928847299117063").Scan(&versionCount); err != nil {
		t.Fatalf("count versions: %v", err)
	}
	if versionCount != 1 {
		t.Fatalf("expected 1 message version, got %d", versionCount)
	}

	var attachmentCount int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM attachments WHERE message_id = ?", "175928847299117063").Scan(&attachmentCount); err != nil {
		t.Fatalf("count attachments: %v", err)
	}
	if attachmentCount != 1 {
		t.Fatalf("expected 1 attachment, got %d", attachmentCount)
	}

	var storedURL, canonicalURL string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT url, canonical_url FROM attachments WHERE id = ?", "222222222222222222").Scan(&storedURL, &canonicalURL); err != nil {
		t.Fatalf("load attachment urls: %v", err)
	}
	if storedURL != "https://cdn.discordapp.com/attachments/example/image.png?ex=aaa&is=bbb&hm=ccc" {
		t.Fatalf("unexpected stored attachment url: %s", storedURL)
	}
	if canonicalURL != "https://cdn.discordapp.com/attachments/example/image.png" {
		t.Fatalf("unexpected canonical attachment url: %s", canonicalURL)
	}
}

func TestIngestRESTMessagesRefreshesAttachmentURLWithoutCreatingNewRow(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	observedAt := time.Date(2026, 3, 16, 12, 0, 0, 0, time.UTC)
	requestURL := "https://discord.com/api/v9/channels/123456789012345678/messages?limit=50"

	body1 := []byte(`[
		{
			"id": "175928847299117063",
			"channel_id": "123456789012345678",
			"timestamp": "2024-01-02T03:04:05.000000+00:00",
			"content": "hello world",
			"author": {
				"id": "111111111111111111",
				"username": "archiver"
			},
			"attachments": [
				{
					"id": "222222222222222222",
					"filename": "image.png",
					"url": "https://cdn.discordapp.com/attachments/example/image.png?ex=old&is=one&hm=sig1",
					"content_type": "image/png"
				}
			]
		}
	]`)

	body2 := []byte(`[
		{
			"id": "175928847299117063",
			"channel_id": "123456789012345678",
			"timestamp": "2024-01-02T03:04:05.000000+00:00",
			"content": "hello world",
			"author": {
				"id": "111111111111111111",
				"username": "archiver"
			},
			"attachments": [
				{
					"id": "222222222222222222",
					"filename": "image.png",
					"url": "https://cdn.discordapp.com/attachments/example/image.png?ex=new&is=two&hm=sig2",
					"content_type": "image/png"
				}
			]
		}
	]`)

	if _, err := service.IngestRESTMessages(context.Background(), requestURL, body1, observedAt); err != nil {
		t.Fatalf("ingest first attachment: %v", err)
	}
	if _, err := service.IngestRESTMessages(context.Background(), requestURL, body2, observedAt.Add(time.Minute)); err != nil {
		t.Fatalf("ingest refreshed attachment: %v", err)
	}

	var count int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM attachments WHERE id = ?", "222222222222222222").Scan(&count); err != nil {
		t.Fatalf("count attachments: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one attachment row after URL refresh, got %d", count)
	}

	var storedURL, canonicalURL string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT url, canonical_url FROM attachments WHERE id = ?", "222222222222222222").Scan(&storedURL, &canonicalURL); err != nil {
		t.Fatalf("load attachment urls: %v", err)
	}
	if storedURL != "https://cdn.discordapp.com/attachments/example/image.png?ex=new&is=two&hm=sig2" {
		t.Fatalf("expected latest signed attachment URL, got %s", storedURL)
	}
	if canonicalURL != "https://cdn.discordapp.com/attachments/example/image.png" {
		t.Fatalf("expected stable canonical URL, got %s", canonicalURL)
	}
}

func TestParseChannelMessagesURLAcceptsOptionalPort(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"https://discord.com/api/v9/channels/241169374768136193/messages?limit=11":      "241169374768136193",
		"https://discord.com:443/api/v9/channels/241169374768136193/messages?limit=11":  "241169374768136193",
		"https://www.discord.com/api/v10/channels/241169374768136193/messages?limit=11": "241169374768136193",
	}

	for input, want := range tests {
		got, ok := parseChannelMessagesURL(input)
		if !ok {
			t.Fatalf("expected URL to parse: %s", input)
		}
		if got != want {
			t.Fatalf("expected channel ID %s, got %s", want, got)
		}
	}

	if _, ok := parseChannelMessagesURL("https://cdn.discordapp.com/attachments/1/2/file.png"); ok {
		t.Fatalf("expected non-message URL to be rejected")
	}
}
