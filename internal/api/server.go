package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"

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

type getMessageInput struct {
	MessageID string `path:"message_id" doc:"Discord message ID."`
}

type searchMessagesInput struct {
	Query           string `query:"query" doc:"Case-insensitive substring to match against the latest stored message content."`
	GuildID         string `query:"guild_id" doc:"Optional guild ID used to filter search results."`
	ChannelID       string `query:"channel_id" doc:"Optional channel ID used to filter search results."`
	CreatedAfter    string `query:"created_after" doc:"Optional inclusive lower bound for message creation time."`
	CreatedBefore   string `query:"created_before" doc:"Optional inclusive upper bound for message creation time."`
	Limit           int    `query:"limit" doc:"Maximum number of search results to return. Defaults to 50 and caps at 200."`
	CursorCreatedAt string `query:"cursor_created_at" doc:"Timestamp cursor for pagination. Get from next_cursor_created_at of previous response."`
	CursorID        string `query:"cursor_id" doc:"Message ID cursor for pagination. Get from next_cursor_id of previous response."`
}

type authorSummary struct {
	ID         string  `json:"id"`
	Username   *string `json:"username,omitempty"`
	GlobalName *string `json:"global_name,omitempty"`
	AvatarURL  *string `json:"avatar_url,omitempty"`
	IsBot      bool    `json:"is_bot"`
}

type attachmentSummary struct {
	ID                  string  `json:"id"`
	URL                 string  `json:"url"`
	CanonicalURL        string  `json:"canonical_url"`
	ProxyURL            *string `json:"proxy_url,omitempty"`
	Filename            *string `json:"filename,omitempty"`
	ContentType         *string `json:"content_type,omitempty"`
	SHA256              *string `json:"sha256,omitempty"`
	DownloadedAt        *string `json:"downloaded_at,omitempty"`
	DownloadAttemptedAt *string `json:"download_attempted_at,omitempty"`
	LocalPath           *string `json:"local_path,omitempty" doc:"Relative path within the configured media directory for the archived blob, if downloaded."`
}

type messageSummary struct {
	ID              string              `json:"id"`
	ChannelID       string              `json:"channel_id"`
	GuildID         *string             `json:"guild_id,omitempty"`
	AuthorID        *string             `json:"author_id,omitempty"`
	Author          *authorSummary      `json:"author,omitempty" doc:"Author data when author_id is present and user exists."`
	Attachments     []attachmentSummary `json:"attachments" doc:"List of attachments for this message."`
	CreatedAt       string              `json:"created_at"`
	FirstSeenAt     string              `json:"first_seen_at"`
	LastSeenAt      string              `json:"last_seen_at"`
	DeletedAt       *string             `json:"deleted_at,omitempty"`
	Content         string              `json:"content"`
	EditedTimestamp *string             `json:"edited_timestamp,omitempty"`
}

type listMessagesResponse struct {
	Body struct {
		Messages            []messageSummary `json:"messages"`
		NextCursorCreatedAt *string          `json:"next_cursor_created_at,omitempty" doc:"Cursor timestamp for the next page. Omitted if no more results."`
		NextCursorID        *string          `json:"next_cursor_id,omitempty" doc:"Cursor message ID for the next page. Omitted if no more results."`
	} `json:"body"`
}

type messageDetailResponse struct {
	Body struct {
		Message messageSummary `json:"message"`
		Channel channelSummary `json:"channel"`
		Guild   *guildSummary  `json:"guild,omitempty" doc:"Guild context for the message when the channel belongs to a guild."`
	} `json:"body"`
}

type searchMessageResult struct {
	Message messageSummary `json:"message"`
	Channel channelSummary `json:"channel"`
	Guild   *guildSummary  `json:"guild,omitempty" doc:"Guild context for the message when the channel belongs to a guild."`
}

type searchMessagesResponse struct {
	Body struct {
		Results             []searchMessageResult `json:"results"`
		NextCursorCreatedAt *string               `json:"next_cursor_created_at,omitempty" doc:"Cursor timestamp for the next page. Omitted if no more results."`
		NextCursorID        *string               `json:"next_cursor_id,omitempty" doc:"Cursor message ID for the next page. Omitted if no more results."`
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

	huma.Register(api, huma.Operation{
		OperationID: "search-messages",
		Method:      http.MethodGet,
		Path:        "/messages/search",
		Summary:     "Search latest message content across the archive",
		Errors:      []int{http.StatusBadRequest},
		Tags:        []string{"Messages"},
	}, service.searchMessages)

	huma.Register(api, huma.Operation{
		OperationID: "get-message",
		Method:      http.MethodGet,
		Path:        "/messages/{message_id}",
		Summary:     "Get a single message with context",
		Errors:      []int{http.StatusNotFound},
		Tags:        []string{"Messages"},
	}, service.getMessage)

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

	records := make([]messageRecord, 0, len(rows))
	for _, row := range rows {
		records = append(records, messageRecord{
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
		})
	}

	authorMap, attachmentMap, err := s.loadMessageRelations(ctx, records)
	if err != nil {
		return nil, err
	}

	items := make([]messageSummary, 0, len(rows))
	for _, record := range records {
		items = append(items, hydrateMessageSummary(record, authorMap, attachmentMap))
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

	record := messageRecord{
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

	authorMap, attachmentMap, err := s.loadMessageRelations(ctx, []messageRecord{record})
	if err != nil {
		return nil, err
	}

	channel, err := s.store.Queries.GetChannelByID(ctx, record.ChannelID)
	if err != nil {
		s.logger.Error("get channel", "error", err, "channel_id", record.ChannelID, "message_id", input.MessageID)
		return nil, huma.Error500InternalServerError("get message channel context")
	}

	out := &messageDetailResponse{}
	out.Body.Message = hydrateMessageSummary(record, authorMap, attachmentMap)
	out.Body.Channel = hydrateChannelSummary(channel)

	if channel.GuildID.Valid {
		guild, err := s.store.Queries.GetGuildByID(ctx, channel.GuildID.String)
		if err != nil {
			if !errors.Is(err, sql.ErrNoRows) {
				s.logger.Error("get guild", "error", err, "guild_id", channel.GuildID.String, "message_id", input.MessageID)
				return nil, huma.Error500InternalServerError("get message guild context")
			}
		} else {
			guildSummary := hydrateGuildSummary(guild)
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

	limit := input.Limit
	if limit <= 0 {
		limit = defaultMessageLimit
	}
	if limit > maxMessageLimit {
		limit = maxMessageLimit
	}

	var guildID interface{}
	if input.GuildID != "" {
		guildID = input.GuildID
	}

	var channelID interface{}
	if input.ChannelID != "" {
		channelID = input.ChannelID
	}

	var createdAfter interface{}
	if input.CreatedAfter != "" {
		createdAfter = input.CreatedAfter
	}

	var createdBefore interface{}
	if input.CreatedBefore != "" {
		createdBefore = input.CreatedBefore
	}

	var cursorCreatedAt interface{}
	var cursorID sql.NullString
	if input.CursorCreatedAt != "" && input.CursorID != "" {
		cursorCreatedAt = input.CursorCreatedAt
		cursorID = sql.NullString{String: input.CursorID, Valid: true}
	}

	rows, err := s.store.Queries.SearchMessages(ctx, db.SearchMessagesParams{
		Query:           sql.NullString{String: query, Valid: true},
		GuildID:         guildID,
		ChannelID:       channelID,
		CreatedAfter:    createdAfter,
		CreatedBefore:   createdBefore,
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
		records = append(records, messageRecord{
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
		})
	}

	authorMap, attachmentMap, err := s.loadMessageRelations(ctx, records)
	if err != nil {
		return nil, err
	}

	channelMap, guildMap, err := s.loadMessageContexts(ctx, records)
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
			Message: hydrateMessageSummary(record, authorMap, attachmentMap),
			Channel: hydrateChannelSummary(channel),
		}
		if channel.GuildID.Valid {
			if guild, ok := guildMap[channel.GuildID.String]; ok {
				guildSummary := hydrateGuildSummary(guild)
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

func (s *service) loadMessageRelations(ctx context.Context, records []messageRecord) (map[string]db.User, map[string][]db.Attachment, error) {
	authorIDs := make([]string, 0)
	authorIDSet := make(map[string]bool)
	messageIDs := make([]string, 0, len(records))
	for _, record := range records {
		messageIDs = append(messageIDs, record.ID)
		if record.AuthorID.Valid && !authorIDSet[record.AuthorID.String] {
			authorIDSet[record.AuthorID.String] = true
			authorIDs = append(authorIDs, record.AuthorID.String)
		}
	}

	authorMap := make(map[string]db.User)
	if len(authorIDs) > 0 {
		authors, err := s.store.Queries.GetUsersByIDs(ctx, authorIDs)
		if err != nil {
			s.logger.Error("get authors", "error", err)
			return nil, nil, huma.Error500InternalServerError("get message authors")
		}
		for _, author := range authors {
			authorMap[author.ID] = author
		}
	}

	attachments, err := s.store.Queries.GetAttachmentsByMessageIDs(ctx, messageIDs)
	if err != nil {
		s.logger.Error("get attachments", "error", err)
		return nil, nil, huma.Error500InternalServerError("get message attachments")
	}

	attachmentMap := make(map[string][]db.Attachment)
	for _, attachment := range attachments {
		attachmentMap[attachment.MessageID] = append(attachmentMap[attachment.MessageID], attachment)
	}

	return authorMap, attachmentMap, nil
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

func hydrateGuildSummary(guild db.Guild) guildSummary {
	return guildSummary{
		ID:        guild.ID,
		Name:      nullableString(guild.Name),
		IconURL:   nullableString(guild.IconUrl),
		UpdatedAt: guild.UpdatedAt,
	}
}

func hydrateMessageSummary(record messageRecord, authorMap map[string]db.User, attachmentMap map[string][]db.Attachment) messageSummary {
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
			msg.Author = &authorSummary{
				ID:         author.ID,
				Username:   nullableString(author.Username),
				GlobalName: nullableString(author.GlobalName),
				AvatarURL:  nullableString(author.AvatarUrl),
				IsBot:      author.IsBot != 0,
			}
		}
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

func attachmentLocalPath(sha256Hash string) string {
	if len(sha256Hash) < 2 {
		return path.Join("sha256", sha256Hash)
	}
	return path.Join("sha256", sha256Hash[:2], sha256Hash)
}
