package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

func TestArchiveAPIEndpoints(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	seedArchive(t, store)
	mediaDir := t.TempDir()
	avatarPath := filepath.Join(mediaDir, "sha256", "av", "avatarhash")
	if err := os.MkdirAll(filepath.Dir(avatarPath), 0o755); err != nil {
		t.Fatalf("create avatar dir: %v", err)
	}
	if err := os.WriteFile(avatarPath, []byte("avatar-bytes"), 0o644); err != nil {
		t.Fatalf("write avatar file: %v", err)
	}

	server := httptest.NewServer(NewHandler(slog.Default(), store, mediaDir))
	t.Cleanup(server.Close)

	guildsResp := readJSON[[]tGuildSummary](t, server.URL+"/api/guilds")
	if len(guildsResp) != 2 {
		t.Fatalf("expected 2 guilds, got %d", len(guildsResp))
	}
	if guildsResp[0].ID != "guild-1" {
		t.Fatalf("expected guild ID guild-1, got %q", guildsResp[0].ID)
	}
	if guildsResp[0].IconURL == nil || *guildsResp[0].IconURL != "/media/sha256/gu/guildhash" {
		t.Fatalf("expected local guild icon URL, got %v", guildsResp[0].IconURL)
	}

	channelsResp := readJSON[[]tChannelSummary](t, server.URL+"/api/channels?guild_id=guild-1")
	if len(channelsResp) != 1 {
		t.Fatalf("expected 1 channel, got %d", len(channelsResp))
	}
	if channelsResp[0].ID != "channel-1" {
		t.Fatalf("expected channel ID channel-1, got %q", channelsResp[0].ID)
	}

	currentUserResp := readJSON[tAuthorSummary](t, server.URL+"/api/users/@me")
	if currentUserResp.ID != "user-1" {
		t.Fatalf("expected current user user-1, got %q", currentUserResp.ID)
	}

	recipientsResp := readJSON[[]tAuthorSummary](t, server.URL+"/api/channels/channel-dm/recipients")
	if len(recipientsResp) != 1 || recipientsResp[0].ID != "user-2" {
		t.Fatalf("expected DM recipient user-2, got %+v", recipientsResp)
	}

	messagesResp := readJSON[tListMessagesResponse](t, server.URL+"/api/channels/channel-1/messages?limit=1")
	if len(messagesResp.Messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messagesResp.Messages))
	}
	if messagesResp.Messages[0].ID != "message-2" {
		t.Fatalf("expected newest message first, got %q", messagesResp.Messages[0].ID)
	}
	if messagesResp.Messages[0].Content != "archive keyword" {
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
	if msg.Author.AvatarURL == nil || *msg.Author.AvatarURL != "/media/sha256/av/avatarhash" {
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

	detailResp := readJSON[tMessageDetailResponse](t, server.URL+"/api/messages/message-2")
	if detailResp.Message.ID != "message-2" {
		t.Fatalf("expected detail message ID message-2, got %q", detailResp.Message.ID)
	}
	if detailResp.Message.Content != "archive keyword" {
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

	searchResp := readJSON[tSearchMessagesResponse](t, server.URL+"/api/messages/search?query=archive&limit=2")
	if len(searchResp.Results) != 2 {
		t.Fatalf("expected 2 search results on page 1, got %d", len(searchResp.Results))
	}
	if searchResp.Results[0].Message.ID != "message-3" {
		t.Fatalf("expected newest search result first, got %q", searchResp.Results[0].Message.ID)
	}
	if searchResp.Results[0].Channel.ID != "channel-2" {
		t.Fatalf("expected search result channel channel-2, got %q", searchResp.Results[0].Channel.ID)
	}
	if searchResp.Results[0].Guild == nil || searchResp.Results[0].Guild.ID != "guild-2" {
		t.Fatalf("expected search result guild guild-2, got %+v", searchResp.Results[0].Guild)
	}
	if searchResp.Results[1].Message.ID != "message-2" {
		t.Fatalf("expected second search result message-2, got %q", searchResp.Results[1].Message.ID)
	}
	if searchResp.NextCursorCreatedAt == nil || searchResp.NextCursorID == nil {
		t.Fatalf("expected search pagination cursors when more results available")
	}

	searchPage2URL := server.URL + "/api/messages/search?query=archive&limit=2&cursor_created_at=" + *searchResp.NextCursorCreatedAt + "&cursor_id=" + *searchResp.NextCursorID
	searchPage2Resp := readJSON[tSearchMessagesResponse](t, searchPage2URL)
	if len(searchPage2Resp.Results) != 1 {
		t.Fatalf("expected 1 search result on page 2, got %d", len(searchPage2Resp.Results))
	}
	if searchPage2Resp.Results[0].Message.ID != "message-1" {
		t.Fatalf("expected page 2 search result message-1, got %q", searchPage2Resp.Results[0].Message.ID)
	}
	if searchPage2Resp.NextCursorCreatedAt != nil || searchPage2Resp.NextCursorID != nil {
		t.Fatalf("expected no search pagination cursors when no more results")
	}

	guildSearchResp := readJSON[tSearchMessagesResponse](t, server.URL+"/api/messages/search?query=archive&guild_id=guild-1")
	if len(guildSearchResp.Results) != 2 {
		t.Fatalf("expected 2 guild-filtered results, got %d", len(guildSearchResp.Results))
	}
	for _, result := range guildSearchResp.Results {
		if result.Guild == nil || result.Guild.ID != "guild-1" {
			t.Fatalf("expected guild filter to keep guild-1, got %+v", result.Guild)
		}
	}

	channelSearchResp := readJSON[tSearchMessagesResponse](t, server.URL+"/api/messages/search?query=archive&channel_id=channel-2")
	if len(channelSearchResp.Results) != 1 || channelSearchResp.Results[0].Message.ID != "message-3" {
		t.Fatalf("expected channel filter to return message-3, got %+v", channelSearchResp.Results)
	}

	dateSearchResp := readJSON[tSearchMessagesResponse](t, server.URL+"/api/messages/search?query=archive&created_after=2026-03-21T10:11:00Z")
	if len(dateSearchResp.Results) != 2 {
		t.Fatalf("expected 2 date-filtered results, got %d", len(dateSearchResp.Results))
	}
	if dateSearchResp.Results[0].Message.ID != "message-3" || dateSearchResp.Results[1].Message.ID != "message-2" {
		t.Fatalf("expected created_after filter to keep message-3 and message-2, got %+v", dateSearchResp.Results)
	}

	latestOnlyResp := readJSON[tSearchMessagesResponse](t, server.URL+"/api/messages/search?query=outdated")
	if len(latestOnlyResp.Results) != 0 {
		t.Fatalf("expected outdated content search to ignore old versions, got %d results", len(latestOnlyResp.Results))
	}

	badSearchResp, badSearchBody := readErrorJSON(t, server.URL+"/api/messages/search?query=%20%20")
	if badSearchResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for blank search query, got %d", badSearchResp.StatusCode)
	}
	if !strings.Contains(badSearchBody, "query must not be empty") {
		t.Fatalf("expected clear blank search error, got %s", badSearchBody)
	}

	badCreatedAfterResp, badCreatedAfterBody := readErrorJSON(t, server.URL+"/api/messages/search?query=archive&created_after=not-a-timestamp")
	if badCreatedAfterResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid created_after, got %d", badCreatedAfterResp.StatusCode)
	}
	if !strings.Contains(badCreatedAfterBody, "created_after must be a valid RFC3339 timestamp") {
		t.Fatalf("expected clear invalid created_after error, got %s", badCreatedAfterBody)
	}

	badCursorResp, badCursorBody := readErrorJSON(t, server.URL+"/api/messages/search?query=archive&cursor_created_at=2026-03-21T10:11:00Z")
	if badCursorResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for partial search cursor, got %d", badCursorResp.StatusCode)
	}
	if !strings.Contains(badCursorBody, "cursor_created_at and cursor_id must be provided together") {
		t.Fatalf("expected clear partial search cursor error, got %s", badCursorBody)
	}

	notFoundResp, notFoundBody := readErrorJSON(t, server.URL+"/api/messages/missing-message")
	if notFoundResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing message, got %d", notFoundResp.StatusCode)
	}
	if !strings.Contains(notFoundBody, "message missing-message not found") {
		t.Fatalf("expected clear not found message, got %s", notFoundBody)
	}

	page2URL := server.URL + "/api/channels/channel-1/messages?limit=1&cursor_created_at=" + *messagesResp.NextCursorCreatedAt + "&cursor_id=" + *messagesResp.NextCursorID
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

	badListCursorResp, badListCursorBody := readErrorJSON(t, server.URL+"/api/channels/channel-1/messages?cursor_id=message-1")
	if badListCursorResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for partial list cursor, got %d", badListCursorResp.StatusCode)
	}
	if !strings.Contains(badListCursorBody, "cursor_created_at and cursor_id must be provided together") {
		t.Fatalf("expected clear partial list cursor error, got %s", badListCursorBody)
	}

	statsResp := readJSON[tStatsResponse](t, server.URL+"/api/stats")
	if statsResp.MessageCount != 4 {
		t.Fatalf("expected message count 4, got %d", statsResp.MessageCount)
	}
}

func TestMessageLinkPreviewsIncludedInAPIResponses(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	seedArchive(t, store)
	insertMessage(t, store.Queries, "message-link", "channel-dm", "", "user-2", "look https://x.com/example/status/123", "2026-03-21T10:14:00Z")
	insertLinkPreview(t, store, "https://x.com/example/status/123", "https://x.com/example/status/123", "X", "Example post", "Preview description", "https://cdn.example/preview.png")

	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	listResp := readJSON[tListMessagesResponse](t, server.URL+"/api/channels/channel-dm/messages?limit=10")
	var linkedMessage *tMessageSummary
	for i := range listResp.Messages {
		if listResp.Messages[i].ID == "message-link" {
			linkedMessage = &listResp.Messages[i]
			break
		}
	}
	if linkedMessage == nil {
		t.Fatal("expected linked message in channel response")
	}
	if len(linkedMessage.LinkPreviews) != 1 {
		t.Fatalf("expected 1 link preview, got %d", len(linkedMessage.LinkPreviews))
	}
	if linkedMessage.LinkPreviews[0].Title == nil || *linkedMessage.LinkPreviews[0].Title != "Example post" {
		t.Fatalf("expected link preview title, got %+v", linkedMessage.LinkPreviews[0])
	}
	if linkedMessage.LinkPreviews[0].ImageURL != nil {
		t.Fatalf("expected uncached preview image URL to be omitted, got %v", linkedMessage.LinkPreviews[0].ImageURL)
	}

	searchResp := readJSON[tSearchMessagesResponse](t, server.URL+"/api/messages/search?query=look&limit=10")
	if len(searchResp.Results) == 0 {
		t.Fatal("expected search results")
	}
	if len(searchResp.Results[0].Message.LinkPreviews) == 0 {
		t.Fatal("expected search result to include link previews")
	}
}

func TestMessageLinkPreviewImageUsesLocalMediaURLWhenCached(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	seedArchive(t, store)
	insertMessage(t, store.Queries, "message-link-local", "channel-dm", "", "user-2", "look https://x.com/example/status/999", "2026-03-21T10:15:00Z")
	insertLinkPreview(t, store, "https://x.com/example/status/999", "https://x.com/example/status/999", "X", "Cached post", "Preview description", "https://cdn.example/preview-local.png")

	mediaDir := t.TempDir()
	previewPath := filepath.Join(mediaDir, "sha256", "pr", "previewhash")
	if err := os.MkdirAll(filepath.Dir(previewPath), 0o755); err != nil {
		t.Fatalf("create preview dir: %v", err)
	}
	if err := os.WriteFile(previewPath, []byte("preview-bytes"), 0o644); err != nil {
		t.Fatalf("write preview file: %v", err)
	}
	if _, err := store.DB.ExecContext(context.Background(), `
		UPDATE link_previews
		SET image_sha256 = ?, image_downloaded_at = ?
		WHERE url = ?
	`, "previewhash", "2026-03-21T10:15:05Z", "https://x.com/example/status/999"); err != nil {
		t.Fatalf("mark preview image cached: %v", err)
	}

	server := httptest.NewServer(NewHandler(slog.Default(), store, mediaDir))
	t.Cleanup(server.Close)

	listResp := readJSON[tListMessagesResponse](t, server.URL+"/api/channels/channel-dm/messages?limit=10")
	for _, msg := range listResp.Messages {
		if msg.ID != "message-link-local" {
			continue
		}
		if len(msg.LinkPreviews) != 1 {
			t.Fatalf("expected 1 link preview, got %d", len(msg.LinkPreviews))
		}
		if msg.LinkPreviews[0].ImageURL == nil || *msg.LinkPreviews[0].ImageURL != "/media/sha256/pr/previewhash" {
			t.Fatalf("expected local preview image URL, got %v", msg.LinkPreviews[0].ImageURL)
		}
		return
	}

	t.Fatal("expected linked message with cached preview image")
}

func TestFetchLinkPreviewParsesOpenGraphMetadata(t *testing.T) {
	t.Parallel()

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html>
<html>
  <head>
    <meta property="og:title" content="Preview Title">
    <meta property="og:description" content="Preview body">
    <meta property="og:site_name" content="Example Site">
    <meta property="og:image" content="https://cdn.example/image.png">
    <meta property="og:url" content="https://example.com/posts/123">
  </head>
  <body>Hello</body>
</html>`)
	}))
	t.Cleanup(remote.Close)

	svc := &service{
		logger:        slog.Default(),
		previewClient: remote.Client(),
	}

	preview, err := svc.fetchLinkPreview(context.Background(), remote.URL)
	if err != nil {
		t.Fatalf("fetch link preview: %v", err)
	}
	if preview.Title != "Preview Title" {
		t.Fatalf("expected title, got %q", preview.Title)
	}
	if preview.Description != "Preview body" {
		t.Fatalf("expected description, got %q", preview.Description)
	}
	if preview.SiteName != "Example Site" {
		t.Fatalf("expected site name, got %q", preview.SiteName)
	}
	if preview.ImageURL != "https://cdn.example/image.png" {
		t.Fatalf("expected image URL, got %q", preview.ImageURL)
	}
	if preview.CanonicalURL != "https://example.com/posts/123" {
		t.Fatalf("expected canonical URL, got %q", preview.CanonicalURL)
	}
}

func TestPreviewFetchQueuePersistsQueuedPreview(t *testing.T) {
	t.Parallel()

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, `<!doctype html><html><head><meta property="og:title" content="Queued preview"></head></html>`)
	}))
	t.Cleanup(remote.Close)

	store := newTestArchive(t)
	svc := &service{
		logger:            slog.Default(),
		store:             store,
		previewClient:     remote.Client(),
		previewFetchQueue: make(chan string, 1),
		previewFetchSet:   make(map[string]struct{}),
	}
	svc.startPreviewFetchWorker()

	err := svc.enqueueLinkPreviewFetch(remote.URL)
	if err != nil {
		t.Fatalf("enqueue link preview fetch: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var title sql.NullString
		err := store.DB.QueryRowContext(context.Background(), `SELECT title FROM link_previews WHERE url = ?`, remote.URL).Scan(&title)
		if err == nil {
			if !title.Valid || title.String != "Queued preview" {
				t.Fatalf("expected queued preview title, got %v", title)
			}
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("query queued preview: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	t.Fatal("timed out waiting for queued preview save")
}

func TestEnqueueLinkPreviewFetchDeduplicatesURLs(t *testing.T) {
	t.Parallel()

	svc := &service{
		logger:            slog.Default(),
		previewFetchQueue: make(chan string, 4),
		previewFetchSet:   make(map[string]struct{}),
	}

	if err := svc.enqueueLinkPreviewFetch("https://example.com/post/1"); err != nil {
		t.Fatalf("first enqueue: %v", err)
	}
	if err := svc.enqueueLinkPreviewFetch("https://example.com/post/1"); err != nil {
		t.Fatalf("second enqueue: %v", err)
	}

	if got := len(svc.previewFetchQueue); got != 1 {
		t.Fatalf("expected deduplicated queue length 1, got %d", got)
	}
}

func TestArchiveOpenAPI(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	openAPIResp, err := http.Get(server.URL + "/api/openapi.json")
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

	var spec map[string]any
	if err := json.Unmarshal(openAPIBody, &spec); err != nil {
		t.Fatalf("decode openapi body: %v", err)
	}

	text := string(openAPIBody)
	for _, needle := range []string{
		"/api/guilds",
		"/api/users/@me",
		"/api/channels",
		"/api/channels/{channel_id}/recipients",
		"/api/channels/{channel_id}/messages",
		"/api/messages/search",
		"/api/messages/{message_id}",
		"GuildSummary",
		"ChannelSummary",
		"MessageSummary",
		"MessageDetailResponseBody",
		"SearchMessageResult",
		"SearchMessagesResponseBody",
		"get-message",
		"search-messages",
		"author",
		"attachments",
		"avatar_url",
		"proxy_url",
		"sha256",
		"downloaded_at",
		"download_attempted_at",
		"local_path",
		"query",
		"created_after",
		"created_before",
		"cursor_created_at",
		"cursor_id",
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("expected openapi document to contain %q", needle)
		}
	}

	paths := mustMap(t, spec, "paths")
	assertOperationHasParamExample(t, paths, "/api/channels/{channel_id}/messages", "get", "channel_id", "channel-1")
	assertOperationHasParamExample(t, paths, "/api/channels/{channel_id}/messages", "get", "cursor_id", "message-2")
	assertOperationHasParamExample(t, paths, "/api/messages/search", "get", "query", "archive")
	assertOperationHasParamExample(t, paths, "/api/messages/search", "get", "created_after", "2026-03-21T10:11:00Z")
	assertOperationHasParamExample(t, paths, "/api/messages/{message_id}", "get", "message_id", "message-2")

	components := mustMap(t, spec, "components")
	schemas := mustMap(t, components, "schemas")
	assertSchemaPropertyExample(t, schemas, "MessageSummary", "content", "archive keyword")
	assertSchemaPropertyExample(t, schemas, "MessageSummary", "channel_id", "channel-1")
	assertSchemaPropertyExample(t, schemas, "AttachmentSummary", "local_path", "sha256/ab/abc123")
	assertSchemaPropertyExample(t, schemas, "AuthorSummary", "avatar_url", "https://cdn.example/avatar.png")
}

func TestWebUISecurityHeadersOnlyOnFrontendRoutes(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	frontendPaths := []string{"/", "/channels/channel-1"}
	for _, frontendPath := range frontendPaths {
		resp, err := http.Get(server.URL + frontendPath)
		if err != nil {
			t.Fatalf("get frontend path %s: %v", frontendPath, err)
		}
		resp.Body.Close()
		assertWebUISecurityHeaders(t, resp.Header)
	}

	apiResp, err := http.Get(server.URL + "/api/healthz")
	if err != nil {
		t.Fatalf("get api health: %v", err)
	}
	defer apiResp.Body.Close()

	if got := apiResp.Header.Get("Content-Security-Policy"); got != "" {
		t.Fatalf("expected api response to omit Content-Security-Policy, got %q", got)
	}
	if got := apiResp.Header.Get("X-Frame-Options"); got != "" {
		t.Fatalf("expected api response to omit X-Frame-Options, got %q", got)
	}
	if got := apiResp.Header.Get("X-Content-Type-Options"); got != "" {
		t.Fatalf("expected api response to omit X-Content-Type-Options, got %q", got)
	}
	if got := apiResp.Header.Get("Referrer-Policy"); got != "" {
		t.Fatalf("expected api response to omit Referrer-Policy, got %q", got)
	}
}

func TestMissingFrontendAssetReturns404(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	resp, err := http.Get(server.URL + "/assets/does-not-exist.js")
	if err != nil {
		t.Fatalf("get missing asset: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected missing asset to return 404, got %d", resp.StatusCode)
	}

	assertWebUISecurityHeaders(t, resp.Header)
}

func TestFrontendAssetGetsJavaScriptContentType(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	indexResp, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("get frontend index: %v", err)
	}
	indexBody, err := io.ReadAll(indexResp.Body)
	indexResp.Body.Close()
	if err != nil {
		t.Fatalf("read frontend index: %v", err)
	}
	match := regexp.MustCompile(`/assets/[^"']+\.js`).FindString(string(indexBody))
	if match == "" {
		t.Fatalf("expected frontend index to reference a js asset")
	}

	resp, err := http.Get(server.URL + match)
	if err != nil {
		t.Fatalf("get frontend asset: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected frontend asset to return 200, got %d", resp.StatusCode)
	}

	got := resp.Header.Get("Content-Type")
	if !strings.Contains(got, "javascript") {
		t.Fatalf("expected javascript content type, got %q", got)
	}

	assertWebUISecurityHeaders(t, resp.Header)
}

func TestMissingAssetsPlaceholder(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	apiOpenAPIResp, err := http.Get(server.URL + "/api/openapi.json")
	if err != nil {
		t.Fatalf("get api openapi: %v", err)
	}
	defer apiOpenAPIResp.Body.Close()

	if apiOpenAPIResp.StatusCode != http.StatusOK {
		t.Fatalf("expected /api/openapi.json to still work when assets missing, got %d", apiOpenAPIResp.StatusCode)
	}

	apiHealthResp, err := http.Get(server.URL + "/api/healthz")
	if err != nil {
		t.Fatalf("get api health: %v", err)
	}
	defer apiHealthResp.Body.Close()

	if apiHealthResp.StatusCode != http.StatusOK {
		t.Fatalf("expected /api/healthz to still work when assets missing, got %d", apiHealthResp.StatusCode)
	}
}

func TestAPIDocsRouteRemoved(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	resp, err := http.Get(server.URL + "/api/docs")
	if err != nil {
		t.Fatalf("get removed api docs: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected /api/docs to return 404, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Security-Policy"); got != "" {
		t.Fatalf("expected removed docs route to omit Content-Security-Policy, got %q", got)
	}
}

func TestDocsEmbedRoute(t *testing.T) {
	t.Parallel()

	store := newTestArchive(t)
	server := httptest.NewServer(NewHandler(slog.Default(), store, t.TempDir()))
	t.Cleanup(server.Close)

	resp, err := http.Get(server.URL + docsEmbedRoute)
	if err != nil {
		t.Fatalf("get docs embed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected docs embed to return 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read docs embed body: %v", err)
	}
	if !strings.Contains(string(body), "@stoplight/elements") {
		t.Fatalf("expected docs embed to include Stoplight markup")
	}
	if got := resp.Header.Get("Content-Security-Policy"); got != docsEmbedCSP {
		t.Fatalf("expected docs embed Content-Security-Policy %q, got %q", docsEmbedCSP, got)
	}
	if got := resp.Header.Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("expected docs embed X-Frame-Options SAMEORIGIN, got %q", got)
	}
}

func TestMissingAssetsPlaceholderContent(t *testing.T) {
	t.Parallel()

	requiredPhrases := []string{
		"Frontend Assets Not Built",
		"embedded frontend assets have not been built or embedded",
		"development purposes only",
		"/api/openapi.yaml",
		"/api/openapi.json",
		"make build",
	}
	for _, phrase := range requiredPhrases {
		if !strings.Contains(missingAssetsPlaceholder, phrase) {
			t.Fatalf("expected placeholder to contain %q", phrase)
		}
	}

	if !strings.Contains(missingAssetsPlaceholder, "<!DOCTYPE html>") {
		t.Fatal("expected placeholder to be HTML content")
	}
}

func mustMap(t *testing.T, value map[string]any, key string) map[string]any {
	t.Helper()

	raw, ok := value[key]
	if !ok {
		t.Fatalf("expected key %q", key)
	}

	out, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("expected %q to be an object", key)
	}

	return out
}

func assertOperationHasParamExample(t *testing.T, paths map[string]any, path string, method string, paramName string, want any) {
	t.Helper()

	pathItem, ok := paths[path].(map[string]any)
	if !ok {
		t.Fatalf("expected path %q", path)
	}
	operation, ok := pathItem[method].(map[string]any)
	if !ok {
		t.Fatalf("expected method %q on path %q", method, path)
	}
	params, ok := operation["parameters"].([]any)
	if !ok {
		t.Fatalf("expected parameters for %s %s", method, path)
	}

	for _, param := range params {
		paramMap, ok := param.(map[string]any)
		if !ok {
			continue
		}
		if paramMap["name"] != paramName {
			continue
		}
		schema, ok := paramMap["schema"].(map[string]any)
		if !ok {
			t.Fatalf("expected schema for parameter %q", paramName)
		}
		examples, ok := schema["examples"].([]any)
		if !ok || len(examples) == 0 {
			t.Fatalf("expected examples for parameter %q", paramName)
		}
		if examples[0] != want {
			t.Fatalf("expected parameter %q example %v, got %v", paramName, want, examples[0])
		}
		return
	}

	t.Fatalf("expected parameter %q on %s %s", paramName, method, path)
}

func assertSchemaPropertyExample(t *testing.T, schemas map[string]any, schemaName string, propertyName string, want any) {
	t.Helper()

	schema, ok := schemas[schemaName].(map[string]any)
	if !ok {
		t.Fatalf("expected schema %q", schemaName)
	}
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("expected properties on schema %q", schemaName)
	}
	property, ok := properties[propertyName].(map[string]any)
	if !ok {
		t.Fatalf("expected property %q on schema %q", propertyName, schemaName)
	}
	examples, ok := property["examples"].([]any)
	if !ok || len(examples) == 0 {
		t.Fatalf("expected examples for %s.%s", schemaName, propertyName)
	}
	if examples[0] != want {
		t.Fatalf("expected %s.%s example %v, got %v", schemaName, propertyName, want, examples[0])
	}
}

func assertWebUISecurityHeaders(t *testing.T, header http.Header) {
	t.Helper()

	if got := header.Get("Content-Security-Policy"); got != webUICSP {
		t.Fatalf("expected Content-Security-Policy %q, got %q", webUICSP, got)
	}
	if got := header.Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options DENY, got %q", got)
	}
	if got := header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options nosniff, got %q", got)
	}
	if got := header.Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("expected Referrer-Policy strict-origin-when-cross-origin, got %q", got)
	}
}

type tGuildSummary struct {
	ID      string  `json:"id"`
	IconURL *string `json:"icon_url,omitempty"`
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

type tLinkPreviewSummary struct {
	URL          string  `json:"url"`
	CanonicalURL *string `json:"canonical_url,omitempty"`
	SiteName     *string `json:"site_name,omitempty"`
	Title        *string `json:"title,omitempty"`
	Description  *string `json:"description,omitempty"`
	ImageURL     *string `json:"image_url,omitempty"`
}

type tMessageSummary struct {
	ID           string                `json:"id"`
	Content      string                `json:"content"`
	Author       *tAuthorSummary       `json:"author,omitempty"`
	Attachments  []tAttachmentSummary  `json:"attachments"`
	LinkPreviews []tLinkPreviewSummary `json:"link_previews,omitempty"`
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

type tSearchMessagesResponse struct {
	Results             []tSearchMessageResult `json:"results"`
	NextCursorCreatedAt *string                `json:"next_cursor_created_at"`
	NextCursorID        *string                `json:"next_cursor_id"`
}

type tSearchMessageResult struct {
	Message tMessageSummary `json:"message"`
	Channel tChannelSummary `json:"channel"`
	Guild   *tGuildContext  `json:"guild,omitempty"`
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

	if err := queries.UpsertGuild(ctx, db.UpsertGuildParams{
		ID:        "guild-2",
		Name:      sql.NullString{String: "Guild Two", Valid: true},
		IconUrl:   sql.NullString{String: "https://cdn.example/guild-2.png", Valid: true},
		UpdatedAt: "2026-03-21T10:00:30Z",
	}); err != nil {
		t.Fatalf("insert guild 2: %v", err)
	}

	if err := queries.UpsertGuild(ctx, db.UpsertGuildParams{
		ID:        "guild-empty",
		Name:      sql.NullString{String: "Empty Guild", Valid: true},
		IconUrl:   sql.NullString{String: "https://cdn.example/guild-empty.png", Valid: true},
		UpdatedAt: "2026-03-21T10:00:45Z",
	}); err != nil {
		t.Fatalf("insert empty guild: %v", err)
	}

	if err := queries.UpsertGuildIcon(ctx, db.UpsertGuildIconParams{
		GuildID:    "guild-1",
		IconUrl:    "https://cdn.example/guild.png",
		LastSeenAt: sql.NullString{String: "2026-03-21T10:00:00Z", Valid: true},
	}); err != nil {
		t.Fatalf("insert guild icon: %v", err)
	}

	if err := queries.MarkGuildIconDownloaded(ctx, db.MarkGuildIconDownloadedParams{
		DownloadedAt: sql.NullString{String: "2026-03-21T10:00:05Z", Valid: true},
		Sha256:       sql.NullString{String: "guildhash", Valid: true},
		GuildID:      "guild-1",
	}); err != nil {
		t.Fatalf("mark guild icon downloaded: %v", err)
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

	if err := queries.UpsertChannel(ctx, db.UpsertChannelParams{
		ID:        "channel-2",
		GuildID:   sql.NullString{String: "guild-2", Valid: true},
		Name:      sql.NullString{String: "random", Valid: true},
		Type:      sql.NullInt64{Int64: 0, Valid: true},
		Topic:     sql.NullString{String: "Off topic", Valid: true},
		UpdatedAt: "2026-03-21T10:05:30Z",
	}); err != nil {
		t.Fatalf("insert channel 2: %v", err)
	}

	if err := queries.UpsertChannel(ctx, db.UpsertChannelParams{
		ID:        "channel-empty",
		GuildID:   sql.NullString{String: "guild-1", Valid: true},
		Name:      sql.NullString{String: "quiet-room", Valid: true},
		Type:      sql.NullInt64{Int64: 0, Valid: true},
		Topic:     sql.NullString{String: "No messages yet", Valid: true},
		UpdatedAt: "2026-03-21T10:05:45Z",
	}); err != nil {
		t.Fatalf("insert empty channel: %v", err)
	}

	if err := queries.UpsertChannel(ctx, db.UpsertChannelParams{
		ID:        "channel-dm",
		Name:      sql.NullString{String: "dm-fallback", Valid: true},
		Type:      sql.NullInt64{Int64: 1, Valid: true},
		UpdatedAt: "2026-03-21T10:05:50Z",
	}); err != nil {
		t.Fatalf("insert dm channel: %v", err)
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

	if err := queries.UpsertUser(ctx, db.UpsertUserParams{
		ID:         "user-2",
		Username:   sql.NullString{String: "friend", Valid: true},
		GlobalName: sql.NullString{String: "Best Friend", Valid: true},
		AvatarUrl:  sql.NullString{String: "https://cdn.example/friend.png", Valid: true},
		IsBot:      0,
		UpdatedAt:  "2026-03-21T10:06:10Z",
	}); err != nil {
		t.Fatalf("insert user 2: %v", err)
	}

	if err := queries.UpsertArchiveMeta(ctx, db.UpsertArchiveMetaParams{
		Key:       "self_user_id",
		Value:     "user-1",
		UpdatedAt: "2026-03-21T10:06:20Z",
	}); err != nil {
		t.Fatalf("insert self user meta: %v", err)
	}

	if err := queries.UpsertChannelRecipient(ctx, db.UpsertChannelRecipientParams{
		ChannelID:  "channel-dm",
		UserID:     "user-2",
		LastSeenAt: sql.NullString{String: "2026-03-21T10:06:30Z", Valid: true},
	}); err != nil {
		t.Fatalf("insert channel recipient: %v", err)
	}

	insertMessage(t, queries, "message-1", "channel-1", "guild-1", "user-1", "older archive", "2026-03-21T10:10:00Z")
	insertMessage(t, queries, "message-2", "channel-1", "guild-1", "user-1", "outdated keyword", "2026-03-21T10:11:00Z")
	insertMessageVersion(t, queries, "message-2", "archive keyword", "2026-03-21T10:11:30Z")
	insertMessage(t, queries, "message-3", "channel-2", "guild-2", "user-1", "archive remote", "2026-03-21T10:12:00Z")
	insertMessage(t, queries, "message-4", "channel-dm", "", "user-2", "hello from dm", "2026-03-21T10:13:00Z")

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

	if err := queries.UpsertUserAvatar(ctx, db.UpsertUserAvatarParams{
		UserID:     "user-1",
		AvatarUrl:  "https://cdn.example/avatar.png",
		LastSeenAt: sql.NullString{String: "2026-03-21T10:11:30Z", Valid: true},
	}); err != nil {
		t.Fatalf("insert user avatar: %v", err)
	}

	if err := queries.MarkUserAvatarDownloaded(ctx, db.MarkUserAvatarDownloadedParams{
		DownloadedAt: sql.NullString{String: "2026-03-21T10:12:30Z", Valid: true},
		Sha256:       sql.NullString{String: "avatarhash", Valid: true},
		UserID:       "user-1",
	}); err != nil {
		t.Fatalf("mark user avatar downloaded: %v", err)
	}
}

func insertMessage(t *testing.T, queries *db.Queries, id string, channelID string, guildID string, authorID string, content string, ts string) {
	t.Helper()

	ctx := context.Background()
	if err := queries.UpsertMessage(ctx, db.UpsertMessageParams{
		ID:          id,
		ChannelID:   channelID,
		GuildID:     sql.NullString{String: guildID, Valid: guildID != ""},
		AuthorID:    sql.NullString{String: authorID, Valid: authorID != ""},
		CreatedAt:   ts,
		FirstSeenAt: ts,
		LastSeenAt:  ts,
	}); err != nil {
		t.Fatalf("insert message %s: %v", id, err)
	}

	insertMessageVersion(t, queries, id, content, ts)
}

func insertMessageVersion(t *testing.T, queries *db.Queries, messageID string, content string, observedAt string) {
	t.Helper()

	ctx := context.Background()
	if err := queries.InsertMessageVersion(ctx, db.InsertMessageVersionParams{
		MessageID:       messageID,
		ObservedAt:      observedAt,
		EditedTimestamp: sql.NullString{},
		Content:         content,
		RawJson:         `{"id":"` + messageID + `"}`,
	}); err != nil {
		t.Fatalf("insert message version %s: %v", messageID, err)
	}
}

func insertLinkPreview(t *testing.T, store *archive.Archive, rawURL string, canonicalURL string, siteName string, title string, description string, imageURL string) {
	t.Helper()

	_, err := store.DB.ExecContext(context.Background(), `
		INSERT INTO link_previews (url, canonical_url, site_name, title, description, image_url, fetched_at, last_error)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULL)
	`, rawURL, canonicalURL, siteName, title, description, imageURL, "2026-03-21T10:14:05Z")
	if err != nil {
		t.Fatalf("insert link preview %s: %v", rawURL, err)
	}
}
