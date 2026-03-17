package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Roachbones/discordless/discordless-go/internal/archive"
	"github.com/Roachbones/discordless/discordless-go/internal/db"
	"github.com/Roachbones/discordless/discordless-go/internal/discord"
)

var channelMessagesPath = regexp.MustCompile(`^/api/v[0-9]+/channels/([0-9]+)/messages$`)

type Service struct {
	archive *archive.Archive
}

func NewService(archive *archive.Archive) *Service {
	return &Service{archive: archive}
}

func (s *Service) IngestRESTMessages(ctx context.Context, requestURL string, responseBody []byte, observedAt time.Time) (int, error) {
	channelID, ok := parseChannelMessagesURL(requestURL)
	if !ok {
		return 0, fmt.Errorf("unsupported message endpoint: %s", requestURL)
	}

	trimmed := strings.TrimSpace(string(responseBody))
	if trimmed == "" || trimmed == "null" {
		return 0, nil
	}

	if strings.HasPrefix(trimmed, "{") {
		var single discord.Message
		if err := json.Unmarshal(responseBody, &single); err != nil {
			return 0, fmt.Errorf("decode message object: %w", err)
		}
		if single.ID == "" {
			return 0, nil
		}
		if single.ChannelID == "" {
			single.ChannelID = channelID
		}
		if err := s.ingestMessage(ctx, single, observedAt); err != nil {
			return 0, err
		}
		return 1, nil
	}

	var messages []discord.Message
	if err := json.Unmarshal(responseBody, &messages); err != nil {
		return 0, fmt.Errorf("decode message array: %w", err)
	}

	count := 0
	for _, message := range messages {
		if message.ID == "" {
			continue
		}
		if message.ChannelID == "" {
			message.ChannelID = channelID
		}
		if err := s.ingestMessage(ctx, message, observedAt); err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}

func (s *Service) ingestMessage(ctx context.Context, message discord.Message, observedAt time.Time) error {
	createdAt, err := message.CreatedAt()
	if err != nil {
		return err
	}

	tx, err := s.archive.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	queries := s.archive.Queries.WithTx(tx)
	observedAtText := observedAt.UTC().Format(time.RFC3339Nano)

	if message.GuildID != "" {
		if err := queries.UpsertGuild(ctx, db.UpsertGuildParams{
			ID:        message.GuildID,
			Name:      nullString(""),
			IconUrl:   nullString(""),
			UpdatedAt: observedAtText,
		}); err != nil {
			return fmt.Errorf("upsert guild: %w", err)
		}
	}

	if err := queries.UpsertChannel(ctx, db.UpsertChannelParams{
		ID:        message.ChannelID,
		GuildID:   nullString(message.GuildID),
		Name:      nullString(""),
		Type:      sql.NullInt64{},
		Topic:     sql.NullString{},
		UpdatedAt: observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert channel: %w", err)
	}

	avatarURL := avatarURL(message.Author.ID, message.Author.Avatar)
	if err := queries.UpsertUser(ctx, db.UpsertUserParams{
		ID:            message.Author.ID,
		Username:      nullString(message.Author.Username),
		GlobalName:    nullString(message.Author.GlobalName),
		Discriminator: nullString(message.Author.Discriminator),
		AvatarUrl:     nullString(avatarURL),
		IsBot:         boolToInt64(message.Author.Bot),
		UpdatedAt:     observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert user: %w", err)
	}

	if err := queries.UpsertMessage(ctx, db.UpsertMessageParams{
		ID:          message.ID,
		ChannelID:   message.ChannelID,
		GuildID:     nullString(message.GuildID),
		AuthorID:    nullString(message.Author.ID),
		CreatedAt:   createdAt.UTC().Format(time.RFC3339Nano),
		FirstSeenAt: observedAtText,
		LastSeenAt:  observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert message: %w", err)
	}

	rawJSON, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("marshal message json: %w", err)
	}

	if err := insertVersionIfChanged(ctx, queries, message, observedAtText, string(rawJSON)); err != nil {
		return err
	}

	if err := queries.DeleteAttachmentsForMessage(ctx, message.ID); err != nil {
		return fmt.Errorf("delete attachments: %w", err)
	}

	for _, attachment := range message.Attachments {
		if attachment.ID == "" || attachment.URL == "" {
			continue
		}
		canonicalURL := attachment.CanonicalURL()
		if canonicalURL == "" {
			canonicalURL = attachment.URL
		}
		if err := queries.InsertAttachment(ctx, db.InsertAttachmentParams{
			ID:           attachment.ID,
			MessageID:    message.ID,
			Url:          attachment.URL,
			CanonicalUrl: canonicalURL,
			ProxyUrl:     nullString(attachment.ProxyURL),
			Filename:     nullString(attachment.Filename),
			ContentType:  nullString(attachment.ContentType),
		}); err != nil {
			return fmt.Errorf("insert attachment: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

func insertVersionIfChanged(ctx context.Context, queries *db.Queries, message discord.Message, observedAtText string, rawJSON string) error {
	latest, err := queries.GetLatestMessageVersion(ctx, message.ID)
	if err == nil {
		if latest.Content == message.Content && latest.RawJson == rawJSON && sameNullString(latest.EditedTimestamp, message.EditedTimestamp) {
			return nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load latest message version: %w", err)
	}

	if err := queries.InsertMessageVersion(ctx, db.InsertMessageVersionParams{
		MessageID:       message.ID,
		ObservedAt:      observedAtText,
		EditedTimestamp: nullString(message.EditedTimestamp),
		Content:         message.Content,
		RawJson:         rawJSON,
	}); err != nil {
		return fmt.Errorf("insert message version: %w", err)
	}

	return nil
}

func parseChannelMessagesURL(requestURL string) (string, bool) {
	parsed, err := url.Parse(requestURL)
	if err != nil {
		return "", false
	}

	if !strings.EqualFold(parsed.Scheme, "https") {
		return "", false
	}

	host := strings.ToLower(parsed.Hostname())
	if host != "discord.com" && host != "www.discord.com" {
		return "", false
	}

	match := channelMessagesPath.FindStringSubmatch(parsed.Path)
	if len(match) != 2 {
		return "", false
	}
	return match[1], true
}

func avatarURL(userID string, avatarHash string) string {
	if userID == "" || avatarHash == "" {
		return ""
	}
	return fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png", userID, avatarHash)
}

func nullString(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func sameNullString(current sql.NullString, incoming string) bool {
	if !current.Valid && incoming == "" {
		return true
	}
	return current.Valid && current.String == incoming
}

func boolToInt64(value bool) int64 {
	if value {
		return 1
	}
	return 0
}
