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

	page2URL := server.URL + "/channels/channel-1/messages?limit=1&cursor_created_at=" + *messagesResp.NextCursorCreatedAt + "&cursor_id=" + *messagesResp.NextCursorID
	page2Resp := readJSON[tListMessagesResponse](t, page2URL)
	if len(page2Resp.Messages) != 1 {
		t.Fatalf("expected 1 message on page 2, got %d", len(page2Resp.Messages))
	}
	if page2Resp.Messages[0].ID != "message-1" {
		t.Fatalf("expected second message on page 2, got %q", page2Resp.Messages[0].ID)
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
	for _, needle := range []string{"/guilds", "/channels", "/channels/{channel_id}/messages", "GuildSummary", "ChannelSummary", "MessageSummary"} {
		if !strings.Contains(text, needle) {
			t.Fatalf("expected openapi document to contain %q", needle)
		}
	}
}

type tGuildSummary struct {
	ID string `json:"id"`
}

type tChannelSummary struct {
	ID string `json:"id"`
}

type tMessageSummary struct {
	ID      string `json:"id"`
	Content string `json:"content"`
}

type tListMessagesResponse struct {
	Messages            []tMessageSummary `json:"messages"`
	NextCursorCreatedAt *string           `json:"next_cursor_created_at"`
	NextCursorID        *string           `json:"next_cursor_id"`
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
