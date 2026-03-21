package ingest

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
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

func TestIngestRESTMessagesRefreshKeepsDownloadedAttachmentState(t *testing.T) {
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
	if _, err := store.DB.ExecContext(context.Background(), "UPDATE attachments SET downloaded_at = ?, sha256 = ?, download_attempted_at = ? WHERE id = ?", observedAt.Format(time.RFC3339Nano), "abc123", observedAt.Format(time.RFC3339Nano), "222222222222222222"); err != nil {
		t.Fatalf("mark attachment downloaded: %v", err)
	}

	if _, err := service.IngestRESTMessages(context.Background(), requestURL, body2, observedAt.Add(time.Minute)); err != nil {
		t.Fatalf("ingest refreshed attachment: %v", err)
	}

	var downloadedAt, sha256, attemptedAt sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), "SELECT downloaded_at, sha256, download_attempted_at FROM attachments WHERE id = ?", "222222222222222222").Scan(&downloadedAt, &sha256, &attemptedAt); err != nil {
		t.Fatalf("load attachment download state: %v", err)
	}
	if !downloadedAt.Valid || sha256.String != "abc123" || !attemptedAt.Valid {
		t.Fatalf("expected refreshed attachment to keep download state, got downloaded_at=%v sha256=%v attempted_at=%v", downloadedAt, sha256, attemptedAt)
	}
	var pending int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM attachments WHERE downloaded_at IS NULL").Scan(&pending); err != nil {
		t.Fatalf("count pending attachments: %v", err)
	}
	if pending != 0 {
		t.Fatalf("expected refreshed downloaded attachment to stay non-pending, got %d pending rows", pending)
	}
}

func TestIngestRESTMessagesRemovesAttachmentsMissingFromLatestPayload(t *testing.T) {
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
			"author": {"id": "111111111111111111", "username": "archiver"},
			"attachments": [
				{"id": "222222222222222222", "filename": "one.png", "url": "https://cdn.discordapp.com/attachments/example/one.png"},
				{"id": "333333333333333333", "filename": "two.png", "url": "https://cdn.discordapp.com/attachments/example/two.png"}
			]
		}
	]`)
	body2 := []byte(`[
		{
			"id": "175928847299117063",
			"channel_id": "123456789012345678",
			"timestamp": "2024-01-02T03:04:05.000000+00:00",
			"content": "hello world",
			"author": {"id": "111111111111111111", "username": "archiver"},
			"attachments": [
				{"id": "222222222222222222", "filename": "one.png", "url": "https://cdn.discordapp.com/attachments/example/one.png"}
			]
		}
	]`)

	if _, err := service.IngestRESTMessages(context.Background(), requestURL, body1, observedAt); err != nil {
		t.Fatalf("ingest first attachment set: %v", err)
	}
	if _, err := service.IngestRESTMessages(context.Background(), requestURL, body2, observedAt.Add(time.Minute)); err != nil {
		t.Fatalf("ingest second attachment set: %v", err)
	}

	var count int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM attachments WHERE message_id = ?", "175928847299117063").Scan(&count); err != nil {
		t.Fatalf("count attachments: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one attachment after removal, got %d", count)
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

	var name string
	var iconURL sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "999999999999999999").Scan(&name, &iconURL); err != nil {
		t.Fatalf("load guild metadata: %v", err)
	}
	if name != "My Server" {
		t.Fatalf("expected guild name to be stored, got %s", name)
	}
	if iconURL.Valid {
		t.Fatalf("expected guild profile ingestion to leave icon url empty, got %s", iconURL.String)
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

	var name string
	var iconURL sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "987654321098765432").Scan(&name, &iconURL); err != nil {
		t.Fatalf("load guild metadata: %v", err)
	}
	if name != "Guild Name" {
		t.Fatalf("expected guild name to be preserved, got %s", name)
	}
	if iconURL.Valid {
		t.Fatalf("expected guild icon url to remain empty without gateway data, got %s", iconURL.String)
	}
}

func TestIngestRESTResponseIgnoresUnrelatedPayloads(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`{
		"applications": [
			{"id": "356875221078245376", "name": "Overwatch", "icon": "appicon1"},
			{"id": "356875762940379136", "name": "World of Warcraft", "icon": "appicon2"}
		]
	}`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/applications/detectable", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest unrelated payload: %v", err)
	}
	if kind != "" {
		t.Fatalf("expected no ingestion kind, got %s", kind)
	}
	if count != 0 {
		t.Fatalf("expected no guilds extracted, got %d", count)
	}

	var rows int
	if err := store.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM guilds").Scan(&rows); err != nil {
		t.Fatalf("count guild rows: %v", err)
	}
	if rows != 0 {
		t.Fatalf("expected no guild rows from game entries, got %d", rows)
	}
}

func TestIngestRESTGuildListStoresGuildNameAndIcon(t *testing.T) {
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
		}
	]`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/users/@me/guilds", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest guild list: %v", err)
	}
	if kind != "user_guilds" {
		t.Fatalf("expected user_guilds kind, got %s", kind)
	}
	if count != 1 {
		t.Fatalf("expected 1 ingested guild, got %d", count)
	}

	var name string
	var iconURL sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), "SELECT name, icon_url FROM guilds WHERE id = ?", "111111111111111111").Scan(&name, &iconURL); err != nil {
		t.Fatalf("load guild list metadata: %v", err)
	}
	if name != "Guild One" {
		t.Fatalf("expected guild name from users/@me/guilds, got %s", name)
	}
	if !iconURL.Valid || iconURL.String != "https://cdn.discordapp.com/icons/111111111111111111/iconone.png" {
		t.Fatalf("unexpected guild icon url from users/@me/guilds: %v", iconURL)
	}
}

func TestIngestRESTCurrentUserStoresSelfUserID(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`{
		"id": "111111111111111111",
		"username": "self-user",
		"global_name": "Self User",
		"avatar": "avatarhash"
	}`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/users/@me", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest current user: %v", err)
	}
	if kind != "current_user" {
		t.Fatalf("expected current_user kind, got %s", kind)
	}
	if count != 1 {
		t.Fatalf("expected 1 ingested user, got %d", count)
	}

	var selfUserID string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT value FROM archive_meta WHERE key = ?", "self_user_id").Scan(&selfUserID); err != nil {
		t.Fatalf("load self user id: %v", err)
	}
	if selfUserID != "111111111111111111" {
		t.Fatalf("expected self user id to be stored, got %s", selfUserID)
	}
	var username string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT username FROM users WHERE id = ?", "111111111111111111").Scan(&username); err != nil {
		t.Fatalf("load current user: %v", err)
	}
	if username != "self-user" {
		t.Fatalf("expected current user username self-user, got %s", username)
	}
}

func TestIngestRESTChannelStoresDMRecipients(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	body := []byte(`{
		"id": "222222222222222222",
		"type": 1,
		"recipients": [
			{
				"id": "333333333333333333",
				"username": "friend",
				"global_name": "Best Friend",
				"avatar": "friendhash"
			}
		]
	}`)

	kind, count, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/channels/222222222222222222", body, time.Now().UTC())
	if err != nil {
		t.Fatalf("ingest dm channel: %v", err)
	}
	if kind != "channel" {
		t.Fatalf("expected channel kind, got %s", kind)
	}
	if count != 1 {
		t.Fatalf("expected 1 ingested channel, got %d", count)
	}

	var recipientID string
	if err := store.DB.QueryRowContext(context.Background(), "SELECT user_id FROM channel_recipients WHERE channel_id = ?", "222222222222222222").Scan(&recipientID); err != nil {
		t.Fatalf("load channel recipient: %v", err)
	}
	if recipientID != "333333333333333333" {
		t.Fatalf("expected recipient id 333333333333333333, got %s", recipientID)
	}
}

func TestGuildIconURLChangeResetsDownloadState(t *testing.T) {
	t.Parallel()

	store, err := archive.Open(context.Background(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	defer store.Close()

	service := NewService(store)
	observedAt := time.Date(2026, 3, 16, 12, 0, 0, 0, time.UTC)
	body1 := []byte(`[{"id":"111111111111111111","name":"Guild One","icon":"iconone"}]`)
	body2 := []byte(`[{"id":"111111111111111111","name":"Guild One","icon":"icontwo"}]`)

	if _, _, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/users/@me/guilds", body1, observedAt); err != nil {
		t.Fatalf("ingest first guild list: %v", err)
	}
	if _, err := store.DB.ExecContext(context.Background(), "UPDATE guild_icons SET downloaded_at = ?, sha256 = ?, download_attempted_at = ? WHERE guild_id = ?", observedAt.Format(time.RFC3339Nano), "guildhash", observedAt.Format(time.RFC3339Nano), "111111111111111111"); err != nil {
		t.Fatalf("mark guild icon downloaded: %v", err)
	}

	if _, _, err := service.IngestRESTResponse(context.Background(), "https://discord.com/api/v9/users/@me/guilds", body2, observedAt.Add(time.Minute)); err != nil {
		t.Fatalf("ingest updated guild list: %v", err)
	}

	var downloadedAt, sha256, attemptedAt sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), "SELECT downloaded_at, sha256, download_attempted_at FROM guild_icons WHERE guild_id = ?", "111111111111111111").Scan(&downloadedAt, &sha256, &attemptedAt); err != nil {
		t.Fatalf("load guild icon state: %v", err)
	}
	if downloadedAt.Valid || sha256.Valid || attemptedAt.Valid {
		t.Fatalf("expected changed guild icon to reset download state, got downloaded_at=%v sha256=%v attempted_at=%v", downloadedAt, sha256, attemptedAt)
	}
}

func TestUserAvatarURLChangeResetsDownloadState(t *testing.T) {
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
			"author": {"id": "111111111111111111", "username": "archiver", "avatar": "oldhash"},
			"attachments": []
		}
	]`)
	body2 := []byte(`[
		{
			"id": "175928847299117063",
			"channel_id": "123456789012345678",
			"timestamp": "2024-01-02T03:04:05.000000+00:00",
			"content": "hello world",
			"author": {"id": "111111111111111111", "username": "archiver", "avatar": "newhash"},
			"attachments": []
		}
	]`)

	if _, err := service.IngestRESTMessages(context.Background(), requestURL, body1, observedAt); err != nil {
		t.Fatalf("ingest first avatar: %v", err)
	}
	if _, err := store.DB.ExecContext(context.Background(), "UPDATE user_avatars SET downloaded_at = ?, sha256 = ?, download_attempted_at = ? WHERE user_id = ?", observedAt.Format(time.RFC3339Nano), "avatarhash", observedAt.Format(time.RFC3339Nano), "111111111111111111"); err != nil {
		t.Fatalf("mark user avatar downloaded: %v", err)
	}

	if _, err := service.IngestRESTMessages(context.Background(), requestURL, body2, observedAt.Add(time.Minute)); err != nil {
		t.Fatalf("ingest updated avatar: %v", err)
	}

	var downloadedAt, sha256, attemptedAt sql.NullString
	if err := store.DB.QueryRowContext(context.Background(), "SELECT downloaded_at, sha256, download_attempted_at FROM user_avatars WHERE user_id = ?", "111111111111111111").Scan(&downloadedAt, &sha256, &attemptedAt); err != nil {
		t.Fatalf("load user avatar state: %v", err)
	}
	if downloadedAt.Valid || sha256.Valid || attemptedAt.Valid {
		t.Fatalf("expected changed avatar to reset download state, got downloaded_at=%v sha256=%v attempted_at=%v", downloadedAt, sha256, attemptedAt)
	}
}
