package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	webembed "github.com/dontWatchMeCode/discord-archiver"
	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

var mentionPattern = regexp.MustCompile(`<@!?(\d+)>`)

const (
	defaultMessageLimit = 50
	maxMessageLimit     = 200

	webUICSP = "default-src 'self'; base-uri 'self'; frame-ancestors 'none'; object-src 'none'"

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
        <li><a href="/api/docs">/api/docs</a> - API documentation</li>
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

type messageSummary struct {
	ID              string              `json:"id" doc:"Discord message ID." example:"message-2"`
	ChannelID       string              `json:"channel_id" doc:"Channel that contains the message." example:"channel-1"`
	GuildID         *string             `json:"guild_id,omitempty" doc:"Guild that contains the message when applicable." example:"guild-1"`
	AuthorID        *string             `json:"author_id,omitempty" doc:"Author ID captured on the message." example:"user-1"`
	Author          *authorSummary      `json:"author,omitempty" doc:"Author data when author_id is present and user exists."`
	Mentions        []authorSummary     `json:"mentions,omitempty" doc:"Resolved users mentioned in the message content, in appearance order."`
	Attachments     []attachmentSummary `json:"attachments" doc:"List of attachments for this message."`
	CreatedAt       string              `json:"created_at" doc:"Message creation timestamp." example:"2026-03-21T10:11:00Z"`
	FirstSeenAt     string              `json:"first_seen_at" doc:"When the archiver first observed the message." example:"2026-03-21T10:11:00Z"`
	LastSeenAt      string              `json:"last_seen_at" doc:"When the archiver last observed the message." example:"2026-03-21T10:11:30Z"`
	DeletedAt       *string             `json:"deleted_at,omitempty" doc:"Deletion timestamp when the message has been marked deleted." example:"2026-03-21T10:15:00Z"`
	Content         string              `json:"content" doc:"Latest stored message content." example:"archive keyword"`
	EditedTimestamp *string             `json:"edited_timestamp,omitempty" doc:"Discord edited timestamp from the latest stored message version." example:"2026-03-21T10:11:30Z"`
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
	mux := http.NewServeMux()
	config := huma.DefaultConfig("Discord Archiver API", "0.1.0")
	config.Info.Description = "HTTP API for querying a local Discord archive database."
	config.OpenAPIPath = "/api/openapi"
	config.DocsPath = "/api/docs"
	api := humago.New(mux, config)
	service := &service{logger: logger, store: store}

	huma.Register(api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/api/healthz",
		Summary:     "Check API health",
		Tags:        []string{"Meta"},
	}, service.health)

	huma.Register(api, huma.Operation{
		OperationID: "get-stats",
		Method:      http.MethodGet,
		Path:        "/api/stats",
		Summary:     "Get archive statistics",
		Tags:        []string{"Meta"},
	}, service.stats)

	huma.Register(api, huma.Operation{
		OperationID: "get-current-user",
		Method:      http.MethodGet,
		Path:        "/api/users/@me",
		Summary:     "Get the archived current user",
		Errors:      []int{http.StatusNotFound},
		Tags:        []string{"Meta"},
	}, service.getCurrentUser)

	huma.Register(api, huma.Operation{
		OperationID: "list-guilds",
		Method:      http.MethodGet,
		Path:        "/api/guilds",
		Summary:     "List archived guilds",
		Description: "Returns guild navigation data sourced from the archive database.",
		Tags:        []string{"Guilds"},
	}, service.listGuilds)

	huma.Register(api, huma.Operation{
		OperationID: "list-channels",
		Method:      http.MethodGet,
		Path:        "/api/channels",
		Summary:     "List archived channels",
		Description: "Returns archived channels, optionally filtered to a single guild.",
		Tags:        []string{"Channels"},
	}, service.listChannels)

	huma.Register(api, huma.Operation{
		OperationID: "list-channel-messages",
		Method:      http.MethodGet,
		Path:        "/api/channels/{channel_id}/messages",
		Summary:     "List latest message snapshots for a channel",
		Description: "Returns paginated message history using the latest stored version for each message.",
		Tags:        []string{"Messages"},
	}, service.listMessages)

	huma.Register(api, huma.Operation{
		OperationID: "list-channel-recipients",
		Method:      http.MethodGet,
		Path:        "/api/channels/{channel_id}/recipients",
		Summary:     "List archived DM recipients for a channel",
		Description: "Returns known channel recipients when the archive captured DM recipient metadata.",
		Tags:        []string{"Channels"},
	}, service.listChannelRecipients)

	huma.Register(api, huma.Operation{
		OperationID: "search-messages",
		Method:      http.MethodGet,
		Path:        "/api/messages/search",
		Summary:     "Search latest message content across the archive",
		Description: "Searches the latest stored content for each archived message with optional guild, channel, date, and cursor filters.",
		Errors:      []int{http.StatusBadRequest},
		Tags:        []string{"Messages"},
	}, service.searchMessages)

	huma.Register(api, huma.Operation{
		OperationID: "get-message",
		Method:      http.MethodGet,
		Path:        "/api/messages/{message_id}",
		Summary:     "Get a single message with context",
		Description: "Returns one message with its latest content snapshot, attachments, author, channel, and guild context.",
		Errors:      []int{http.StatusNotFound},
		Tags:        []string{"Messages"},
	}, service.getMessage)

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
		http.ServeFileFS(w, r, assets, filePath)
	})
	return mux
}

func applyWebUISecurityHeaders(header http.Header) {
	header.Set("Content-Security-Policy", webUICSP)
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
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
	logger *slog.Logger
	store  *archive.Archive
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

	authorMap, avatarMap, attachmentMap, err := s.loadMessageRelations(ctx, records)
	if err != nil {
		return nil, err
	}

	items := make([]messageSummary, 0, len(rows))
	for _, record := range records {
		items = append(items, hydrateMessageSummary(record, authorMap, avatarMap, attachmentMap))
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

	authorMap, avatarMap, attachmentMap, err := s.loadMessageRelations(ctx, []messageRecord{record})
	if err != nil {
		return nil, err
	}

	channel, err := s.store.Queries.GetChannelByID(ctx, record.ChannelID)
	if err != nil {
		s.logger.Error("get channel", "error", err, "channel_id", record.ChannelID, "message_id", input.MessageID)
		return nil, huma.Error500InternalServerError("get message channel context")
	}

	out := &messageDetailResponse{}
	out.Body.Message = hydrateMessageSummary(record, authorMap, avatarMap, attachmentMap)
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

	authorMap, avatarMap, attachmentMap, err := s.loadMessageRelations(ctx, records)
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
			Message: hydrateMessageSummary(record, authorMap, avatarMap, attachmentMap),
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

func (s *service) loadMessageRelations(ctx context.Context, records []messageRecord) (map[string]db.User, map[string]db.UserAvatar, map[string][]db.Attachment, error) {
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
		return nil, nil, nil, err
	}

	attachments, err := s.store.Queries.GetAttachmentsByMessageIDs(ctx, messageIDs)
	if err != nil {
		s.logger.Error("get attachments", "error", err)
		return nil, nil, nil, huma.Error500InternalServerError("get message attachments")
	}

	attachmentMap := make(map[string][]db.Attachment)
	for _, attachment := range attachments {
		attachmentMap[attachment.MessageID] = append(attachmentMap[attachment.MessageID], attachment)
	}

	return authorMap, avatarMap, attachmentMap, nil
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

func hydrateMessageSummary(record messageRecord, authorMap map[string]db.User, avatarMap map[string]db.UserAvatar, attachmentMap map[string][]db.Attachment) messageSummary {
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
			att := attachmentSummary{
				ID:                  a.ID,
				URL:                 a.Url,
				CanonicalURL:        a.CanonicalUrl,
				ProxyURL:            nullableString(a.ProxyUrl),
				Filename:            nullableString(a.Filename),
				ContentType:         nullableString(a.ContentType),
				SHA256:              nullableString(a.Sha256),
				DownloadedAt:        nullableString(a.DownloadedAt),
				DownloadAttemptedAt: nullableString(a.DownloadAttemptedAt),
			}
			if a.Sha256.Valid && a.Sha256.String != "" {
				localPath := attachmentLocalPath(a.Sha256.String)
				att.LocalPath = &localPath
			}
			msg.Attachments = append(msg.Attachments, att)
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
