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

	"github.com/dontWatchMeCode/discord-archiver/internal/archive"
	"github.com/dontWatchMeCode/discord-archiver/internal/db"
	"github.com/dontWatchMeCode/discord-archiver/internal/discord"
)

var channelMessagesPath = regexp.MustCompile(`^/api/v[0-9]+/channels/([0-9]+)/messages$`)
var guildChannelsPath = regexp.MustCompile(`^/api/v[0-9]+/guilds/([0-9]+)/channels$`)
var guildPath = regexp.MustCompile(`^/api/v[0-9]+/guilds/([0-9]+)$`)
var guildProfilePath = regexp.MustCompile(`^/api/v[0-9]+/guilds/([0-9]+)/profile$`)
var userGuildsPath = regexp.MustCompile(`^/api/v[0-9]+/users/@me/guilds$`)
var userMePath = regexp.MustCompile(`^/api/v[0-9]+/users/@me$`)
var channelPath = regexp.MustCompile(`^/api/v[0-9]+/channels/([0-9]+)$`)

type Service struct {
	archive *archive.Archive
}

func NewService(archive *archive.Archive) *Service {
	return &Service{archive: archive}
}

func (s *Service) IngestRESTResponse(ctx context.Context, requestURL string, responseBody []byte, observedAt time.Time) (string, int, error) {
	if channelID, ok := parseChannelMessagesURL(requestURL); ok {
		count, err := s.ingestRESTMessagesForChannel(ctx, channelID, responseBody, observedAt)
		return "messages", count, err
	}

	if guildID, ok := parseGuildChannelsURL(requestURL); ok {
		count, err := s.IngestRESTGuildChannels(ctx, guildID, responseBody, observedAt)
		return "guild_channels", count, err
	}

	if guildID, ok := parseGuildURL(requestURL); ok {
		count, err := s.IngestRESTGuild(ctx, guildID, responseBody, observedAt)
		return "guild", count, err
	}

	if guildID, ok := parseGuildProfileURL(requestURL); ok {
		count, err := s.IngestRESTGuildProfile(ctx, guildID, responseBody, observedAt)
		return "guild_profile", count, err
	}

	if parseUserGuildsURL(requestURL) {
		count, err := s.IngestRESTGuildList(ctx, responseBody, observedAt)
		return "user_guilds", count, err
	}

	if parseUserMeURL(requestURL) {
		count, err := s.IngestRESTCurrentUser(ctx, responseBody, observedAt)
		return "current_user", count, err
	}

	if _, ok := parseChannelURL(requestURL); ok {
		count, err := s.IngestRESTChannel(ctx, responseBody, observedAt)
		return "channel", count, err
	}

	return "", 0, nil
}

func (s *Service) IngestRESTMessages(ctx context.Context, requestURL string, responseBody []byte, observedAt time.Time) (int, error) {
	channelID, ok := parseChannelMessagesURL(requestURL)
	if !ok {
		return 0, fmt.Errorf("unsupported message endpoint: %s", requestURL)
	}
	return s.ingestRESTMessagesForChannel(ctx, channelID, responseBody, observedAt)
}

func (s *Service) ingestRESTMessagesForChannel(ctx context.Context, channelID string, responseBody []byte, observedAt time.Time) (int, error) {
	trimmed, ok := nonNullJSONBody(responseBody)
	if !ok {
		return 0, nil
	}

	if strings.HasPrefix(trimmed, "{") {
		var single discord.Message
		if err := json.Unmarshal(responseBody, &single); err != nil {
			return 0, fmt.Errorf("decode message object: %w", err)
		}
		stored, err := s.ingestRESTMessage(ctx, channelID, single, observedAt)
		if err != nil {
			return 0, err
		}
		if !stored {
			return 0, nil
		}
		return 1, nil
	}

	var messages []discord.Message
	if err := json.Unmarshal(responseBody, &messages); err != nil {
		return 0, fmt.Errorf("decode message array: %w", err)
	}

	count := 0
	for _, message := range messages {
		stored, err := s.ingestRESTMessage(ctx, channelID, message, observedAt)
		if err != nil {
			return count, err
		}
		if stored {
			count++
		}
	}

	return count, nil
}

func (s *Service) ingestRESTMessage(ctx context.Context, channelID string, message discord.Message, observedAt time.Time) (bool, error) {
	if message.ID == "" {
		return false, nil
	}
	if message.ChannelID == "" {
		message.ChannelID = channelID
	}
	if err := s.ingestMessage(ctx, message, observedAt); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) IngestRESTGuild(ctx context.Context, guildID string, responseBody []byte, observedAt time.Time) (int, error) {
	var guild discord.Guild
	ok, err := decodeNonNullJSON(responseBody, &guild, "decode guild object")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	if guild.ID == "" {
		guild.ID = guildID
	}
	applyEffectiveGuildFields(&guild, guildID)
	if guild.ID == "" {
		return 0, nil
	}
	if err := s.upsertGuild(ctx, guild, observedAt); err != nil {
		return 0, err
	}
	return 1, nil
}

func (s *Service) IngestRESTGuildProfile(ctx context.Context, guildID string, responseBody []byte, observedAt time.Time) (int, error) {
	var guild discord.Guild
	ok, err := decodeNonNullJSON(responseBody, &guild, "decode guild profile object")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}

	guild = discord.Guild{
		ID:   firstNonEmpty(guild.EffectiveID(), guildID),
		Name: guild.EffectiveName(),
	}
	if guild.ID == "" || guild.Name == "" {
		return 0, nil
	}
	if err := s.upsertGuild(ctx, guild, observedAt); err != nil {
		return 0, err
	}
	return 1, nil
}

func (s *Service) IngestRESTGuildList(ctx context.Context, responseBody []byte, observedAt time.Time) (int, error) {
	var guilds []discord.Guild
	ok, err := decodeNonNullJSON(responseBody, &guilds, "decode guild list")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}

	count := 0
	for _, guild := range guilds {
		applyEffectiveGuildFields(&guild, "")
		if guild.ID == "" {
			continue
		}
		if err := s.upsertGuild(ctx, guild, observedAt); err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}

func (s *Service) IngestRESTCurrentUser(ctx context.Context, responseBody []byte, observedAt time.Time) (int, error) {
	var user discord.User
	ok, err := decodeNonNullJSON(responseBody, &user, "decode current user")
	if err != nil {
		return 0, err
	}
	if !ok || user.ID == "" {
		return 0, nil
	}

	if err := s.withArchiveTx(ctx, observedAt, "current user transaction", func(queries *db.Queries, observedAtText string) error {
		return s.upsertSelfUserTx(ctx, queries, user, observedAtText)
	}); err != nil {
		return 0, err
	}

	return 1, nil
}

func applyEffectiveGuildFields(guild *discord.Guild, fallbackID string) {
	guild.ID = firstNonEmpty(guild.EffectiveID(), fallbackID)
	guild.Name = guild.EffectiveName()
	guild.Icon = guild.EffectiveIcon()
}

func (s *Service) IngestGatewayPayload(ctx context.Context, payload []byte, observedAt time.Time) (int, error) {
	var envelope discord.GatewayPayload
	ok, err := decodeNonNullJSON(payload, &envelope, "decode gateway payload")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	if envelope.T != "READY" {
		return 0, nil
	}

	var ready discord.ReadyEvent
	if err := json.Unmarshal(envelope.D, &ready); err != nil {
		return 0, fmt.Errorf("decode READY payload: %w", err)
	}

	count := 0
	err = s.withArchiveTx(ctx, observedAt, "gateway transaction", func(queries *db.Queries, observedAtText string) error {
		if ready.User.ID != "" {
			if err := s.upsertSelfUserTx(ctx, queries, ready.User, observedAtText); err != nil {
				return err
			}
		}

		for _, guild := range ready.Guilds {
			if err := s.upsertReadyGuildTx(ctx, queries, guild, observedAtText); err != nil {
				return err
			}
			count++
			if err := s.upsertReadyChannelsTx(ctx, queries, guild, observedAtText); err != nil {
				return err
			}
		}

		for _, channel := range ready.PrivateChannels {
			if channel.ID == "" {
				continue
			}
			if err := s.upsertChannelTx(ctx, queries, channel, observedAtText); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	if err != nil {
		return count, err
	}
	return count, nil
}

func (s *Service) upsertReadyGuildTx(ctx context.Context, queries *db.Queries, guild discord.ReadyGuild, observedAtText string) error {
	return s.upsertGuildTx(ctx, queries, discord.Guild{
		ID:         guild.ID,
		Properties: &guild.Properties,
	}, observedAtText)
}

func (s *Service) upsertReadyChannelsTx(ctx context.Context, queries *db.Queries, guild discord.ReadyGuild, observedAtText string) error {
	for _, channel := range guild.Channels {
		channel.GuildID = guild.ID
		if err := s.upsertChannelTx(ctx, queries, channel, observedAtText); err != nil {
			return err
		}
	}

	for _, thread := range guild.Threads {
		if err := s.upsertChannelTx(ctx, queries, discord.Channel{
			ID:      thread.ID,
			GuildID: guild.ID,
			Name:    thread.Name,
		}, observedAtText); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) IngestRESTGuildChannels(ctx context.Context, guildID string, responseBody []byte, observedAt time.Time) (int, error) {
	var channels []discord.Channel
	ok, err := decodeNonNullJSON(responseBody, &channels, "decode guild channels")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}

	count := 0
	for _, channel := range channels {
		if channel.ID == "" {
			continue
		}
		if channel.GuildID == "" {
			channel.GuildID = guildID
		}
		if err := s.upsertChannel(ctx, channel, observedAt); err != nil {
			return count, err
		}
		count++
	}

	return count, nil
}

func (s *Service) IngestRESTChannel(ctx context.Context, responseBody []byte, observedAt time.Time) (int, error) {
	var channel discord.Channel
	ok, err := decodeNonNullJSON(responseBody, &channel, "decode channel object")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, nil
	}
	if channel.ID == "" {
		return 0, nil
	}
	if err := s.upsertChannel(ctx, channel, observedAt); err != nil {
		return 0, err
	}
	return 1, nil
}

func (s *Service) ingestMessage(ctx context.Context, message discord.Message, observedAt time.Time) error {
	createdAt, err := message.CreatedAt()
	if err != nil {
		return err
	}

	rawJSON, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("marshal message json: %w", err)
	}

	return s.withArchiveTx(ctx, observedAt, "message transaction", func(queries *db.Queries, observedAtText string) error {
		if err := s.upsertMessageContextTx(ctx, queries, message, observedAtText); err != nil {
			return err
		}
		if err := s.upsertMessageAuthorTx(ctx, queries, message.Author, observedAtText); err != nil {
			return err
		}
		if err := s.upsertMessageRecordTx(ctx, queries, message, createdAt, observedAtText, string(rawJSON)); err != nil {
			return err
		}
		return s.replaceMessageAttachmentsTx(ctx, queries, message, observedAtText)
	})
}

func (s *Service) upsertMessageContextTx(ctx context.Context, queries *db.Queries, message discord.Message, observedAtText string) error {
	if message.GuildID != "" {
		if err := s.upsertGuildTx(ctx, queries, discord.Guild{ID: message.GuildID}, observedAtText); err != nil {
			return err
		}
	}
	if err := s.upsertChannelTx(ctx, queries, discord.Channel{ID: message.ChannelID, GuildID: message.GuildID}, observedAtText); err != nil {
		return err
	}
	return nil
}

func (s *Service) upsertMessageAuthorTx(ctx context.Context, queries *db.Queries, author discord.User, observedAtText string) error {
	if author.ID == "" {
		return nil
	}

	avatarURL := discord.UserAvatarURL(author.ID, author.Avatar)
	if err := queries.UpsertUser(ctx, db.UpsertUserParams{
		ID:         author.ID,
		Username:   nullString(author.Username),
		GlobalName: nullString(author.GlobalName),
		AvatarUrl:  nullString(avatarURL),
		IsBot:      boolToInt64(author.Bot),
		UpdatedAt:  observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert user: %w", err)
	}
	if avatarURL == "" {
		return nil
	}
	if err := queries.UpsertUserAvatar(ctx, db.UpsertUserAvatarParams{
		UserID:     author.ID,
		AvatarUrl:  avatarURL,
		LastSeenAt: nullString(observedAtText),
	}); err != nil {
		return fmt.Errorf("upsert user avatar: %w", err)
	}
	return nil
}

func (s *Service) upsertSelfUserTx(ctx context.Context, queries *db.Queries, user discord.User, observedAtText string) error {
	if err := s.upsertMessageAuthorTx(ctx, queries, user, observedAtText); err != nil {
		return err
	}

	if err := queries.UpsertArchiveMeta(ctx, db.UpsertArchiveMetaParams{
		Key:       "self_user_id",
		Value:     user.ID,
		UpdatedAt: observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert self user meta: %w", err)
	}

	return nil
}

func (s *Service) upsertMessageRecordTx(ctx context.Context, queries *db.Queries, message discord.Message, createdAt time.Time, observedAtText string, rawJSON string) error {
	if err := queries.UpsertMessage(ctx, db.UpsertMessageParams{
		ID:          message.ID,
		ChannelID:   message.ChannelID,
		GuildID:     nullString(message.GuildID),
		AuthorID:    nullString(message.Author.ID),
		CreatedAt:   archive.FormatTimestamp(createdAt),
		FirstSeenAt: observedAtText,
		LastSeenAt:  observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert message: %w", err)
	}
	return insertVersionIfChanged(ctx, queries, message, observedAtText, rawJSON)
}

func (s *Service) replaceMessageAttachmentsTx(ctx context.Context, queries *db.Queries, message discord.Message, observedAtText string) error {
	seenAttachmentIDs := make([]string, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		if attachment.ID == "" || attachment.URL == "" {
			continue
		}
		seenAttachmentIDs = append(seenAttachmentIDs, attachment.ID)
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
			LastSeenAt:   nullString(observedAtText),
		}); err != nil {
			return fmt.Errorf("insert attachment: %w", err)
		}
	}
	if len(seenAttachmentIDs) == 0 {
		if err := queries.DeleteAttachmentsForMessage(ctx, message.ID); err != nil {
			return fmt.Errorf("delete attachments: %w", err)
		}
		return nil
	}
	if err := queries.DeleteOtherAttachmentsForMessage(ctx, db.DeleteOtherAttachmentsForMessageParams{
		MessageID:     message.ID,
		AttachmentIds: seenAttachmentIDs,
	}); err != nil {
		return fmt.Errorf("delete stale attachments: %w", err)
	}
	return nil
}

func (s *Service) upsertGuild(ctx context.Context, guild discord.Guild, observedAt time.Time) error {
	return s.upsertGuildTx(ctx, s.archive.Queries, guild, archive.FormatTimestamp(observedAt))
}

func (s *Service) upsertGuildTx(ctx context.Context, queries *db.Queries, guild discord.Guild, observedAtText string) error {
	if guild.ID == "" {
		return nil
	}
	guildID := guild.EffectiveID()
	iconURL := guild.IconURL()
	if err := queries.UpsertGuild(ctx, db.UpsertGuildParams{
		ID:        guildID,
		Name:      nullString(guild.EffectiveName()),
		IconUrl:   nullString(iconURL),
		UpdatedAt: observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert guild: %w", err)
	}
	if iconURL != "" {
		if err := queries.UpsertGuildIcon(ctx, db.UpsertGuildIconParams{
			GuildID:    guildID,
			IconUrl:    iconURL,
			LastSeenAt: nullString(observedAtText),
		}); err != nil {
			return fmt.Errorf("upsert guild icon: %w", err)
		}
	}
	return nil
}

func (s *Service) upsertChannel(ctx context.Context, channel discord.Channel, observedAt time.Time) error {
	return s.upsertChannelTx(ctx, s.archive.Queries, channel, archive.FormatTimestamp(observedAt))
}

func (s *Service) upsertChannelTx(ctx context.Context, queries *db.Queries, channel discord.Channel, observedAtText string) error {
	if channel.GuildID != "" {
		if err := s.upsertGuildTx(ctx, queries, discord.Guild{ID: channel.GuildID}, observedAtText); err != nil {
			return err
		}
	}
	if err := queries.UpsertChannel(ctx, db.UpsertChannelParams{
		ID:        channel.ID,
		GuildID:   nullString(channel.GuildID),
		Name:      nullString(channel.Name),
		Type:      sql.NullInt64{Int64: channel.Type, Valid: true},
		Topic:     nullString(channel.Topic),
		UpdatedAt: observedAtText,
	}); err != nil {
		return fmt.Errorf("upsert channel: %w", err)
	}
	if err := s.replaceChannelRecipientsTx(ctx, queries, channel, observedAtText); err != nil {
		return err
	}
	return nil
}

func (s *Service) replaceChannelRecipientsTx(ctx context.Context, queries *db.Queries, channel discord.Channel, observedAtText string) error {
	if len(channel.Recipients) == 0 {
		if err := queries.DeleteChannelRecipients(ctx, channel.ID); err != nil {
			return fmt.Errorf("delete channel recipients: %w", err)
		}
		return nil
	}

	userIDs := make([]string, 0, len(channel.Recipients))
	seen := make(map[string]struct{}, len(channel.Recipients))
	for _, recipient := range channel.Recipients {
		if recipient.ID == "" {
			continue
		}
		if _, ok := seen[recipient.ID]; ok {
			continue
		}
		seen[recipient.ID] = struct{}{}
		userIDs = append(userIDs, recipient.ID)

		if err := s.upsertMessageAuthorTx(ctx, queries, recipient, observedAtText); err != nil {
			return err
		}
		if err := queries.UpsertChannelRecipient(ctx, db.UpsertChannelRecipientParams{
			ChannelID:  channel.ID,
			UserID:     recipient.ID,
			LastSeenAt: nullString(observedAtText),
		}); err != nil {
			return fmt.Errorf("upsert channel recipient: %w", err)
		}
	}

	if len(userIDs) == 0 {
		if err := queries.DeleteChannelRecipients(ctx, channel.ID); err != nil {
			return fmt.Errorf("delete channel recipients: %w", err)
		}
		return nil
	}

	if err := queries.DeleteOtherChannelRecipients(ctx, db.DeleteOtherChannelRecipientsParams{
		ChannelID: channel.ID,
		UserIds:   userIDs,
	}); err != nil {
		return fmt.Errorf("delete stale channel recipients: %w", err)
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
	return parseDiscordPathParam(requestURL, channelMessagesPath)
}

func parseGuildChannelsURL(requestURL string) (string, bool) {
	return parseDiscordPathParam(requestURL, guildChannelsPath)
}

func parseGuildURL(requestURL string) (string, bool) {
	return parseDiscordPathParam(requestURL, guildPath)
}

func parseGuildProfileURL(requestURL string) (string, bool) {
	return parseDiscordPathParam(requestURL, guildProfilePath)
}

func parseChannelURL(requestURL string) (string, bool) {
	return parseDiscordPathParam(requestURL, channelPath)
}

func parseUserGuildsURL(requestURL string) bool {
	parsed, ok := parseDiscordURL(requestURL)
	if !ok {
		return false
	}
	return userGuildsPath.MatchString(parsed.Path)
}

func parseUserMeURL(requestURL string) bool {
	parsed, ok := parseDiscordURL(requestURL)
	if !ok {
		return false
	}
	return userMePath.MatchString(parsed.Path)
}

func parseDiscordPathParam(requestURL string, pattern *regexp.Regexp) (string, bool) {
	parsed, ok := parseDiscordURL(requestURL)
	if !ok {
		return "", false
	}
	match := pattern.FindStringSubmatch(parsed.Path)
	if len(match) != 2 {
		return "", false
	}
	return match[1], true
}

func parseDiscordURL(requestURL string) (*url.URL, bool) {
	parsed, err := url.Parse(requestURL)
	if err != nil {
		return nil, false
	}

	if !strings.EqualFold(parsed.Scheme, "https") {
		return nil, false
	}

	if !discord.IsKnownHost(parsed.Hostname()) {
		return nil, false
	}
	return parsed, true
}

func nonNullJSONBody(body []byte) (string, bool) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" || trimmed == "null" {
		return "", false
	}
	return trimmed, true
}

func decodeNonNullJSON(body []byte, target any, opName string) (bool, error) {
	if _, ok := nonNullJSONBody(body); !ok {
		return false, nil
	}
	if err := json.Unmarshal(body, target); err != nil {
		return false, fmt.Errorf("%s: %w", opName, err)
	}
	return true, nil
}

func (s *Service) withArchiveTx(ctx context.Context, observedAt time.Time, opName string, run func(queries *db.Queries, observedAtText string) error) error {
	tx, err := s.archive.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin %s: %w", opName, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := run(s.archive.Queries.WithTx(tx), archive.FormatTimestamp(observedAt)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit %s: %w", opName, err)
	}
	return nil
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

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
