package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

func TestArchiveAPIEndpoints(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	seedArchive(t, store)

	server := httptest.NewServer(NewHandler(slog.Default(), store))
	t.Cleanup(server.Close)

	guildsResp := readJSON[[]tGuildSummary](t, server.URL+"/guilds")
	if len(guildsResp) != 1 {
		t.Fatalf("expected 1 guild, got %d", len(guildsResp))
	}
	if guildsResp[0].ID != "guild-1" {
		t.Fatalf("expected guild ID guild-1, got %q", guildsResp[0].ID)
	}

	channelsResp := readJSON[[]tChannelSummary](t, server.URL+"/channels?guild_id=guild-1")
	if len(channelsResp) != 1 {
		t.Fatalf("expected 1 channel, got %d", len(channelsResp))
	}
	if channelsResp[0].ID != "channel-1" {
		t.Fatalf("expected channel ID channel-1, got %q", channelsResp[0].ID)
	}

	messagesResp := readJSON[tListMessagesResponse](t, server.URL+"/channels/channel-1/messages?limit=1")
	if len(messagesResp.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messagesResp.Messages))
	}
	if messagesResp.Messages[0].ID != "message-2" {
		t.Fatalf("expected newest message first, got %q", messagesResp.Messages[0].ID)
	}
	if messagesResp.Messages[0].Content != "newest message" {
		t.Fatalf("expected latest content, got %q", messagesResp.Messages[0].Content)
	}
	if messagesResp.NextCursorCreatedAt == nil || messagesResp.NextCursorID == nil {
		t.Fatalf("expected pagination cursors when more results available")
	}

	msg := messagesResp.Messages[0]
	if msg.Author == nil {
		t.Fatalf("expected author data to be included")
	}
	if msg.Author.ID != "user-1" {
		t.Fatalf("expected author ID user-1, got %q", msg.Author.ID)
	}
	if msg.Author.Username == nil || *msg.Author.Username != "archiver" {
		t.Fatalf("expected author username archiver, got %v", msg.Author.Username)
	}
	if msg.Author.GlobalName == nil || *msg.Author.GlobalName != "Archiver" {
		t.Fatalf("expected author global name Archiver, got %v", msg.Author.GlobalName)
	}
	if msg.Author.AvatarURL == nil || *msg.Author.AvatarURL != "https://cdn.example/avatar.png" {
		t.Fatalf("expected author avatar URL, got %v", msg.Author.AvatarURL)
	}
	if msg.Author.IsBot {
		t.Fatalf("expected author to not be a bot")
	}

	if len(msg.Attachments) != 1 {
		t.Fatalf("expected 1 attachment, got %d", len(msg.Attachments))
	}
	att := msg.Attachments[0]
	if att.ID != "attach-1" {
		t.Fatalf("expected attachment ID attach-1, got %q", att.ID)
	}
	if att.URL != "https://cdn.example/attach.png" {
		t.Fatalf("expected attachment URL, got %q", att.URL)
	}
	if att.CanonicalURL != "https://cdn.example/attach.png" {
		t.Fatalf("expected canonical URL, got %q", att.CanonicalURL)
	}
	if att.ProxyURL == nil || *att.ProxyURL != "https://media.example/attach.png" {
		t.Fatalf("expected proxy URL, got %v", att.ProxyURL)
	}
	if att.Filename == nil || *att.Filename != "attach.png" {
		t.Fatalf("expected filename attach.png, got %v", att.Filename)
	}
	if att.ContentType == nil || *att.ContentType != "image/png" {
		t.Fatalf("expected content type image/png, got %v", att.ContentType)
	}
	if att.SHA256 == nil || *att.SHA256 != "abc123" {
		t.Fatalf("expected sha256 abc123, got %v", att.SHA256)
	}
	if att.DownloadedAt == nil || *att.DownloadedAt != "2026-03-21T10:12:00Z" {
		t.Fatalf("expected downloaded_at, got %v", att.DownloadedAt)
	}
	if att.DownloadAttemptedAt == nil || *att.DownloadAttemptedAt != "2026-03-21T10:11:30Z" {
		t.Fatalf("expected download_attempted_at, got %v", att.DownloadAttemptedAt)
	}
	if att.LocalPath == nil || *att.LocalPath != "sha256/ab/abc123" {
		t.Fatalf("expected local path sha256/ab/abc123, got %v", att.LocalPath)
	}

	detailResp := readJSON[tMessageDetailResponse](t, server.URL+"/messages/message-2")
	if detailResp.Message.ID != "message-2" {
		t.Fatalf("expected detail message ID message-2, got %q", detailResp.Message.ID)
	}
	if detailResp.Message.Content != "newest message" {
		t.Fatalf("expected detail latest content, got %q", detailResp.Message.Content)
	}
	if detailResp.Message.Author == nil || detailResp.Message.Author.ID != "user-1" {
		t.Fatalf("expected detail author user-1, got %+v", detailResp.Message.Author)
	}
	if len(detailResp.Message.Attachments) != 1 {
		t.Fatalf("expected 1 detail attachment, got %d", len(detailResp.Message.Attachments))
	}
	if detailResp.Channel.ID != "channel-1" {
		t.Fatalf("expected detail channel channel-1, got %q", detailResp.Channel.ID)
	}
	if detailResp.Channel.Name == nil || *detailResp.Channel.Name != "general" {
		t.Fatalf("expected detail channel name general, got %v", detailResp.Channel.Name)
	}
	if detailResp.Guild == nil || detailResp.Guild.ID != "guild-1" {
		t.Fatalf("expected detail guild guild-1, got %+v", detailResp.Guild)
	}
	if detailResp.Guild.Name == nil || *detailResp.Guild.Name != "Guild One" {
		t.Fatalf("expected detail guild name Guild One, got %v", detailResp.Guild.Name)
	}

	notFoundResp, notFoundBody := readErrorJSON(t, server.URL+"/messages/missing-message")
	if notFoundResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing message, got %d", notFoundResp.StatusCode)
	}
	if !strings.Contains(notFoundBody, "message missing-message not found") {
		t.Fatalf("expected clear not found message, got %s", notFoundBody)
	}

	page2URL := server.URL + "/channels/channel-1/messages?limit=1&cursor_created_at=" + *messagesResp.NextCursorCreatedAt + "&cursor_id=" + *messagesResp.NextCursorID
	page2Resp := readJSON[tListMessagesResponse](t, page2URL)
	if len(page2Resp.Messages) != 1 {
		t.Fatalf("expected 1 message on page 2, got %d", len(page2Resp.Messages))
	}
	if page2Resp.Messages[0].ID != "message-1" {
		t.Fatalf("expected second message on page 2, got %q", page2Resp.Messages[0].ID)
	}
	if page2Resp.Messages[0].Author == nil {
		t.Fatalf("expected author data on page 2")
	}
	if len(page2Resp.Messages[0].Attachments) != 0 {
		t.Fatalf("expected no attachments on page 2 message, got %d", len(page2Resp.Messages[0].Attachments))
	}
	if page2Resp.NextCursorCreatedAt != nil || page2Resp.NextCursorID != nil {
		t.Fatalf("expected no pagination cursors when no more results")
	}

	statsResp := readJSON[tStatsResponse](t, server.URL+"/stats")
	if statsResp.MessageCount != 2 {
		t.Fatalf("expected message count 2, got %d", statsResp.MessageCount)
	}
}

func TestArchiveAPIDocs(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store))
	t.Cleanup(server.Close)

	docsResp, err := http.Get(server.URL + "/docs")
	if err != nil {
		t.Fatalf("get docs: %v", err)
	}
	defer docsResp.Body.Close()
	if docsResp.StatusCode != http.StatusOK {
		t.Fatalf("expected docs status 200, got %d", docsResp.StatusCode)
	}
	docsBody, err := io.ReadAll(docsResp.Body)
	if err != nil {
		t.Fatalf("read docs body: %v", err)
	}
	if !strings.Contains(string(docsBody), "@stoplight/elements") {
		t.Fatalf("expected docs UI markup in /docs response")
	}

	openAPIResp, err := http.Get(server.URL + "/openapi.json")
	if err != nil {
		t.Fatalf("get openapi: %v", err)
	}
	defer openAPIResp.Body.Close()
	if openAPIResp.StatusCode != http.StatusOK {
		t.Fatalf("expected openapi status 200, got %d", openAPIResp.StatusCode)
	}
	openAPIBody, err := io.ReadAll(openAPIResp.Body)
	if err != nil {
		t.Fatalf("read openapi body: %v", err)
	}
	text := string(openAPIBody)
	for _, needle := range []string{
		"/guilds",
		"/channels",
		"/channels/{channel_id}/messages",
		"/messages/{message_id}",
		"GuildSummary",
		"ChannelSummary",
		"MessageSummary",
		"MessageDetailResponseBody",
		"get-message",
		"author",
		"attachments",
		"avatar_url",
		"proxy_url",
		"sha256",
		"downloaded_at",
		"download_attempted_at",
		"local_path",
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("expected openapi document to contain %q", needle)
		}
	}
}

type tGuildSummary struct {
	ID string `json:"id"`
}

type tChannelSummary struct {
	ID   string  `json:"id"`
	Name *string `json:"name,omitempty"`
}

type tAuthorSummary struct {
	ID         string  `json:"id"`
	Username   *string `json:"username,omitempty"`
	GlobalName *string `json:"global_name,omitempty"`
	AvatarURL  *string `json:"avatar_url,omitempty"`
	IsBot      bool    `json:"is_bot"`
}

type tAttachmentSummary struct {
	ID                  string  `json:"id"`
	URL                 string  `json:"url"`
	CanonicalURL        string  `json:"canonical_url"`
	ProxyURL            *string `json:"proxy_url,omitempty"`
	Filename            *string `json:"filename,omitempty"`
	ContentType         *string `json:"content_type,omitempty"`
	SHA256              *string `json:"sha256,omitempty"`
	DownloadedAt        *string `json:"downloaded_at,omitempty"`
	DownloadAttemptedAt *string `json:"download_attempted_at,omitempty"`
	LocalPath           *string `json:"local_path,omitempty"`
}

type tMessageSummary struct {
	ID          string               `json:"id"`
	Content     string               `json:"content"`
	Author      *tAuthorSummary      `json:"author,omitempty"`
	Attachments []tAttachmentSummary `json:"attachments"`
}

type tListMessagesResponse struct {
	Messages            []tMessageSummary `json:"messages"`
	NextCursorCreatedAt *string           `json:"next_cursor_created_at"`
	NextCursorID        *string           `json:"next_cursor_id"`
}

type tMessageDetailResponse struct {
	Message tMessageSummary `json:"message"`
	Channel tChannelSummary `json:"channel"`
	Guild   *tGuildContext  `json:"guild,omitempty"`
}

type tGuildContext struct {
	ID   string  `json:"id"`
	Name *string `json:"name,omitempty"`
}

type tStatsResponse struct {
	MessageCount int64 `json:"message_count"`
}

func readJSON[T any](t *testing.T, url string) T {
	t.Helper()

	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("unexpected status %d for %s: %s", resp.StatusCode, url, string(body))
	}

	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode %s: %v", url, err)
	}
	return out
}

func readErrorJSON(t *testing.T, url string) (*http.Response, string) {
	t.Helper()

	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	return resp, string(body)
}

func newTestArchive(t *testing.T) *archive.Archive {
	t.Helper()

	path := t.TempDir() + "/archive.db"
	store, err := archive.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("close archive: %v", err)
		}
	})
	return store
}

func seedArchive(t *testing.T, store *archive.Archive) {
	t.Helper()

	ctx := context.Background()
	queries := store.Queries

	if err := queries.UpsertGuild(ctx, db.UpsertGuildParams{
		ID:        "guild-1",
		Name:      sql.NullString{String: "Guild One", Valid: true},
		IconUrl:   sql.NullString{String: "https://cdn.example/guild.png", Valid: true},
		UpdatedAt: "2026-03-21T10:00:00Z",
	}); err != nil {
		t.Fatalf("insert guild: %v", err)
	}

	if err := queries.UpsertChannel(ctx, db.UpsertChannelParams{
		ID:        "channel-1",
		GuildID:   sql.NullString{String: "guild-1", Valid: true},
		Name:      sql.NullString{String: "general", Valid: true},
		Type:      sql.NullInt64{Int64: 0, Valid: true},
		Topic:     sql.NullString{String: "Announcements", Valid: true},
		UpdatedAt: "2026-03-21T10:05:00Z",
	}); err != nil {
		t.Fatalf("insert channel: %v", err)
	}

	if err := queries.UpsertUser(ctx, db.UpsertUserParams{
		ID:         "user-1",
		Username:   sql.NullString{String: "archiver", Valid: true},
		GlobalName: sql.NullString{String: "Archiver", Valid: true},
		AvatarUrl:  sql.NullString{String: "https://cdn.example/avatar.png", Valid: true},
		IsBot:      0,
		UpdatedAt:  "2026-03-21T10:06:00Z",
	}); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	insertMessage(t, queries, "message-1", "older message", "2026-03-21T10:10:00Z")
	insertMessage(t, queries, "message-2", "newest message", "2026-03-21T10:11:00Z")

	if err := queries.InsertAttachment(ctx, db.InsertAttachmentParams{
		ID:           "attach-1",
		MessageID:    "message-2",
		Url:          "https://cdn.example/attach.png",
		CanonicalUrl: "https://cdn.example/attach.png",
		ProxyUrl:     sql.NullString{String: "https://media.example/attach.png", Valid: true},
		Filename:     sql.NullString{String: "attach.png", Valid: true},
		ContentType:  sql.NullString{String: "image/png", Valid: true},
		LastSeenAt:   sql.NullString{String: "2026-03-21T10:11:00Z", Valid: true},
	}); err != nil {
		t.Fatalf("insert attachment: %v", err)
	}

	if _, err := store.DB.ExecContext(ctx,
		"UPDATE attachments SET downloaded_at = ?, sha256 = ?, download_attempted_at = ? WHERE id = ?",
		"2026-03-21T10:12:00Z", "abc123", "2026-03-21T10:11:30Z", "attach-1",
	); err != nil {
		t.Fatalf("mark attachment downloaded: %v", err)
	}
}

func insertMessage(t *testing.T, queries *db.Queries, id string, content string, ts string) {
	t.Helper()

	ctx := context.Background()
	if err := queries.UpsertMessage(ctx, db.UpsertMessageParams{
		ID:          id,
		ChannelID:   "channel-1",
		GuildID:     sql.NullString{String: "guild-1", Valid: true},
		AuthorID:    sql.NullString{String: "user-1", Valid: true},
		CreatedAt:   ts,
		FirstSeenAt: ts,
		LastSeenAt:  ts,
	}); err != nil {
		t.Fatalf("insert message %s: %v", id, err)
	}

	if err := queries.InsertMessageVersion(ctx, db.InsertMessageVersionParams{
		MessageID:       id,
		ObservedAt:      ts,
		EditedTimestamp: sql.NullString{},
		Content:         content,
		RawJson:         `{"id":"` + id + `"}`,
	}); err != nil {
		t.Fatalf("insert message version %s: %v", id, err)
	}
}
