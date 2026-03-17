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
					"url": "https://cdn.discordapp.com/attachments/example/image.png",
					"proxy_url": "https://media.discordapp.net/attachments/example/image.png",
					"content_type": "image/png"
				}
			]
		}
	]`)

	observedAt := time.Date(2026, 3, 16, 12, 0, 0, 0, time.UTC)
	count, err := service.IngestRESTMessages(context.Background(), "https://discord.com/api/v9/channels/123456789012345678/messages?limit=50", body, observedAt)
	if err != nil {
		t.Fatalf("ingest messages: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 ingested message, got %d", count)
	}

	count, err = service.IngestRESTMessages(context.Background(), "https://discord.com/api/v9/channels/123456789012345678/messages?limit=50", body, observedAt.Add(time.Minute))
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
}
