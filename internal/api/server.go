package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	webembed "github.com/dontWatchMeCode/discord-archiver"
	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

var mentionPattern = regexp.MustCompile(`<@!?(\d+)>`)
var linkPattern = regexp.MustCompile(`https?://[^\s<]+`)

const (
	defaultMessageLimit             = 50
	maxMessageLimit                 = 200
	maxLinkPreviewsPerMessage       = 3
	maxLinkPreviewFetchesPerRequest = 8

	webUICSP       = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self' data:; connect-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'"
	docsEmbedCSP   = "default-src 'self' https://unpkg.com data: blob:; script-src 'self' https://unpkg.com; style-src 'self' 'unsafe-inline' https://unpkg.com; img-src 'self' https://unpkg.com data: blob:; font-src 'self' https://unpkg.com data:; connect-src 'self'; base-uri 'none'; frame-ancestors 'self'; object-src 'none'"
	docsEmbedRoute = "/docs/embed"

	docsEmbedHTML = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="referrer" content="no-referrer">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>Discord Archiver API Docs</title>
    <link rel="stylesheet" href="https://unpkg.com/@stoplight/elements@9.0.15/styles.min.css" crossorigin integrity="sha384-iVQBHadsD+eV0M5+ubRCEVXrXEBj+BqcuwjUwPoVJc0Pb1fmrhYSAhL+BFProHdV">
    <script src="https://unpkg.com/@stoplight/elements@9.0.15/web-components.min.js" crossorigin integrity="sha384-xjOcq9PZ/k+pGtPS/xcsCRXGjKKfTlIa4H1IYEnC+97jNa6sAMWTNrV6hY08W3GL"></script>
    <style>
      html, body {
        margin: 0;
        height: 100%;
        background: #313338;
      }

      body {
        --text-l: 92%;
        --color-text-heading: #f8fbff;
        --color-text: #e8eef7;
        --color-text-paragraph: #d7e0ec;
        --color-text-muted: #b4c0d0;
        --color-text-light: #93a3b8;
        --color-text-primary: #7ecbff;
        --color-primary: #238fd1;
        --color-primary-light: #41a9ea;
        --color-primary-dark: #1a6ea4;
        --color-primary-tint: rgba(65, 169, 234, 0.24);
        --color-success: #1ea971;
        --color-danger-light: #ff8b8b;
        --color-code: #23272f;
        --color-on-code: #e8eef7;
        --color-canvas: #313338;
        --color-canvas-dark: #2b2d31;
        --color-canvas-pure: #313338;
        --color-canvas-tint: rgba(255, 255, 255, 0.08);
        --color-canvas-50: #3a3d43;
        --color-canvas-100: #34373d;
        --color-canvas-200: #313338;
        --color-canvas-300: #2b2d31;
        --color-canvas-400: #25272b;
        --color-canvas-500: #232428;
        color: #e8eef7;
      }

      elements-api {
        height: 100vh;
      }

      .sl-text-body,
      .sl-text-heading,
      .sl-text-paragraph,
      .sl-text-muted,
      .sl-text-light,
      .sl-text-canvas-50,
      .sl-text-canvas-100,
      .sl-text-canvas-200,
      .sl-text-canvas-300,
      .sl-text-canvas,
      .sl-text-canvas-dialog {
        color: var(--color-text) !important;
      }

      .sl-bg-canvas-100 { background-color: var(--color-canvas-100) !important; }
      .sl-bg-canvas,
      .sl-bg-canvas-pure { background-color: var(--color-canvas) !important; }
      .sl-bg-canvas-200 { background-color: var(--color-canvas-200) !important; }
      .sl-bg-canvas-300 { background-color: var(--color-canvas-300) !important; }
      .sl-bg-canvas-dark { background-color: var(--color-canvas-dark) !important; }
      .sl-elements-api,
      .sl-elements-api > div { background-color: var(--color-canvas) !important; }

      .sl-code,
      pre,
      code,
      .prism-code {
        color: var(--color-on-code) !important;
      }

      .token.punctuation,
      .token.doctype,
      .token.variable,
      .token.macro,
      .token.property { color: #9ccfd8 !important; }
      .token.string,
      .token.url,
      .token.regex,
      .token.attr-value { color: #a6da95 !important; }
      .token.keyword,
      .token.operator,
      .token.important,
      .token.rule,
      .token.builtin { color: #f38ba8 !important; }
      .token.number,
      .token.boolean,
      .token.constant,
      .token.symbol,
      .token.atrule,
      .token.command,
      .token.code { color: #f9c97f !important; }
      .token.function,
      .token.attr-name,
      .token.function-variable { color: #c4b5fd !important; }
      .token.comment,
      .token.blockquote,
      .token.option { color: #7f8ea3 !important; }
    </style>
  </head>
  <body>
    <elements-api
      apiDescriptionUrl="/api/openapi.yaml"
      router="hash"
      layout="sidebar"
      theme="dark"
      tryItCredentialsPolicy="same-origin"
    ></elements-api>
  </body>
</html>`

	missingAssetsPlaceholder = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Frontend Assets Not Built</title>
    <style>
        body { font-family: system-ui, -apple-system, sans-serif; max-width: 600px; margin: 50px auto; padding: 20px; }
        h1 { color: #dc2626; }
        code { background: #f3f4f6; padding: 2px 6px; border-radius: 4px; }
        pre { background: #f3f4f6; padding: 16px; border-radius: 8px; overflow-x: auto; }
        .note { background: #fef3c7; padding: 12px; border-radius: 8px; margin-top: 20px; }
    </style>
</head>
<body>
    <h1>Frontend Assets Not Built</h1>
	    <p>The embedded frontend assets have not been built or embedded into this binary.</p>
	    <p>This is expected during local development. The API endpoints remain fully functional:</p>
	    <ul>
	        <li><a href="/api/openapi.yaml">/api/openapi.yaml</a> - OpenAPI YAML</li>
	        <li><a href="/api/openapi.json">/api/openapi.json</a> - OpenAPI specification</li>
	    </ul>
    <h2>To build the frontend assets:</h2>
    <pre><code>make build</code></pre>
    <p>Or manually:</p>
    <pre><code>cd web && bun run build</code></pre>
    <div class="note">
        <strong>Note:</strong> This placeholder is for development purposes only.
        Production binaries should be built with embedded assets.
    </div>
</body>
</html>`
)

type Server struct {
	logger     *slog.Logger
	listen     string
	httpServer *http.Server
}

type healthResponse struct {
	Body struct {
		Status string `json:"status" example:"ok"`
	} `json:"body"`
}

type statsResponse struct {
	Body struct {
		MessageCount int64 `json:"message_count" example:"42"`
	} `json:"body"`
}

type guildSummary struct {
	ID        string  `json:"id" doc:"Discord guild ID." example:"guild-1"`
	Name      *string `json:"name,omitempty" doc:"Guild display name." example:"Guild One"`
	IconURL   *string `json:"icon_url,omitempty" doc:"Resolved guild icon URL when one is known." example:"https://cdn.example/guild.png"`
	UpdatedAt string  `json:"updated_at" doc:"Last archive update time for the guild record." example:"2026-03-21T10:00:00Z"`
}

type listGuildsResponse struct {
	Body []guildSummary `json:"body"`
}

type listChannelsInput struct {
	GuildID string `query:"guild_id" doc:"Optional guild ID used to filter channels." example:"guild-1"`
}

type channelSummary struct {
	ID        string  `json:"id" doc:"Discord channel ID." example:"channel-1"`
	GuildID   *string `json:"guild_id,omitempty" doc:"Guild that owns the channel when applicable." example:"guild-1"`
	Name      *string `json:"name,omitempty" doc:"Channel name." example:"general"`
	Type      *int64  `json:"type,omitempty" doc:"Discord channel type integer." example:"0"`
	Topic     *string `json:"topic,omitempty" doc:"Stored channel topic." example:"Announcements"`
	UpdatedAt string  `json:"updated_at" doc:"Last archive update time for the channel record." example:"2026-03-21T10:05:00Z"`
}

type listChannelsResponse struct {
	Body []channelSummary `json:"body"`
}

type listMessagesInput struct {
	ChannelID       string `path:"channel_id" doc:"Discord channel ID." example:"channel-1"`
	Limit           int    `query:"limit" doc:"Maximum number of messages to return. Defaults to 50 and caps at 200." example:"50"`
	CursorCreatedAt string `query:"cursor_created_at" doc:"Timestamp cursor for pagination. Get from next_cursor_created_at of previous response." example:"2026-03-21T10:11:00Z"`
	CursorID        string `query:"cursor_id" doc:"Message ID cursor for pagination. Get from next_cursor_id of previous response." example:"message-2"`
}

type getMessageInput struct {
	MessageID string `path:"message_id" doc:"Discord message ID." example:"message-2"`
}

type searchMessagesInput struct {
	Query           string `query:"query" doc:"Case-insensitive substring to match against the latest stored message content." example:"archive"`
	GuildID         string `query:"guild_id" doc:"Optional guild ID used to filter search results." example:"guild-1"`
	ChannelID       string `query:"channel_id" doc:"Optional channel ID used to filter search results." example:"channel-1"`
	CreatedAfter    string `query:"created_after" doc:"Optional inclusive lower bound for message creation time." example:"2026-03-21T10:11:00Z"`
	CreatedBefore   string `query:"created_before" doc:"Optional inclusive upper bound for message creation time." example:"2026-03-21T10:12:00Z"`
	Limit           int    `query:"limit" doc:"Maximum number of search results to return. Defaults to 50 and caps at 200." example:"50"`
	CursorCreatedAt string `query:"cursor_created_at" doc:"Timestamp cursor for pagination. Get from next_cursor_created_at of previous response." example:"2026-03-21T10:11:00Z"`
	CursorID        string `query:"cursor_id" doc:"Message ID cursor for pagination. Get from next_cursor_id of previous response." example:"message-2"`
}

type authorSummary struct {
	ID         string  `json:"id" doc:"Discord user ID." example:"user-1"`
	Username   *string `json:"username,omitempty" doc:"Username stored for the author." example:"archiver"`
	GlobalName *string `json:"global_name,omitempty" doc:"Global display name stored for the author." example:"Archiver"`
	AvatarURL  *string `json:"avatar_url,omitempty" doc:"Resolved avatar URL when one is known." example:"https://cdn.example/avatar.png"`
	IsBot      bool    `json:"is_bot" doc:"Whether the author is a bot account." example:"false"`
}

type getCurrentUserResponse struct {
	Body authorSummary `json:"body"`
}

type listChannelRecipientsInput struct {
	ChannelID string `path:"channel_id" doc:"Discord channel ID." example:"channel-1"`
}

type listChannelRecipientsResponse struct {
	Body []authorSummary `json:"body"`
}

type attachmentSummary struct {
	ID                  string  `json:"id" doc:"Discord attachment ID." example:"attach-1"`
	URL                 string  `json:"url" doc:"Original attachment URL captured from Discord." example:"https://cdn.example/attach.png"`
	CanonicalURL        string  `json:"canonical_url" doc:"Canonicalized attachment URL used for deduplication." example:"https://cdn.example/attach.png"`
	ProxyURL            *string `json:"proxy_url,omitempty" doc:"Discord proxy URL when one was recorded." example:"https://media.example/attach.png"`
	Filename            *string `json:"filename,omitempty" doc:"Attachment filename." example:"attach.png"`
	ContentType         *string `json:"content_type,omitempty" doc:"Attachment media type." example:"image/png"`
	SHA256              *string `json:"sha256,omitempty" doc:"SHA-256 for the downloaded blob when available." example:"abc123"`
	DownloadedAt        *string `json:"downloaded_at,omitempty" doc:"Timestamp when the archived blob was downloaded." example:"2026-03-21T10:12:00Z"`
	DownloadAttemptedAt *string `json:"download_attempted_at,omitempty" doc:"Timestamp of the most recent download attempt." example:"2026-03-21T10:11:30Z"`
	LocalPath           *string `json:"local_path,omitempty" doc:"Relative path within the configured media directory for the archived blob, if downloaded." example:"sha256/ab/abc123"`
}

type linkPreviewSummary struct {
	URL          string  `json:"url" doc:"Original URL extracted from the message content." example:"https://x.com/example/status/123"`
	CanonicalURL *string `json:"canonical_url,omitempty" doc:"Canonical URL reported by the remote site when one is available." example:"https://x.com/example/status/123"`
	SiteName     *string `json:"site_name,omitempty" doc:"Site or provider name from Open Graph or Twitter card metadata." example:"X"`
	Title        *string `json:"title,omitempty" doc:"Preview title for the linked page." example:"Example post"`
	Description  *string `json:"description,omitempty" doc:"Preview description for the linked page." example:"A short preview excerpt."`
	ImageURL     *string `json:"image_url,omitempty" doc:"Preview image URL when provided by the remote site." example:"https://cdn.example/preview.png"`
}

type messageSummary struct {
	ID              string               `json:"id" doc:"Discord message ID." example:"message-2"`
	ChannelID       string               `json:"channel_id" doc:"Channel that contains the message." example:"channel-1"`
	GuildID         *string              `json:"guild_id,omitempty" doc:"Guild that contains the message when applicable." example:"guild-1"`
	AuthorID        *string              `json:"author_id,omitempty" doc:"Author ID captured on the message." example:"user-1"`
	Author          *authorSummary       `json:"author,omitempty" doc:"Author data when author_id is present and user exists."`
	Mentions        []authorSummary      `json:"mentions,omitempty" doc:"Resolved users mentioned in the message content, in appearance order."`
	Attachments     []attachmentSummary  `json:"attachments" doc:"List of attachments for this message."`
	CreatedAt       string               `json:"created_at" doc:"Message creation timestamp." example:"2026-03-21T10:11:00Z"`
	FirstSeenAt     string               `json:"first_seen_at" doc:"When the archiver first observed the message." example:"2026-03-21T10:11:00Z"`
	LastSeenAt      string               `json:"last_seen_at" doc:"When the archiver last observed the message." example:"2026-03-21T10:11:30Z"`
	DeletedAt       *string              `json:"deleted_at,omitempty" doc:"Deletion timestamp when the message has been marked deleted." example:"2026-03-21T10:15:00Z"`
	Content         string               `json:"content" doc:"Latest stored message content." example:"archive keyword"`
	EditedTimestamp *string              `json:"edited_timestamp,omitempty" doc:"Discord edited timestamp from the latest stored message version." example:"2026-03-21T10:11:30Z"`
	LinkPreviews    []linkPreviewSummary `json:"link_previews,omitempty" doc:"Cached link previews extracted from URLs in the latest message content."`
}

type listMessagesResponse struct {
	Body struct {
		Messages            []messageSummary `json:"messages" doc:"Page of message summaries in reverse chronological order."`
		NextCursorCreatedAt *string          `json:"next_cursor_created_at,omitempty" doc:"Cursor timestamp for the next page. Omitted if no more results." example:"2026-03-21T10:11:00Z"`
		NextCursorID        *string          `json:"next_cursor_id,omitempty" doc:"Cursor message ID for the next page. Omitted if no more results." example:"message-2"`
	} `json:"body"`
}

type messageDetailResponse struct {
	Body struct {
		Message messageSummary `json:"message" doc:"Requested message with latest content, author, and attachments."`
		Channel channelSummary `json:"channel" doc:"Channel that contains the requested message."`
		Guild   *guildSummary  `json:"guild,omitempty" doc:"Guild context for the message when the channel belongs to a guild."`
	} `json:"body"`
}

type searchMessageResult struct {
	Message messageSummary `json:"message" doc:"Matching message."`
	Channel channelSummary `json:"channel" doc:"Channel that contains the matching message."`
	Guild   *guildSummary  `json:"guild,omitempty" doc:"Guild context for the message when the channel belongs to a guild."`
}

type searchMessagesResponse struct {
	Body struct {
		Results             []searchMessageResult `json:"results" doc:"Page of matching messages in reverse chronological order."`
		NextCursorCreatedAt *string               `json:"next_cursor_created_at,omitempty" doc:"Cursor timestamp for the next page. Omitted if no more results." example:"2026-03-21T10:11:00Z"`
		NextCursorID        *string               `json:"next_cursor_id,omitempty" doc:"Cursor message ID for the next page. Omitted if no more results." example:"message-2"`
	} `json:"body"`
}

type listMediaInput struct {
	Limit              int    `query:"limit" doc:"Maximum number of media items to return. Defaults to 50 and caps at 200." example:"50"`
	CursorCreatedAt    string `query:"cursor_created_at" doc:"Timestamp cursor for pagination. Get from next_cursor_created_at of previous response." example:"2026-03-21T10:11:00Z"`
	CursorMessageID    string `query:"cursor_message_id" doc:"Message ID cursor for pagination. Get from next_cursor_message_id of previous response." example:"message-2"`
	CursorAttachmentID string `query:"cursor_attachment_id" doc:"Attachment ID cursor for pagination. Get from next_cursor_attachment_id of previous response." example:"attach-2"`
}

type mediaItem struct {
	Attachment attachmentSummary `json:"attachment" doc:"Archived media attachment."`
	MessageID  string            `json:"message_id" doc:"Message that contains the media attachment." example:"message-2"`
	Content    string            `json:"content" doc:"Latest stored message content for the source message." example:"check this out"`
	CreatedAt  string            `json:"created_at" doc:"Message creation timestamp." example:"2026-03-21T10:11:00Z"`
	Author     *authorSummary    `json:"author,omitempty" doc:"Author data when the source message author exists."`
	Channel    channelSummary    `json:"channel" doc:"Channel that contains the media attachment."`
	Guild      *guildSummary     `json:"guild,omitempty" doc:"Guild context for the media attachment when the channel belongs to a guild."`
}

type listMediaResponse struct {
	Body struct {
		Items                  []mediaItem `json:"items" doc:"Page of archived media items in reverse chronological order."`
		NextCursorCreatedAt    *string     `json:"next_cursor_created_at,omitempty" doc:"Cursor timestamp for the next page. Omitted if no more results." example:"2026-03-21T10:11:00Z"`
		NextCursorMessageID    *string     `json:"next_cursor_message_id,omitempty" doc:"Cursor message ID for the next page. Omitted if no more results." example:"message-2"`
		NextCursorAttachmentID *string     `json:"next_cursor_attachment_id,omitempty" doc:"Cursor attachment ID for the next page. Omitted if no more results." example:"attach-2"`
	} `json:"body"`
}

func NewServer(listen string, logger *slog.Logger, store *archive.Archive, mediaDir string) *Server {
	return &Server{
		logger: logger,
		listen: listen,
		httpServer: &http.Server{
			Addr:    listen,
			Handler: NewHandler(logger, store, mediaDir),
		},
	}
}

func NewHandler(logger *slog.Logger, store *archive.Archive, mediaDir string) http.Handler {
	apiMux := http.NewServeMux()
	api := newHumaAPI(apiMux)
	registerRoutes(api, logger, store)

	mux := http.NewServeMux()
	mux.HandleFunc(docsEmbedRoute, serveDocsEmbed)
	mux.Handle("/api/", apiMux)

	if mediaDir != "" {
		mux.Handle("/media/", http.StripPrefix("/media/", http.FileServer(http.Dir(mediaDir))))
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/media/") {
			http.NotFound(w, r)
			return
		}

		if !webembed.HasAssets() {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			applyWebUISecurityHeaders(w.Header())
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(missingAssetsPlaceholder))
			return
		}

		assets, err := webembed.Assets()
		if err != nil {
			http.NotFound(w, r)
			return
		}

		cleanPath := path.Clean(r.URL.Path)
		if cleanPath == "/" {
			cleanPath = "/index.html"
		}

		filePath := strings.TrimPrefix(cleanPath, "/")
		f, err := assets.Open(filePath)
		if err != nil {
			if !shouldServeSPA(cleanPath) {
				applyWebUISecurityHeaders(w.Header())
				http.NotFound(w, r)
				return
			}

			indexFile, indexErr := assets.Open("index.html")
			if indexErr != nil {
				http.NotFound(w, r)
				return
			}
			indexFile.Close()
			applyWebUISecurityHeaders(w.Header())
			http.ServeFileFS(w, r, assets, "index.html")
			return
		}
		f.Close()
		applyWebUISecurityHeaders(w.Header())
		applyAssetContentType(w.Header(), filePath)
		http.ServeFileFS(w, r, assets, filePath)
	})
	return mux
}

func shouldServeSPA(cleanPath string) bool {
	if cleanPath == "/" {
		return true
	}

	ext := filepath.Ext(cleanPath)
	return ext == ""
}

func applyAssetContentType(header http.Header, filePath string) {
	contentType := mime.TypeByExtension(filepath.Ext(filePath))
	if contentType == "" {
		return
	}

	header.Set("Content-Type", contentType)
}

func applyWebUISecurityHeaders(header http.Header) {
	header.Set("Content-Security-Policy", webUICSP)
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
}

func applyDocsEmbedHeaders(header http.Header) {
	header.Set("Content-Security-Policy", docsEmbedCSP)
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "SAMEORIGIN")
}

func serveDocsEmbed(w http.ResponseWriter, r *http.Request) {
	applyDocsEmbedHeaders(w.Header())
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write([]byte(docsEmbedHTML))
}

func (s *Server) ListenAndServe() error {
	s.logger.Info("starting api server", "listen", s.listen)
	err := s.httpServer.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s == nil || s.httpServer == nil {
		return nil
	}
	return s.httpServer.Shutdown(ctx)
}

type service struct {
	logger            *slog.Logger
	store             *archive.Archive
	previewClient     *http.Client
	previewFetchQueue chan string
	previewFetchMu    sync.Mutex
	previewFetchSet   map[string]struct{}
}

type storedLinkPreview struct {
	URL                      string
	CanonicalURL             sql.NullString
	SiteName                 sql.NullString
	Title                    sql.NullString
	Description              sql.NullString
	ImageURL                 sql.NullString
	ImageSHA256              sql.NullString
	ImageDownloadedAt        sql.NullString
	ImageDownloadAttemptedAt sql.NullString
	FetchedAt                string
	LastError                sql.NullString
}

type fetchedLinkPreview struct {
	CanonicalURL string
	SiteName     string
	Title        string
	Description  string
	ImageURL     string
}

type messageRecord struct {
	ID              string
	ChannelID       string
	GuildID         sql.NullString
	AuthorID        sql.NullString
	CreatedAt       string
	FirstSeenAt     string
	LastSeenAt      string
	DeletedAt       sql.NullString
	Content         string
	EditedTimestamp sql.NullString
}

type mediaQueryRow struct {
	Attachment db.Attachment
	Record     messageRecord
}

func (s *service) health(_ context.Context, _ *struct{}) (*healthResponse, error) {
	out := &healthResponse{}
	out.Body.Status = "ok"
	return out, nil
}

func (s *service) stats(ctx context.Context, _ *struct{}) (*statsResponse, error) {
	count, err := s.store.Queries.GetMessageCount(ctx)
	if err != nil {
		s.logger.Error("count messages", "error", err)
		return nil, huma.Error500InternalServerError("count archive messages")
	}

	out := &statsResponse{}
	out.Body.MessageCount = count
	return out, nil
}

func (s *service) getCurrentUser(ctx context.Context, _ *struct{}) (*getCurrentUserResponse, error) {
	selfUserID, err := s.loadSelfUserID(ctx)
	if err != nil {
		return nil, err
	}
	if selfUserID == "" {
		return nil, huma.Error404NotFound("current user not found")
	}

	authorMap, avatarMap, err := s.loadAuthorsByIDs(ctx, []string{selfUserID})
	if err != nil {
		return nil, err
	}

	author, ok := authorMap[selfUserID]
	if !ok {
		return nil, huma.Error404NotFound("current user not found")
	}

	out := &getCurrentUserResponse{}
	out.Body = hydrateAuthorSummary(author, avatarMap)
	return out, nil
}

func (s *service) listGuilds(ctx context.Context, _ *struct{}) (*listGuildsResponse, error) {
	guilds, err := s.store.Queries.ListGuilds(ctx)
	if err != nil {
		s.logger.Error("list guilds", "error", err)
		return nil, huma.Error500InternalServerError("list archived guilds")
	}

	guildIDs := make([]string, 0, len(guilds))
	for _, guild := range guilds {
		guildIDs = append(guildIDs, guild.ID)
	}

	iconMap, err := s.loadGuildIconMap(ctx, guildIDs)
	if err != nil {
		return nil, err
	}

	items := make([]guildSummary, 0, len(guilds))
	for _, g := range guilds {
		items = append(items, hydrateGuildSummary(g, iconMap))
	}

	return &listGuildsResponse{Body: items}, nil
}

func (s *service) listChannels(ctx context.Context, input *listChannelsInput) (*listChannelsResponse, error) {
	channels, err := s.store.Queries.ListChannels(ctx, optionalStringParam(input.GuildID))
	if err != nil {
		s.logger.Error("list channels", "error", err, "guild_id", input.GuildID)
		return nil, huma.Error500InternalServerError("list archived channels")
	}

	items := make([]channelSummary, 0, len(channels))
	for _, c := range channels {
		items = append(items, channelSummary{
			ID:        c.ID,
			GuildID:   nullableString(c.GuildID),
			Name:      nullableString(c.Name),
			Type:      nullableInt64(c.Type),
			Topic:     nullableString(c.Topic),
			UpdatedAt: c.UpdatedAt,
		})
	}

	return &listChannelsResponse{Body: items}, nil
}

func (s *service) listChannelRecipients(ctx context.Context, input *listChannelRecipientsInput) (*listChannelRecipientsResponse, error) {
	relations, err := s.store.Queries.GetChannelRecipientsByChannelIDs(ctx, []string{input.ChannelID})
	if err != nil {
		s.logger.Error("get channel recipients", "error", err, "channel_id", input.ChannelID)
		return nil, huma.Error500InternalServerError("get channel recipients")
	}

	userIDs := make([]string, 0, len(relations))
	for _, relation := range relations {
		userIDs = append(userIDs, relation.UserID)
	}

	authorMap, avatarMap, err := s.loadAuthorsByIDs(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	out := &listChannelRecipientsResponse{Body: make([]authorSummary, 0, len(relations))}
	for _, relation := range relations {
		author, ok := authorMap[relation.UserID]
		if !ok {
			continue
		}
		out.Body = append(out.Body, hydrateAuthorSummary(author, avatarMap))
	}

	return out, nil
}

func (s *service) listMessages(ctx context.Context, input *listMessagesInput) (*listMessagesResponse, error) {
	limit := normalizeMessageLimit(input.Limit)
	cursorCreatedAt, cursorID, err := paginationCursor(input.CursorCreatedAt, input.CursorID)
	if err != nil {
		return nil, err
	}

	rows, err := s.store.Queries.ListMessagesByChannelPaginated(ctx, db.ListMessagesByChannelPaginatedParams{
		ChannelID:       input.ChannelID,
		CursorCreatedAt: cursorCreatedAt,
		CursorID:        cursorID,
		Limit:           int64(limit + 1),
	})
	if err != nil {
		s.logger.Error("list messages", "error", err, "channel_id", input.ChannelID)
		return nil, huma.Error500InternalServerError(fmt.Sprintf("list messages for channel %s", input.ChannelID))
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	records := make([]messageRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, messageRecordFromChannelRow(row))
	}

	authorMap, avatarMap, attachmentMap, linkPreviewMap, err := s.loadMessageRelations(ctx, records)
	if err != nil {
		return nil, err
	}

	items := make([]messageSummary, 0, len(rows))
	for _, record := range records {
		items = append(items, hydrateMessageSummary(record, authorMap, avatarMap, attachmentMap, linkPreviewMap))
	}

	out := &listMessagesResponse{}
	out.Body.Messages = items
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		out.Body.NextCursorCreatedAt = &last.CreatedAt
		out.Body.NextCursorID = &last.ID
	}
	return out, nil
}

func (s *service) getMessage(ctx context.Context, input *getMessageInput) (*messageDetailResponse, error) {
	row, err := s.store.Queries.GetMessageByID(ctx, input.MessageID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, huma.Error404NotFound(fmt.Sprintf("message %s not found", input.MessageID))
		}
		s.logger.Error("get message", "error", err, "message_id", input.MessageID)
		return nil, huma.Error500InternalServerError(fmt.Sprintf("get message %s", input.MessageID))
	}

	record := messageRecordFromGetMessageRow(row)

	authorMap, avatarMap, attachmentMap, linkPreviewMap, err := s.loadMessageRelations(ctx, []messageRecord{record})
	if err != nil {
		return nil, err
	}

	channel, err := s.store.Queries.GetChannelByID(ctx, record.ChannelID)
	if err != nil {
		s.logger.Error("get channel", "error", err, "channel_id", record.ChannelID, "message_id", input.MessageID)
		return nil, huma.Error500InternalServerError("get message channel context")
	}

	out := &messageDetailResponse{}
	out.Body.Message = hydrateMessageSummary(record, authorMap, avatarMap, attachmentMap, linkPreviewMap)
	out.Body.Channel = hydrateChannelSummary(channel)

	if channel.GuildID.Valid {
		guild, err := s.store.Queries.GetGuildByID(ctx, channel.GuildID.String)
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				s.logger.Error("get guild", "error", err, "guild_id", channel.GuildID.String, "message_id", input.MessageID)
				return nil, huma.Error500InternalServerError("get message guild context")
			}
		} else {
			iconMap, err := s.loadGuildIconMap(ctx, []string{guild.ID})
			if err != nil {
				return nil, err
			}
			guildSummary := hydrateGuildSummary(guild, iconMap)
			out.Body.Guild = &guildSummary
		}
	}

	return out, nil
}

func (s *service) searchMessages(ctx context.Context, input *searchMessagesInput) (*searchMessagesResponse, error) {
	query := strings.TrimSpace(input.Query)
	if query == "" {
		return nil, huma.Error400BadRequest("query must not be empty")
	}

	limit := normalizeMessageLimit(input.Limit)
	createdAfter, err := normalizeOptionalTimestamp(input.CreatedAfter, "created_after")
	if err != nil {
		return nil, err
	}
	createdBefore, err := normalizeOptionalTimestamp(input.CreatedBefore, "created_before")
	if err != nil {
		return nil, err
	}
	if createdAfter != nil && createdBefore != nil && *createdAfter > *createdBefore {
		return nil, huma.Error400BadRequest("created_after must be less than or equal to created_before")
	}

	cursorCreatedAt, cursorID, err := paginationCursor(input.CursorCreatedAt, input.CursorID)
	if err != nil {
		return nil, err
	}

	rows, err := s.store.Queries.SearchMessages(ctx, db.SearchMessagesParams{
		Query:           sql.NullString{String: query, Valid: true},
		GuildID:         optionalStringParam(input.GuildID),
		ChannelID:       optionalStringParam(input.ChannelID),
		CreatedAfter:    optionalStringParamPtr(createdAfter),
		CreatedBefore:   optionalStringParamPtr(createdBefore),
		CursorCreatedAt: cursorCreatedAt,
		CursorID:        cursorID,
		Limit:           int64(limit + 1),
	})
	if err != nil {
		s.logger.Error("search messages", "error", err, "query", query, "guild_id", input.GuildID, "channel_id", input.ChannelID)
		return nil, huma.Error500InternalServerError("search archived messages")
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	records := make([]messageRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, messageRecordFromSearchRow(row))
	}

	authorMap, avatarMap, attachmentMap, linkPreviewMap, err := s.loadMessageRelations(ctx, records)
	if err != nil {
		return nil, err
	}

	channelMap, guildMap, err := s.loadMessageContexts(ctx, records)
	if err != nil {
		return nil, err
	}

	guildIDs := make([]string, 0, len(guildMap))
	for guildID := range guildMap {
		guildIDs = append(guildIDs, guildID)
	}

	iconMap, err := s.loadGuildIconMap(ctx, guildIDs)
	if err != nil {
		return nil, err
	}

	out := &searchMessagesResponse{}
	out.Body.Results = make([]searchMessageResult, 0, len(records))
	for _, record := range records {
		channel, ok := channelMap[record.ChannelID]
		if !ok {
			s.logger.Error("search message channel context missing", "message_id", record.ID, "channel_id", record.ChannelID)
			return nil, huma.Error500InternalServerError("get search result channel context")
		}

		result := searchMessageResult{
			Message: hydrateMessageSummary(record, authorMap, avatarMap, attachmentMap, linkPreviewMap),
			Channel: hydrateChannelSummary(channel),
		}
		if channel.GuildID.Valid {
			if guild, ok := guildMap[channel.GuildID.String]; ok {
				guildSummary := hydrateGuildSummary(guild, iconMap)
				result.Guild = &guildSummary
			}
		}
		out.Body.Results = append(out.Body.Results, result)
	}

	if hasMore && len(out.Body.Results) > 0 {
		last := out.Body.Results[len(out.Body.Results)-1].Message
		out.Body.NextCursorCreatedAt = &last.CreatedAt
		out.Body.NextCursorID = &last.ID
	}

	return out, nil
}

func (s *service) listMedia(ctx context.Context, input *listMediaInput) (*listMediaResponse, error) {
	limit := normalizeMessageLimit(input.Limit)
	cursorCreatedAt, cursorMessageID, cursorAttachmentID, err := mediaPaginationCursor(input.CursorCreatedAt, input.CursorMessageID, input.CursorAttachmentID)
	if err != nil {
		return nil, err
	}

	const listMediaSQL = `
		SELECT
			a.id,
			a.message_id,
			a.url,
			a.canonical_url,
			a.proxy_url,
			a.filename,
			a.content_type,
			a.downloaded_at,
			a.sha256,
			a.last_seen_at,
			a.download_attempted_at,
			m.id,
			m.channel_id,
			m.guild_id,
			m.author_id,
			m.created_at,
			m.first_seen_at,
			m.last_seen_at,
			m.deleted_at,
			mv.content,
			mv.edited_timestamp
		FROM attachments a
		JOIN messages m ON m.id = a.message_id
		JOIN message_versions mv ON mv.id = (
			SELECT id
			FROM message_versions
			WHERE message_id = m.id
			ORDER BY observed_at DESC, id DESC
			LIMIT 1
		)
		WHERE (
			LOWER(COALESCE(a.content_type, '')) LIKE 'image/%'
			OR LOWER(COALESCE(a.content_type, '')) LIKE 'video/%'
			OR LOWER(COALESCE(a.content_type, '')) LIKE 'audio/%'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.avif'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.gif'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.jpg'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.jpeg'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.png'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.svg'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.webp'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.m4v'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.mov'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.mp4'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.mpeg'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.ogv'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.webm'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.aac'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.flac'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.m4a'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.mp3'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.ogg'
			OR LOWER(COALESCE(a.filename, '')) GLOB '*.wav'
		)
		AND (
			? IS NULL
			OR m.created_at < ?
			OR (m.created_at = ? AND m.id < ?)
			OR (m.created_at = ? AND m.id = ? AND a.id < ?)
		)
		ORDER BY m.created_at DESC, m.id DESC, a.id DESC
		LIMIT ?;
	`

	rows, err := s.store.DB.QueryContext(
		ctx,
		listMediaSQL,
		cursorCreatedAt,
		cursorCreatedAt,
		cursorCreatedAt,
		cursorMessageID,
		cursorCreatedAt,
		cursorMessageID,
		cursorAttachmentID,
		limit+1,
	)
	if err != nil {
		s.logger.Error("list media", "error", err)
		return nil, huma.Error500InternalServerError("list archived media")
	}
	defer rows.Close()

	items := make([]mediaQueryRow, 0, limit+1)
	for rows.Next() {
		var row mediaQueryRow
		if err := rows.Scan(
			&row.Attachment.ID,
			&row.Attachment.MessageID,
			&row.Attachment.Url,
			&row.Attachment.CanonicalUrl,
			&row.Attachment.ProxyUrl,
			&row.Attachment.Filename,
			&row.Attachment.ContentType,
			&row.Attachment.DownloadedAt,
			&row.Attachment.Sha256,
			&row.Attachment.LastSeenAt,
			&row.Attachment.DownloadAttemptedAt,
			&row.Record.ID,
			&row.Record.ChannelID,
			&row.Record.GuildID,
			&row.Record.AuthorID,
			&row.Record.CreatedAt,
			&row.Record.FirstSeenAt,
			&row.Record.LastSeenAt,
			&row.Record.DeletedAt,
			&row.Record.Content,
			&row.Record.EditedTimestamp,
		); err != nil {
			s.logger.Error("scan media row", "error", err)
			return nil, huma.Error500InternalServerError("scan archived media")
		}
		items = append(items, row)
	}
	if err := rows.Err(); err != nil {
		s.logger.Error("iterate media rows", "error", err)
		return nil, huma.Error500InternalServerError("list archived media")
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	records := make([]messageRecord, 0, len(items))
	authorIDs := make([]string, 0)
	authorIDSet := make(map[string]bool)
	for _, item := range items {
		records = append(records, item.Record)
		if item.Record.AuthorID.Valid && !authorIDSet[item.Record.AuthorID.String] {
			authorIDSet[item.Record.AuthorID.String] = true
			authorIDs = append(authorIDs, item.Record.AuthorID.String)
		}
	}

	authorMap, avatarMap, err := s.loadAuthorsByIDs(ctx, authorIDs)
	if err != nil {
		return nil, err
	}

	channelMap, guildMap, err := s.loadMessageContexts(ctx, records)
	if err != nil {
		return nil, err
	}

	guildIDs := make([]string, 0, len(guildMap))
	for guildID := range guildMap {
		guildIDs = append(guildIDs, guildID)
	}

	iconMap, err := s.loadGuildIconMap(ctx, guildIDs)
	if err != nil {
		return nil, err
	}

	out := &listMediaResponse{}
	out.Body.Items = make([]mediaItem, 0, len(items))
	for _, item := range items {
		channel, ok := channelMap[item.Record.ChannelID]
		if !ok {
			s.logger.Error("media item channel context missing", "message_id", item.Record.ID, "channel_id", item.Record.ChannelID)
			return nil, huma.Error500InternalServerError("get media item channel context")
		}

		mediaItem := mediaItem{
			Attachment: hydrateAttachmentSummary(item.Attachment),
			MessageID:  item.Record.ID,
			Content:    item.Record.Content,
			CreatedAt:  item.Record.CreatedAt,
			Channel:    hydrateChannelSummary(channel),
		}
		if item.Record.AuthorID.Valid {
			if author, ok := authorMap[item.Record.AuthorID.String]; ok {
				authorSummary := hydrateAuthorSummary(author, avatarMap)
				mediaItem.Author = &authorSummary
			}
		}
		if channel.GuildID.Valid {
			if guild, ok := guildMap[channel.GuildID.String]; ok {
				guildSummary := hydrateGuildSummary(guild, iconMap)
				mediaItem.Guild = &guildSummary
			}
		}
		out.Body.Items = append(out.Body.Items, mediaItem)
	}

	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		out.Body.NextCursorCreatedAt = &last.Record.CreatedAt
		out.Body.NextCursorMessageID = &last.Record.ID
		out.Body.NextCursorAttachmentID = &last.Attachment.ID
	}

	return out, nil
}

func (s *service) loadMessageRelations(ctx context.Context, records []messageRecord) (map[string]db.User, map[string]db.UserAvatar, map[string][]db.Attachment, map[string][]linkPreviewSummary, error) {
	authorIDs := make([]string, 0)
	authorIDSet := make(map[string]bool)
	messageIDs := make([]string, 0, len(records))
	for _, record := range records {
		messageIDs = append(messageIDs, record.ID)
		if record.AuthorID.Valid && !authorIDSet[record.AuthorID.String] {
			authorIDSet[record.AuthorID.String] = true
			authorIDs = append(authorIDs, record.AuthorID.String)
		}
		for _, userID := range extractMentionUserIDs(record.Content) {
			if !authorIDSet[userID] {
				authorIDSet[userID] = true
				authorIDs = append(authorIDs, userID)
			}
		}
	}

	authorMap, avatarMap, err := s.loadAuthorsByIDs(ctx, authorIDs)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	attachments, err := s.store.Queries.GetAttachmentsByMessageIDs(ctx, messageIDs)
	if err != nil {
		s.logger.Error("get attachments", "error", err)
		return nil, nil, nil, nil, huma.Error500InternalServerError("get message attachments")
	}

	attachmentMap := make(map[string][]db.Attachment)
	for _, attachment := range attachments {
		attachmentMap[attachment.MessageID] = append(attachmentMap[attachment.MessageID], attachment)
	}

	linkPreviewMap, err := s.loadLinkPreviews(ctx, records)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	return authorMap, avatarMap, attachmentMap, linkPreviewMap, nil
}

func (s *service) loadLinkPreviews(ctx context.Context, records []messageRecord) (map[string][]linkPreviewSummary, error) {
	messageURLs := make(map[string][]string, len(records))
	uniqueURLs := make([]string, 0)
	seenURLs := make(map[string]bool)

	for _, record := range records {
		urls := extractLinkURLs(record.Content)
		if len(urls) == 0 {
			continue
		}
		messageURLs[record.ID] = urls
		for _, rawURL := range urls {
			if seenURLs[rawURL] {
				continue
			}
			seenURLs[rawURL] = true
			uniqueURLs = append(uniqueURLs, rawURL)
		}
	}

	if len(uniqueURLs) == 0 {
		return map[string][]linkPreviewSummary{}, nil
	}

	storedByURL, err := s.loadStoredLinkPreviews(ctx, uniqueURLs)
	if err != nil {
		return nil, err
	}

	for _, rawURL := range uniqueURLs {
		stored, ok := storedByURL[rawURL]
		if ok && !shouldRefreshStoredLinkPreview(stored) {
			continue
		}
		if enqueueErr := s.enqueueLinkPreviewFetch(rawURL); enqueueErr != nil {
			s.logger.Warn("enqueue link preview fetch", "url", rawURL, "error", enqueueErr)
		}
	}

	previewsByMessageID := make(map[string][]linkPreviewSummary, len(records))
	for _, record := range records {
		for _, rawURL := range messageURLs[record.ID] {
			stored, ok := storedByURL[rawURL]
			if !ok || stored.LastError.Valid {
				continue
			}
			preview, ok := hydrateLinkPreviewSummary(stored)
			if !ok {
				continue
			}
			previewsByMessageID[record.ID] = append(previewsByMessageID[record.ID], preview)
		}
	}

	return previewsByMessageID, nil
}

func (s *service) startPreviewFetchWorker() {
	if s.previewFetchQueue == nil {
		return
	}

	go func() {
		for rawURL := range s.previewFetchQueue {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			preview, fetchErr := s.fetchLinkPreview(ctx, rawURL)
			err := s.saveLinkPreview(ctx, rawURL, preview, fetchErr)
			cancel()
			if err != nil {
				s.logger.Warn("save link preview", "url", rawURL, "error", err)
			}
			s.previewFetchMu.Lock()
			delete(s.previewFetchSet, rawURL)
			s.previewFetchMu.Unlock()
		}
	}()
}

func (s *service) enqueueLinkPreviewFetch(rawURL string) error {
	if s.previewFetchQueue == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		preview, fetchErr := s.fetchLinkPreview(ctx, rawURL)
		return s.saveLinkPreview(ctx, rawURL, preview, fetchErr)
	}

	s.previewFetchMu.Lock()
	if _, exists := s.previewFetchSet[rawURL]; exists {
		s.previewFetchMu.Unlock()
		return nil
	}
	s.previewFetchSet[rawURL] = struct{}{}
	s.previewFetchMu.Unlock()

	select {
	case s.previewFetchQueue <- rawURL:
		return nil
	default:
		s.previewFetchMu.Lock()
		delete(s.previewFetchSet, rawURL)
		s.previewFetchMu.Unlock()
		return fmt.Errorf("preview fetch queue is full")
	}
}

func (s *service) loadStoredLinkPreviews(ctx context.Context, urls []string) (map[string]storedLinkPreview, error) {
	out := make(map[string]storedLinkPreview, len(urls))
	for _, rawURL := range urls {
		var row storedLinkPreview
		err := s.store.DB.QueryRowContext(ctx, `
			SELECT url, canonical_url, site_name, title, description, image_url, image_sha256, image_downloaded_at, image_download_attempted_at, fetched_at, last_error
			FROM link_previews
			WHERE url = ?
		`, rawURL).Scan(
			&row.URL,
			&row.CanonicalURL,
			&row.SiteName,
			&row.Title,
			&row.Description,
			&row.ImageURL,
			&row.ImageSHA256,
			&row.ImageDownloadedAt,
			&row.ImageDownloadAttemptedAt,
			&row.FetchedAt,
			&row.LastError,
		)
		if err == nil {
			out[rawURL] = row
			continue
		}
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		s.logger.Error("get link preview", "url", rawURL, "error", err)
		return nil, huma.Error500InternalServerError("get link previews")
	}
	return out, nil
}

func shouldRefreshStoredLinkPreview(preview storedLinkPreview) bool {
	fetchedAt, err := time.Parse(time.RFC3339, preview.FetchedAt)
	if err != nil {
		return true
	}
	maxAge := 24 * time.Hour
	if !preview.LastError.Valid {
		maxAge = 7 * 24 * time.Hour
	}
	return time.Since(fetchedAt) > maxAge
}

func (s *service) saveLinkPreview(ctx context.Context, rawURL string, preview *fetchedLinkPreview, fetchErr error) error {
	if fetchErr != nil {
		_, err := s.store.DB.ExecContext(ctx, `
			INSERT INTO link_previews (url, fetched_at, last_error)
			VALUES (?, ?, ?)
			ON CONFLICT(url) DO UPDATE SET
				fetched_at = excluded.fetched_at,
				last_error = excluded.last_error
		`, rawURL, time.Now().UTC().Format(time.RFC3339), fetchErr.Error())
		return err
	}

	var canonicalURL any
	var siteName any
	var title any
	var description any
	var imageURL any
	if preview != nil {
		canonicalURL = nullIfEmpty(preview.CanonicalURL)
		siteName = nullIfEmpty(preview.SiteName)
		title = nullIfEmpty(preview.Title)
		description = nullIfEmpty(preview.Description)
		imageURL = nullIfEmpty(preview.ImageURL)
	}
	_, err := s.store.DB.ExecContext(ctx, `
		INSERT INTO link_previews (url, canonical_url, site_name, title, description, image_url, fetched_at, last_error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(url) DO UPDATE SET
			canonical_url = excluded.canonical_url,
			site_name = excluded.site_name,
			title = excluded.title,
			description = excluded.description,
			image_url = excluded.image_url,
			image_sha256 = CASE
				WHEN COALESCE(link_previews.image_url, '') != COALESCE(excluded.image_url, '') THEN NULL
				ELSE link_previews.image_sha256
			END,
			image_downloaded_at = CASE
				WHEN COALESCE(link_previews.image_url, '') != COALESCE(excluded.image_url, '') THEN NULL
				ELSE link_previews.image_downloaded_at
			END,
			image_download_attempted_at = CASE
				WHEN COALESCE(link_previews.image_url, '') != COALESCE(excluded.image_url, '') THEN NULL
				ELSE link_previews.image_download_attempted_at
			END,
			fetched_at = excluded.fetched_at,
			last_error = excluded.last_error
	`, rawURL, canonicalURL, siteName, title, description, imageURL, time.Now().UTC().Format(time.RFC3339), nil)
	return err
}

func storedLinkPreviewFromFetch(rawURL string, preview *fetchedLinkPreview, fetchErr error) storedLinkPreview {
	row := storedLinkPreview{
		URL:       rawURL,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if preview != nil {
		row.CanonicalURL = sql.NullString{String: preview.CanonicalURL, Valid: preview.CanonicalURL != ""}
		row.SiteName = sql.NullString{String: preview.SiteName, Valid: preview.SiteName != ""}
		row.Title = sql.NullString{String: preview.Title, Valid: preview.Title != ""}
		row.Description = sql.NullString{String: preview.Description, Valid: preview.Description != ""}
		row.ImageURL = sql.NullString{String: preview.ImageURL, Valid: preview.ImageURL != ""}
	}
	if fetchErr != nil {
		row.LastError = sql.NullString{String: fetchErr.Error(), Valid: true}
	}
	return row
}

func (s *service) loadAuthorsByIDs(ctx context.Context, authorIDs []string) (map[string]db.User, map[string]db.UserAvatar, error) {
	authorMap := make(map[string]db.User)
	avatarMap := make(map[string]db.UserAvatar)
	if len(authorIDs) == 0 {
		return authorMap, avatarMap, nil
	}

	authors, err := s.store.Queries.GetUsersByIDs(ctx, authorIDs)
	if err != nil {
		s.logger.Error("get authors", "error", err)
		return nil, nil, huma.Error500InternalServerError("get authors")
	}
	for _, author := range authors {
		authorMap[author.ID] = author
	}

	avatars, err := s.store.Queries.GetUserAvatarsByUserIDs(ctx, authorIDs)
	if err != nil {
		s.logger.Error("get user avatars", "error", err)
		return nil, nil, huma.Error500InternalServerError("get author avatars")
	}
	for _, avatar := range avatars {
		avatarMap[avatar.UserID] = avatar
	}

	return authorMap, avatarMap, nil
}

func (s *service) loadSelfUserID(ctx context.Context) (string, error) {
	meta, err := s.store.Queries.GetArchiveMeta(ctx, "self_user_id")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		s.logger.Error("get archive meta", "error", err, "key", "self_user_id")
		return "", huma.Error500InternalServerError("get current user metadata")
	}
	return meta.Value, nil
}

func (s *service) loadMessageContexts(ctx context.Context, records []messageRecord) (map[string]db.Channel, map[string]db.Guild, error) {
	channelIDs := make([]string, 0)
	channelIDSet := make(map[string]bool)
	for _, record := range records {
		if !channelIDSet[record.ChannelID] {
			channelIDSet[record.ChannelID] = true
			channelIDs = append(channelIDs, record.ChannelID)
		}
	}

	channelMap := make(map[string]db.Channel)
	if len(channelIDs) > 0 {
		channels, err := s.store.Queries.GetChannelsByIDs(ctx, channelIDs)
		if err != nil {
			s.logger.Error("get channels", "error", err)
			return nil, nil, huma.Error500InternalServerError("get message channels")
		}
		for _, channel := range channels {
			channelMap[channel.ID] = channel
		}
	}

	guildIDs := make([]string, 0)
	guildIDSet := make(map[string]bool)
	for _, channel := range channelMap {
		if channel.GuildID.Valid && !guildIDSet[channel.GuildID.String] {
			guildIDSet[channel.GuildID.String] = true
			guildIDs = append(guildIDs, channel.GuildID.String)
		}
	}

	guildMap := make(map[string]db.Guild)
	if len(guildIDs) > 0 {
		guilds, err := s.store.Queries.GetGuildsByIDs(ctx, guildIDs)
		if err != nil {
			s.logger.Error("get guilds", "error", err)
			return nil, nil, huma.Error500InternalServerError("get message guilds")
		}
		for _, guild := range guilds {
			guildMap[guild.ID] = guild
		}
	}

	return channelMap, guildMap, nil
}

func extractMentionUserIDs(content string) []string {
	matches := mentionPattern.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil
	}

	userIDs := make([]string, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, match := range matches {
		if len(match) < 2 || seen[match[1]] {
			continue
		}
		seen[match[1]] = true
		userIDs = append(userIDs, match[1])
	}

	return userIDs
}

func extractLinkURLs(content string) []string {
	matches := linkPattern.FindAllString(content, -1)
	if len(matches) == 0 {
		return nil
	}

	urls := make([]string, 0, min(len(matches), maxLinkPreviewsPerMessage))
	seen := make(map[string]bool, len(matches))
	for _, match := range matches {
		cleaned := trimTrailingLinkPunctuation(match)
		if cleaned == "" || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		urls = append(urls, cleaned)
		if len(urls) == maxLinkPreviewsPerMessage {
			break
		}
	}

	return urls
}

func trimTrailingLinkPunctuation(value string) string {
	end := len(value)
	for end > 0 && strings.ContainsRune(".,!?;:)]", rune(value[end-1])) {
		end -= 1
	}
	return value[:end]
}

func (s *service) fetchLinkPreview(ctx context.Context, rawURL string) (*fetchedLinkPreview, error) {
	parsedURL, err := url.Parse(rawURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		return nil, fmt.Errorf("invalid preview url")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "discord-archiver/1.0 (+https://github.com/dontWatchMeCode/discord-archiver)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	client := s.previewClient
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("preview request returned %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType != "" && !strings.Contains(strings.ToLower(contentType), "html") {
		return nil, fmt.Errorf("preview content type %q not supported", contentType)
	}

	reader, err := charset.NewReader(resp.Body, contentType)
	if err != nil {
		return nil, err
	}

	tokenizer := html.NewTokenizer(io.LimitReader(reader, 1<<20))
	preview := &fetchedLinkPreview{}
	for {
		tt := tokenizer.Next()
		switch tt {
		case html.ErrorToken:
			if tokenizer.Err() == io.EOF {
				finalizeFetchedLinkPreview(preview, rawURL)
				if preview.Title == "" && preview.Description == "" && preview.ImageURL == "" && preview.SiteName == "" {
					return nil, fmt.Errorf("no preview metadata")
				}
				return preview, nil
			}
			return nil, tokenizer.Err()
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := tokenizer.Token()
			switch strings.ToLower(tok.Data) {
			case "title":
				if preview.Title == "" {
					if tokenizer.Next() == html.TextToken {
						preview.Title = strings.TrimSpace(tokenizer.Token().Data)
					}
				}
			case "meta":
				name := ""
				property := ""
				content := ""
				for _, attr := range tok.Attr {
					switch strings.ToLower(attr.Key) {
					case "name":
						name = strings.ToLower(attr.Val)
					case "property":
						property = strings.ToLower(attr.Val)
					case "content":
						content = strings.TrimSpace(attr.Val)
					}
				}
				applyMetaPreviewValue(preview, property, content)
				applyMetaPreviewValue(preview, name, content)
			case "link":
				rel := ""
				href := ""
				for _, attr := range tok.Attr {
					switch strings.ToLower(attr.Key) {
					case "rel":
						rel = strings.ToLower(attr.Val)
					case "href":
						href = strings.TrimSpace(attr.Val)
					}
				}
				if strings.Contains(rel, "canonical") && preview.CanonicalURL == "" {
					preview.CanonicalURL = href
				}
			}
		}
	}
}

func applyMetaPreviewValue(preview *fetchedLinkPreview, key string, value string) {
	if value == "" {
		return
	}
	switch key {
	case "og:title", "twitter:title":
		if preview.Title == "" {
			preview.Title = value
		}
	case "description", "og:description", "twitter:description":
		if preview.Description == "" {
			preview.Description = value
		}
	case "og:site_name", "twitter:site", "twitter:creator":
		if preview.SiteName == "" {
			preview.SiteName = strings.TrimPrefix(value, "@")
		}
	case "og:image", "twitter:image", "twitter:image:src":
		if preview.ImageURL == "" {
			preview.ImageURL = value
		}
	case "og:url", "twitter:url":
		if preview.CanonicalURL == "" {
			preview.CanonicalURL = value
		}
	}
}

func finalizeFetchedLinkPreview(preview *fetchedLinkPreview, fallbackURL string) {
	preview.Title = strings.TrimSpace(preview.Title)
	preview.Description = strings.TrimSpace(preview.Description)
	preview.SiteName = strings.TrimSpace(preview.SiteName)
	preview.CanonicalURL = strings.TrimSpace(preview.CanonicalURL)
	preview.ImageURL = strings.TrimSpace(preview.ImageURL)
	if preview.CanonicalURL == "" {
		preview.CanonicalURL = fallbackURL
	}
}

func hydrateLinkPreviewSummary(stored storedLinkPreview) (linkPreviewSummary, bool) {
	var imageURL *string
	if stored.ImageSHA256.Valid && stored.ImageSHA256.String != "" {
		localURL := mediaLocalURL(stored.ImageSHA256.String)
		imageURL = &localURL
	}

	preview := linkPreviewSummary{
		URL:          stored.URL,
		CanonicalURL: nullableString(stored.CanonicalURL),
		SiteName:     nullableString(stored.SiteName),
		Title:        nullableString(stored.Title),
		Description:  nullableString(stored.Description),
		ImageURL:     imageURL,
	}
	if preview.Title == nil && preview.Description == nil && preview.ImageURL == nil && preview.SiteName == nil {
		return linkPreviewSummary{}, false
	}
	return preview, true
}

func (s *service) loadGuildIconMap(ctx context.Context, guildIDs []string) (map[string]db.GuildIcon, error) {
	iconMap := make(map[string]db.GuildIcon)
	if len(guildIDs) == 0 {
		return iconMap, nil
	}

	icons, err := s.store.Queries.GetGuildIconsByGuildIDs(ctx, guildIDs)
	if err != nil {
		s.logger.Error("get guild icons", "error", err)
		return nil, huma.Error500InternalServerError("get guild icons")
	}

	for _, icon := range icons {
		iconMap[icon.GuildID] = icon
	}

	return iconMap, nil
}

func hydrateChannelSummary(channel db.Channel) channelSummary {
	return channelSummary{
		ID:        channel.ID,
		GuildID:   nullableString(channel.GuildID),
		Name:      nullableString(channel.Name),
		Type:      nullableInt64(channel.Type),
		Topic:     nullableString(channel.Topic),
		UpdatedAt: channel.UpdatedAt,
	}
}

func hydrateGuildSummary(guild db.Guild, iconMap map[string]db.GuildIcon) guildSummary {
	iconURL := nullableString(guild.IconUrl)
	if icon, ok := iconMap[guild.ID]; ok && icon.Sha256.Valid && icon.Sha256.String != "" {
		localURL := mediaLocalURL(icon.Sha256.String)
		iconURL = &localURL
	}

	return guildSummary{
		ID:        guild.ID,
		Name:      nullableString(guild.Name),
		IconURL:   iconURL,
		UpdatedAt: guild.UpdatedAt,
	}
}

func hydrateAuthorSummary(author db.User, avatarMap map[string]db.UserAvatar) authorSummary {
	avatarURL := nullableString(author.AvatarUrl)
	if avatar, hasAvatar := avatarMap[author.ID]; hasAvatar && avatar.Sha256.Valid && avatar.Sha256.String != "" {
		localURL := mediaLocalURL(avatar.Sha256.String)
		avatarURL = &localURL
	}

	return authorSummary{
		ID:         author.ID,
		Username:   nullableString(author.Username),
		GlobalName: nullableString(author.GlobalName),
		AvatarURL:  avatarURL,
		IsBot:      author.IsBot != 0,
	}
}

func hydrateAttachmentSummary(attachment db.Attachment) attachmentSummary {
	out := attachmentSummary{
		ID:                  attachment.ID,
		URL:                 attachment.Url,
		CanonicalURL:        attachment.CanonicalUrl,
		ProxyURL:            nullableString(attachment.ProxyUrl),
		Filename:            nullableString(attachment.Filename),
		ContentType:         nullableString(attachment.ContentType),
		SHA256:              nullableString(attachment.Sha256),
		DownloadedAt:        nullableString(attachment.DownloadedAt),
		DownloadAttemptedAt: nullableString(attachment.DownloadAttemptedAt),
	}
	if attachment.Sha256.Valid && attachment.Sha256.String != "" {
		localPath := attachmentLocalPath(attachment.Sha256.String)
		out.LocalPath = &localPath
	}
	return out
}

func hydrateMessageSummary(record messageRecord, authorMap map[string]db.User, avatarMap map[string]db.UserAvatar, attachmentMap map[string][]db.Attachment, linkPreviewMap map[string][]linkPreviewSummary) messageSummary {
	msg := messageSummary{
		ID:              record.ID,
		ChannelID:       record.ChannelID,
		GuildID:         nullableString(record.GuildID),
		AuthorID:        nullableString(record.AuthorID),
		CreatedAt:       record.CreatedAt,
		FirstSeenAt:     record.FirstSeenAt,
		LastSeenAt:      record.LastSeenAt,
		DeletedAt:       nullableString(record.DeletedAt),
		Content:         record.Content,
		EditedTimestamp: nullableString(record.EditedTimestamp),
		Attachments:     []attachmentSummary{},
		LinkPreviews:    linkPreviewMap[record.ID],
	}

	if record.AuthorID.Valid {
		if author, ok := authorMap[record.AuthorID.String]; ok {
			authorSummary := hydrateAuthorSummary(author, avatarMap)
			msg.Author = &authorSummary
		}
	}

	for _, userID := range extractMentionUserIDs(record.Content) {
		author, ok := authorMap[userID]
		if !ok {
			continue
		}
		msg.Mentions = append(msg.Mentions, hydrateAuthorSummary(author, avatarMap))
	}

	if msgAtts, ok := attachmentMap[record.ID]; ok {
		for _, a := range msgAtts {
			msg.Attachments = append(msg.Attachments, hydrateAttachmentSummary(a))
		}
	}

	return msg
}

func messageRecordFromChannelRow(row db.ListMessagesByChannelPaginatedRow) messageRecord {
	return messageRecord{
		ID:              row.ID,
		ChannelID:       row.ChannelID,
		GuildID:         row.GuildID,
		AuthorID:        row.AuthorID,
		CreatedAt:       row.CreatedAt,
		FirstSeenAt:     row.FirstSeenAt,
		LastSeenAt:      row.LastSeenAt,
		DeletedAt:       row.DeletedAt,
		Content:         row.Content,
		EditedTimestamp: row.EditedTimestamp,
	}
}

func messageRecordFromGetMessageRow(row db.GetMessageByIDRow) messageRecord {
	return messageRecord{
		ID:              row.ID,
		ChannelID:       row.ChannelID,
		GuildID:         row.GuildID,
		AuthorID:        row.AuthorID,
		CreatedAt:       row.CreatedAt,
		FirstSeenAt:     row.FirstSeenAt,
		LastSeenAt:      row.LastSeenAt,
		DeletedAt:       row.DeletedAt,
		Content:         row.Content,
		EditedTimestamp: row.EditedTimestamp,
	}
}

func messageRecordFromSearchRow(row db.SearchMessagesRow) messageRecord {
	return messageRecord{
		ID:              row.ID,
		ChannelID:       row.ChannelID,
		GuildID:         row.GuildID,
		AuthorID:        row.AuthorID,
		CreatedAt:       row.CreatedAt,
		FirstSeenAt:     row.FirstSeenAt,
		LastSeenAt:      row.LastSeenAt,
		DeletedAt:       row.DeletedAt,
		Content:         row.Content,
		EditedTimestamp: row.EditedTimestamp,
	}
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func nullableInt64(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}

func nullIfEmpty(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func normalizeMessageLimit(limit int) int {
	if limit <= 0 {
		return defaultMessageLimit
	}
	if limit > maxMessageLimit {
		return maxMessageLimit
	}
	return limit
}

func optionalStringParam(value string) interface{} {
	if value == "" {
		return nil
	}
	return value
}

func optionalStringParamPtr(value *string) interface{} {
	if value == nil {
		return nil
	}
	return *value
}

func paginationCursor(createdAt string, id string) (interface{}, sql.NullString, error) {
	if createdAt == "" && id == "" {
		return nil, sql.NullString{}, nil
	}
	if createdAt == "" || id == "" {
		return nil, sql.NullString{}, huma.Error400BadRequest("cursor_created_at and cursor_id must be provided together")
	}
	normalized, err := archive.NormalizeTimestamp(createdAt)
	if err != nil {
		return nil, sql.NullString{}, huma.Error400BadRequest("cursor_created_at must be a valid RFC3339 timestamp")
	}
	return normalized, sql.NullString{String: id, Valid: true}, nil
}

func mediaPaginationCursor(createdAt string, messageID string, attachmentID string) (interface{}, interface{}, interface{}, error) {
	if createdAt == "" && messageID == "" && attachmentID == "" {
		return nil, nil, nil, nil
	}
	if createdAt == "" || messageID == "" || attachmentID == "" {
		return nil, nil, nil, huma.Error400BadRequest("cursor_created_at, cursor_message_id, and cursor_attachment_id must be provided together")
	}
	normalized, err := archive.NormalizeTimestamp(createdAt)
	if err != nil {
		return nil, nil, nil, huma.Error400BadRequest("cursor_created_at must be a valid RFC3339 timestamp")
	}
	return normalized, messageID, attachmentID, nil
}

func normalizeOptionalTimestamp(value string, fieldName string) (*string, error) {
	if value == "" {
		return nil, nil
	}
	normalized, err := archive.NormalizeTimestamp(value)
	if err != nil {
		return nil, huma.Error400BadRequest(fmt.Sprintf("%s must be a valid RFC3339 timestamp", fieldName))
	}
	return &normalized, nil
}

func attachmentLocalPath(sha256Hash string) string {
	if len(sha256Hash) < 2 {
		return path.Join("sha256", sha256Hash)
	}
	return path.Join("sha256", sha256Hash[:2], sha256Hash)
}

func mediaLocalURL(sha256Hash string) string {
	return "/media/" + attachmentLocalPath(sha256Hash)
}
