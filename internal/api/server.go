package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

const (
	defaultMessageLimit = 50
	maxMessageLimit     = 200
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
	ID        string  `json:"id"`
	Name      *string `json:"name,omitempty"`
	IconURL   *string `json:"icon_url,omitempty"`
	UpdatedAt string  `json:"updated_at"`
}

type listGuildsResponse struct {
	Body []guildSummary `json:"body"`
}

type listChannelsInput struct {
	GuildID string `query:"guild_id" doc:"Optional guild ID used to filter channels."`
}

type channelSummary struct {
	ID        string  `json:"id"`
	GuildID   *string `json:"guild_id,omitempty"`
	Name      *string `json:"name,omitempty"`
	Type      *int64  `json:"type,omitempty"`
	Topic     *string `json:"topic,omitempty"`
	UpdatedAt string  `json:"updated_at"`
}

type listChannelsResponse struct {
	Body []channelSummary `json:"body"`
}

type listMessagesInput struct {
	ChannelID       string `path:"channel_id" doc:"Discord channel ID."`
	Limit           int    `query:"limit" doc:"Maximum number of messages to return. Defaults to 50 and caps at 200."`
	CursorCreatedAt string `query:"cursor_created_at" doc:"Timestamp cursor for pagination. Get from next_cursor_created_at of previous response."`
	CursorID        string `query:"cursor_id" doc:"Message ID cursor for pagination. Get from next_cursor_id of previous response."`
}

type messageSummary struct {
	ID              string  `json:"id"`
	ChannelID       string  `json:"channel_id"`
	GuildID         *string `json:"guild_id,omitempty"`
	AuthorID        *string `json:"author_id,omitempty"`
	CreatedAt       string  `json:"created_at"`
	FirstSeenAt     string  `json:"first_seen_at"`
	LastSeenAt      string  `json:"last_seen_at"`
	DeletedAt       *string `json:"deleted_at,omitempty"`
	Content         string  `json:"content"`
	EditedTimestamp *string `json:"edited_timestamp,omitempty"`
}

type listMessagesResponse struct {
	Body struct {
		Messages            []messageSummary `json:"messages"`
		NextCursorCreatedAt *string          `json:"next_cursor_created_at,omitempty" doc:"Cursor timestamp for the next page. Omitted if no more results."`
		NextCursorID        *string          `json:"next_cursor_id,omitempty" doc:"Cursor message ID for the next page. Omitted if no more results."`
	} `json:"body"`
}

func NewServer(listen string, logger *slog.Logger, store *archive.Archive) *Server {
	return &Server{
		logger: logger,
		listen: listen,
		httpServer: &http.Server{
			Addr:    listen,
			Handler: NewHandler(logger, store),
		},
	}
}

func NewHandler(logger *slog.Logger, store *archive.Archive) http.Handler {
	mux := http.NewServeMux()
	config := huma.DefaultConfig("Discord Archiver API", "0.1.0")
	config.Info.Description = "HTTP API for querying a local Discord archive database."
	api := humago.New(mux, config)
	service := &service{logger: logger, store: store}

	huma.Register(api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/healthz",
		Summary:     "Check API health",
		Tags:        []string{"Meta"},
	}, service.health)

	huma.Register(api, huma.Operation{
		OperationID: "get-stats",
		Method:      http.MethodGet,
		Path:        "/stats",
		Summary:     "Get archive statistics",
		Tags:        []string{"Meta"},
	}, service.stats)

	huma.Register(api, huma.Operation{
		OperationID: "list-guilds",
		Method:      http.MethodGet,
		Path:        "/guilds",
		Summary:     "List archived guilds",
		Tags:        []string{"Guilds"},
	}, service.listGuilds)

	huma.Register(api, huma.Operation{
		OperationID: "list-channels",
		Method:      http.MethodGet,
		Path:        "/channels",
		Summary:     "List archived channels",
		Tags:        []string{"Channels"},
	}, service.listChannels)

	huma.Register(api, huma.Operation{
		OperationID: "list-channel-messages",
		Method:      http.MethodGet,
		Path:        "/channels/{channel_id}/messages",
		Summary:     "List latest message snapshots for a channel",
		Tags:        []string{"Messages"},
	}, service.listMessages)

	mux.Handle("/", http.RedirectHandler("/docs", http.StatusFound))
	return mux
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

func (s *service) listGuilds(ctx context.Context, _ *struct{}) (*listGuildsResponse, error) {
	guilds, err := s.store.Queries.ListGuilds(ctx)
	if err != nil {
		s.logger.Error("list guilds", "error", err)
		return nil, huma.Error500InternalServerError("list archived guilds")
	}

	items := make([]guildSummary, 0, len(guilds))
	for _, g := range guilds {
		items = append(items, guildSummary{
			ID:        g.ID,
			Name:      nullableString(g.Name),
			IconURL:   nullableString(g.IconUrl),
			UpdatedAt: g.UpdatedAt,
		})
	}

	return &listGuildsResponse{Body: items}, nil
}

func (s *service) listChannels(ctx context.Context, input *listChannelsInput) (*listChannelsResponse, error) {
	var guildID interface{}
	if input.GuildID != "" {
		guildID = input.GuildID
	}

	channels, err := s.store.Queries.ListChannels(ctx, guildID)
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

func (s *service) listMessages(ctx context.Context, input *listMessagesInput) (*listMessagesResponse, error) {
	limit := input.Limit
	if limit <= 0 {
		limit = defaultMessageLimit
	}
	if limit > maxMessageLimit {
		limit = maxMessageLimit
	}

	var cursorCreatedAt interface{}
	var cursorID sql.NullString
	if input.CursorCreatedAt != "" && input.CursorID != "" {
		cursorCreatedAt = input.CursorCreatedAt
		cursorID = sql.NullString{String: input.CursorID, Valid: true}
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

	items := make([]messageSummary, 0, len(rows))
	for _, row := range rows {
		items = append(items, messageSummary{
			ID:              row.ID,
			ChannelID:       row.ChannelID,
			GuildID:         nullableString(row.GuildID),
			AuthorID:        nullableString(row.AuthorID),
			CreatedAt:       row.CreatedAt,
			FirstSeenAt:     row.FirstSeenAt,
			LastSeenAt:      row.LastSeenAt,
			DeletedAt:       nullableString(row.DeletedAt),
			Content:         row.Content,
			EditedTimestamp: nullableString(row.EditedTimestamp),
		})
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
