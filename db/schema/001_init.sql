CREATE TABLE IF NOT EXISTS guilds (
    id TEXT PRIMARY KEY,
    name TEXT,
    icon_url TEXT,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS channels (
    id TEXT PRIMARY KEY,
    guild_id TEXT REFERENCES guilds(id),
    name TEXT,
    type INTEGER,
    topic TEXT,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    username TEXT,
    global_name TEXT,
    avatar_url TEXT,
    is_bot INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS messages (
    id TEXT PRIMARY KEY,
    channel_id TEXT NOT NULL REFERENCES channels(id),
    guild_id TEXT REFERENCES guilds(id),
    author_id TEXT REFERENCES users(id),
    created_at TEXT NOT NULL,
    first_seen_at TEXT NOT NULL,
    last_seen_at TEXT NOT NULL,
    deleted_at TEXT
);

CREATE TABLE IF NOT EXISTS message_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    observed_at TEXT NOT NULL,
    edited_timestamp TEXT,
    content TEXT NOT NULL,
    raw_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS attachments (
    id TEXT PRIMARY KEY,
    message_id TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    canonical_url TEXT NOT NULL,
    proxy_url TEXT,
    filename TEXT,
    content_type TEXT,
    downloaded_at TEXT,
    sha256 TEXT,
    last_seen_at TEXT,
    download_attempted_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_messages_channel_created
ON messages(channel_id, created_at);

CREATE INDEX IF NOT EXISTS idx_message_versions_message_observed
ON message_versions(message_id, observed_at DESC);

CREATE INDEX IF NOT EXISTS idx_attachments_message
ON attachments(message_id);

CREATE INDEX IF NOT EXISTS idx_attachments_canonical_url
ON attachments(canonical_url);

CREATE TABLE IF NOT EXISTS guild_icons (
    guild_id TEXT PRIMARY KEY REFERENCES guilds(id) ON DELETE CASCADE,
    icon_url TEXT NOT NULL,
    downloaded_at TEXT,
    sha256 TEXT,
    last_seen_at TEXT,
    download_attempted_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_guild_icons_guild
ON guild_icons(guild_id);

CREATE TABLE IF NOT EXISTS user_avatars (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    avatar_url TEXT NOT NULL,
    downloaded_at TEXT,
    sha256 TEXT,
    last_seen_at TEXT,
    download_attempted_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_user_avatars_user
ON user_avatars(user_id);

CREATE TABLE IF NOT EXISTS channel_recipients (
    channel_id TEXT NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    last_seen_at TEXT,
    PRIMARY KEY (channel_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_channel_recipients_channel
ON channel_recipients(channel_id);

CREATE TABLE IF NOT EXISTS archive_meta (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS link_previews (
    url TEXT PRIMARY KEY,
    canonical_url TEXT,
    site_name TEXT,
    title TEXT,
    description TEXT,
    image_url TEXT,
    image_sha256 TEXT,
    image_downloaded_at TEXT,
    image_download_attempted_at TEXT,
    fetched_at TEXT NOT NULL,
    last_error TEXT
);

CREATE INDEX IF NOT EXISTS idx_link_previews_fetched_at
ON link_previews(fetched_at);
