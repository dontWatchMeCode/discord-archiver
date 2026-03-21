-- name: UpsertGuild :exec
INSERT INTO guilds (id, name, icon_url, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    name = COALESCE(excluded.name, guilds.name),
    icon_url = COALESCE(excluded.icon_url, guilds.icon_url),
    updated_at = excluded.updated_at;

-- name: UpsertChannel :exec
INSERT INTO channels (id, guild_id, name, type, topic, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    guild_id = COALESCE(excluded.guild_id, channels.guild_id),
    name = COALESCE(excluded.name, channels.name),
    type = COALESCE(excluded.type, channels.type),
    topic = COALESCE(excluded.topic, channels.topic),
    updated_at = excluded.updated_at;

-- name: UpsertUser :exec
INSERT INTO users (id, username, global_name, avatar_url, is_bot, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    username = COALESCE(excluded.username, users.username),
    global_name = COALESCE(excluded.global_name, users.global_name),
    avatar_url = COALESCE(excluded.avatar_url, users.avatar_url),
    is_bot = excluded.is_bot,
    updated_at = excluded.updated_at;

-- name: UpsertMessage :exec
INSERT INTO messages (
    id,
    channel_id,
    guild_id,
    author_id,
    created_at,
    first_seen_at,
    last_seen_at,
    deleted_at
) VALUES (?, ?, ?, ?, ?, ?, ?, NULL)
ON CONFLICT(id) DO UPDATE SET
    channel_id = excluded.channel_id,
    guild_id = excluded.guild_id,
    author_id = excluded.author_id,
    last_seen_at = excluded.last_seen_at;

-- name: GetLatestMessageVersion :one
SELECT id, message_id, observed_at, edited_timestamp, content, raw_json
FROM message_versions
WHERE message_id = ?
ORDER BY observed_at DESC, id DESC
LIMIT 1;

-- name: InsertMessageVersion :exec
INSERT INTO message_versions (message_id, observed_at, edited_timestamp, content, raw_json)
VALUES (?, ?, ?, ?, ?);

-- name: DeleteAttachmentsForMessage :exec
DELETE FROM attachments
WHERE message_id = ?;

-- name: DeleteOtherAttachmentsForMessage :exec
DELETE FROM attachments
WHERE message_id = ?
  AND id NOT IN (sqlc.slice('attachment_ids'));

-- name: InsertAttachment :exec
INSERT INTO attachments (id, message_id, url, canonical_url, proxy_url, filename, content_type, last_seen_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    message_id = excluded.message_id,
    url = excluded.url,
    canonical_url = excluded.canonical_url,
    proxy_url = excluded.proxy_url,
    filename = excluded.filename,
    content_type = excluded.content_type,
    last_seen_at = excluded.last_seen_at;

-- name: MarkMessageDeleted :exec
UPDATE messages
SET deleted_at = ?, last_seen_at = ?
WHERE id = ?;

-- name: GetMessageCount :one
SELECT COUNT(*) AS count FROM messages;

-- name: GetLatestMessagesByChannel :many
SELECT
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
FROM messages m
JOIN message_versions mv ON mv.id = (
    SELECT id
    FROM message_versions
    WHERE message_id = m.id
    ORDER BY observed_at DESC, id DESC
    LIMIT 1
)
WHERE m.channel_id = ?
ORDER BY m.created_at DESC
LIMIT ?;

-- name: ListPendingAttachments :many
SELECT id, message_id, url, canonical_url, proxy_url, filename, content_type, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM attachments
WHERE downloaded_at IS NULL
  AND (download_attempted_at IS NULL OR download_attempted_at < last_seen_at)
ORDER BY id;

-- name: ListDownloadedAttachments :many
SELECT id, message_id, url, canonical_url, proxy_url, filename, content_type, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM attachments
WHERE sha256 IS NOT NULL
ORDER BY id;

-- name: ListAllAttachments :many
SELECT id, message_id, url, canonical_url, proxy_url, filename, content_type, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM attachments
ORDER BY id;

-- name: MarkDownloadAttempted :exec
UPDATE attachments
SET download_attempted_at = ?
WHERE id = ?;

-- name: UpsertGuildIcon :exec
INSERT INTO guild_icons (guild_id, icon_url, last_seen_at)
VALUES (?, ?, ?)
ON CONFLICT(guild_id) DO UPDATE SET
    icon_url = excluded.icon_url,
    downloaded_at = CASE
        WHEN guild_icons.icon_url != excluded.icon_url THEN NULL
        ELSE guild_icons.downloaded_at
    END,
    sha256 = CASE
        WHEN guild_icons.icon_url != excluded.icon_url THEN NULL
        ELSE guild_icons.sha256
    END,
    download_attempted_at = CASE
        WHEN guild_icons.icon_url != excluded.icon_url THEN NULL
        ELSE guild_icons.download_attempted_at
    END,
    last_seen_at = excluded.last_seen_at;

-- name: ListPendingGuildIcons :many
SELECT guild_id, icon_url, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM guild_icons
WHERE downloaded_at IS NULL
  AND (download_attempted_at IS NULL OR download_attempted_at < last_seen_at)
ORDER BY guild_id;

-- name: MarkGuildIconDownloaded :exec
UPDATE guild_icons
SET downloaded_at = ?, sha256 = ?
WHERE guild_id = ?;

-- name: UpsertChannelRecipient :exec
INSERT INTO channel_recipients (channel_id, user_id, last_seen_at)
VALUES (?, ?, ?)
ON CONFLICT(channel_id, user_id) DO UPDATE SET
    last_seen_at = excluded.last_seen_at;

-- name: DeleteOtherChannelRecipients :exec
DELETE FROM channel_recipients
WHERE channel_id = ?
  AND user_id NOT IN (sqlc.slice('user_ids'));

-- name: DeleteChannelRecipients :exec
DELETE FROM channel_recipients
WHERE channel_id = ?;

-- name: GetChannelRecipientsByChannelIDs :many
SELECT channel_id, user_id, last_seen_at
FROM channel_recipients
WHERE channel_id IN (sqlc.slice('channel_ids'));

-- name: UpsertArchiveMeta :exec
INSERT INTO archive_meta (key, value, updated_at)
VALUES (?, ?, ?)
ON CONFLICT(key) DO UPDATE SET
    value = excluded.value,
    updated_at = excluded.updated_at;

-- name: GetArchiveMeta :one
SELECT key, value, updated_at
FROM archive_meta
WHERE key = ?;

-- name: UpsertUserAvatar :exec
INSERT INTO user_avatars (user_id, avatar_url, last_seen_at)
VALUES (?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET
    avatar_url = excluded.avatar_url,
    downloaded_at = CASE
        WHEN user_avatars.avatar_url != excluded.avatar_url THEN NULL
        ELSE user_avatars.downloaded_at
    END,
    sha256 = CASE
        WHEN user_avatars.avatar_url != excluded.avatar_url THEN NULL
        ELSE user_avatars.sha256
    END,
    download_attempted_at = CASE
        WHEN user_avatars.avatar_url != excluded.avatar_url THEN NULL
        ELSE user_avatars.download_attempted_at
    END,
    last_seen_at = excluded.last_seen_at;

-- name: ListPendingUserAvatars :many
SELECT user_id, avatar_url, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM user_avatars
WHERE downloaded_at IS NULL
  AND (download_attempted_at IS NULL OR download_attempted_at < last_seen_at)
ORDER BY user_id;

-- name: MarkUserAvatarDownloaded :exec
UPDATE user_avatars
SET downloaded_at = ?, sha256 = ?
WHERE user_id = ?;

-- name: GetAllSha256 :many
SELECT sha256 FROM attachments WHERE sha256 IS NOT NULL AND sha256 != ''
UNION
SELECT sha256 FROM guild_icons WHERE sha256 IS NOT NULL AND sha256 != ''
UNION
SELECT sha256 FROM user_avatars WHERE sha256 IS NOT NULL AND sha256 != '';

-- name: ListGuilds :many
SELECT id, name, icon_url, updated_at
FROM guilds
WHERE EXISTS (
    SELECT 1
    FROM channels
    JOIN messages ON messages.channel_id = channels.id
    WHERE channels.guild_id = guilds.id
)
ORDER BY COALESCE(name, id), id;

-- name: ListChannels :many
SELECT id, guild_id, name, type, topic, updated_at
FROM channels
WHERE (sqlc.narg('guild_id') IS NULL OR guild_id = sqlc.narg('guild_id'))
  AND EXISTS (
    SELECT 1
    FROM messages
    WHERE messages.channel_id = channels.id
  )
ORDER BY COALESCE(name, id), id;

-- name: GetChannelByID :one
SELECT id, guild_id, name, type, topic, updated_at
FROM channels
WHERE id = ?;

-- name: GetGuildByID :one
SELECT id, name, icon_url, updated_at
FROM guilds
WHERE id = ?;

-- name: GetMessageByID :one
SELECT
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
FROM messages m
JOIN message_versions mv ON mv.id = (
    SELECT id
    FROM message_versions
    WHERE message_id = m.id
    ORDER BY observed_at DESC, id DESC
    LIMIT 1
)
WHERE m.id = ?;

-- name: ListMessagesByChannelPaginated :many
SELECT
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
FROM messages m
JOIN message_versions mv ON mv.id = (
    SELECT id
    FROM message_versions
    WHERE message_id = m.id
    ORDER BY observed_at DESC, id DESC
    LIMIT 1
)
WHERE m.channel_id = sqlc.arg('channel_id')
  AND (
    sqlc.narg('cursor_created_at') IS NULL
    OR m.created_at < sqlc.narg('cursor_created_at')
    OR (m.created_at = sqlc.narg('cursor_created_at') AND m.id < sqlc.narg('cursor_id'))
  )
ORDER BY m.created_at DESC, m.id DESC
LIMIT sqlc.arg('limit');

-- name: SearchMessages :many
SELECT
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
FROM messages m
JOIN message_versions mv ON mv.id = (
    SELECT id
    FROM message_versions
    WHERE message_id = m.id
    ORDER BY observed_at DESC, id DESC
    LIMIT 1
)
WHERE mv.content LIKE '%' || sqlc.arg('query') || '%'
  AND (sqlc.narg('guild_id') IS NULL OR m.guild_id = sqlc.narg('guild_id'))
  AND (sqlc.narg('channel_id') IS NULL OR m.channel_id = sqlc.narg('channel_id'))
  AND (sqlc.narg('created_after') IS NULL OR m.created_at >= sqlc.narg('created_after'))
  AND (sqlc.narg('created_before') IS NULL OR m.created_at <= sqlc.narg('created_before'))
  AND (
    sqlc.narg('cursor_created_at') IS NULL
    OR m.created_at < sqlc.narg('cursor_created_at')
    OR (m.created_at = sqlc.narg('cursor_created_at') AND m.id < sqlc.narg('cursor_id'))
  )
ORDER BY m.created_at DESC, m.id DESC
LIMIT sqlc.arg('limit');

-- name: GetChannelsByIDs :many
SELECT id, guild_id, name, type, topic, updated_at
FROM channels
WHERE id IN (sqlc.slice('ids'));

-- name: GetGuildsByIDs :many
SELECT id, name, icon_url, updated_at
FROM guilds
WHERE id IN (sqlc.slice('ids'));

-- name: GetUsersByIDs :many
SELECT id, username, global_name, avatar_url, is_bot, updated_at
FROM users
WHERE id IN (sqlc.slice('ids'));

-- name: GetUserAvatarsByUserIDs :many
SELECT user_id, avatar_url, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM user_avatars
WHERE user_id IN (sqlc.slice('user_ids'));

-- name: GetGuildIconsByGuildIDs :many
SELECT guild_id, icon_url, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM guild_icons
WHERE guild_id IN (sqlc.slice('guild_ids'));

-- name: GetAttachmentsByMessageIDs :many
SELECT id, message_id, url, canonical_url, proxy_url, filename, content_type, downloaded_at, sha256, last_seen_at, download_attempted_at
FROM attachments
WHERE message_id IN (sqlc.slice('message_ids'));
