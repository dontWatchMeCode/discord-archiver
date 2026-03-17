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

func TestIngestRESTGuildChannelsCreatesGuildAndChannels(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`[
		{
			"id": "241169374768136193",
			"guild_id": "999999999999999999",
			"name": "general",
			"type": 0,
			"topic": "hello"
		},
		{
			"id": "241169374768136194",
			"name": "random",
			"type": 0
		}
	]`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/guilds/999999999999999999/channels", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest guild channels: %v", err)
	}
	if kind != "guild_channels" {
		t.Fatalf("expected guild_channels kind, got %s", kind)
	}
	if count != 2 {
		t.Fatalf("expected 2 ingested channels, got %d", count)
	}

	var guildCount int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM guilds WHERE id = ?", "999999999999999999").Scan(&guildCount); err != nil {
		t.Fatalf("count guilds: %v", err)
	}
	if guildCount != 1 {
		t.Fatalf("expected 1 guild row, got %d", guildCount)
	}

	var firstGuildID, secondGuildID string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT guild_id FROM channels WHERE id = ?", "241169374768136193").Scan(&firstGuildID); err != nil {
		t.Fatalf("load first channel guild id: %v", err)
	}
	if err := store.DB.QueryRowContext(context.Background(), "SELECT guild_id FROM channels WHERE id = ?", "241169374768136194").Scan(&secondGuildID); err != nil {
		t.Fatalf("load second channel guild id: %v", err)
	}
	if firstGuildID != "999999999999999999" || secondGuildID != "999999999999999999" {
		t.Fatalf("expected both channels to be linked to guild")
	}
}

func TestIngestRESTGuildProfileStoresGuildNameAndIcon(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`{
		"guild": {
			"id": "999999999999999999",
			"name": "My Server",
			"icon": "abc123"
		}
	}`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/guilds/999999999999999999/profile", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest guild profile: %v", err)
	}
	if kind != "guild_profile" {
		t.Fatalf("expected guild_profile kind, got %s", kind)
	}
	if count != 1 {
		t.Fatalf("expected 1 ingested guild, got %d", count)
	}

	var name, iconURL string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "999999999999999999").Scan(&name, &iconURL); err != nil {
		t.Fatalf("load guild metadata: %v", err)
	}
	if name != "My Server" {
		t.Fatalf("expected guild name to be stored, got %s", name)
	}
	if iconURL != "https://cdn.discordapp.com/icons/999999999999999999/abc123.png" {
		t.Fatalf("unexpected guild icon url: %s", iconURL)
	}
}

func TestMessageIngestionDoesNotOverwriteKnownGuildMetadata(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	observedAt := time.Now().UTC()

	profileBody := []byte(`{
		"guild": {
			"id": "987654321098765432",
			"name": "Guild Name",
			"icon": "iconhash"
		}
	}`)
	if _, _, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/guilds/987654321098765432/profile", profileBody, observedAt); err != nil {
		t.Fatalf("ingest guild profile: %v", err)
	}

	messageBody := []byte(`[
		{
			"id": "175928847299117063",
			"channel_id": "123456789012345678",
			"guild_id": "987654321098765432",
			"timestamp": "2024-01-02T03:04:05.000000+00:00",
			"content": "hello world",
			"author": {
				"id": "111111111111111111",
				"username": "archiver"
			},
			"attachments": []
		}
	]`)
	if _, err := service.IngestRESTMessages(context.Background(), "https://discord.com/api/v9/channels/123456789012345678/messages?limit=50", messageBody, observedAt.Add(time.Minute)); err != nil {
		t.Fatalf("ingest messages: %v", err)
	}

	var name, iconURL string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "987654321098765432").Scan(&name, &iconURL); err != nil {
		t.Fatalf("load guild metadata: %v", err)
	}
	if name != "Guild Name" {
		t.Fatalf("expected guild name to be preserved, got %s", name)
	}
	if iconURL != "https://cdn.discordapp.com/icons/987654321098765432/iconhash.png" {
		t.Fatalf("expected guild icon url to be preserved, got %s", iconURL)
	}
}

func TestIngestRESTGuildListStoresGuildNamesAndIcons(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`[
		{
			"id": "111111111111111111",
			"name": "Guild One",
			"icon": "iconone"
		},
		{
			"id": "222222222222222222",
			"name": "Guild Two",
			"icon": "icontwo"
		}
	]`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/users/@me/guilds", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest guild list: %v", err)
	}
	if kind != "user_guilds" {
		t.Fatalf("expected user_guilds kind, got %s", kind)
	}
	if count != 2 {
		t.Fatalf("expected 2 ingested guilds, got %d", count)
	}

	var name, iconURL string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "111111111111111111").Scan(&name, &iconURL); err != nil {
		t.Fatalf("load guild list metadata: %v", err)
	}
	if name != "Guild One" {
		t.Fatalf("expected guild name from users/@me/guilds, got %s", name)
	}
	if iconURL != "https://cdn.discordapp.com/icons/111111111111111111/iconone.png" {
		t.Fatalf("unexpected guild icon url from users/@me/guilds: %s", iconURL)
	}
}

func TestIngestRESTGuildsFromJSONFindsNestedGuildMetadata(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`{
		"guilds": [
			{
				"id": "333333333333333333",
				"name": "Nested Guild",
				"icon": "nestedicon"
			}
		],
		"other": {
			"guild": {
				"id": "444444444444444444",
				"name": "Profile Guild",
				"icon": "profileicon"
			}
		}
	}`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/some/unknown/endpoint", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest nested guild metadata: %v", err)
	}
	if kind != "guild_metadata" {
		t.Fatalf("expected guild_metadata kind, got %s", kind)
	}
	if count != 2 {
		t.Fatalf("expected 2 extracted guilds, got %d", count)
	}

	var countRows int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM guilds").Scan(&countRows); err != nil {
		t.Fatalf("count guild rows: %v", err)
	}
	if countRows != 2 {
		t.Fatalf("expected 2 guild rows, got %d", countRows)
	}
}
