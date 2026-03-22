package archive

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/dontWatchMeCode/discord-archiver/internal/db"
)

//go:embed schema.sql
var schemaFS embed.FS

type Archive struct {
	DB      *sql.DB
	Queries *db.Queries
}

func Open(ctx context.Context, path string) (*Archive, error) {
	if err := ensureParentDir(path); err != nil {
		return nil, err
	}

	database, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	database.SetMaxOpenConns(1)
	database.SetMaxIdleConns(1)

	steps := []func() error{
		func() error { return execPragma(ctx, database, "foreign_keys = ON", "enable foreign keys") },
		func() error { return execPragma(ctx, database, "journal_mode = WAL", "enable wal mode") },
		func() error { return applySchema(ctx, database) },
		func() error { return migrateAttachmentsCanonicalURL(ctx, database) },
		func() error { return migrateAttachmentsMedia(ctx, database) },
		func() error { return migrateIconsAvatars(ctx, database) },
		func() error { return migrateDMMetadata(ctx, database) },
		func() error { return migrateLinkPreviews(ctx, database) },
		func() error { return migrateSortableTimestamps(ctx, database) },
	}
	for _, step := range steps {
		if err := runOpenStep(database, step); err != nil {
			return nil, err
		}
	}

	return &Archive{
		DB:      database,
		Queries: db.New(database),
	}, nil
}

func execPragma(ctx context.Context, database *sql.DB, statement string, opName string) error {
	if _, err := database.ExecContext(ctx, "PRAGMA "+statement+";"); err != nil {
		return fmt.Errorf("%s: %w", opName, err)
	}
	return nil
}

func runOpenStep(database *sql.DB, step func() error) error {
	if err := step(); err != nil {
		database.Close()
		return err
	}
	return nil
}

func (a *Archive) Close() error {
	if a == nil || a.DB == nil {
		return nil
	}
	return a.DB.Close()
}

func applySchema(ctx context.Context, database *sql.DB) error {
	content, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return fmt.Errorf("read embedded schema: %w", err)
	}

	if _, err := database.ExecContext(ctx, string(content)); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

func migrateAttachmentsCanonicalURL(ctx context.Context, database *sql.DB) error {
	if err := ensureColumn(ctx, database, "attachments", "canonical_url", "TEXT"); err != nil {
		return fmt.Errorf("ensure attachments.canonical_url column: %w", err)
	}

	if _, err := database.ExecContext(ctx, `
		UPDATE attachments
		SET canonical_url = CASE
			WHEN instr(url, '?') > 0 THEN substr(url, 1, instr(url, '?') - 1)
			ELSE url
		END
		WHERE canonical_url IS NULL OR canonical_url = ''
	`); err != nil {
		return fmt.Errorf("backfill attachments.canonical_url: %w", err)
	}

	return nil
}

func migrateAttachmentsMedia(ctx context.Context, database *sql.DB) error {
	for _, columnName := range []string{"downloaded_at", "sha256", "last_seen_at", "download_attempted_at"} {
		if err := ensureColumn(ctx, database, "attachments", columnName, "TEXT"); err != nil {
			return fmt.Errorf("ensure attachments.%s column: %w", columnName, err)
		}
	}

	return nil
}

func migrateIconsAvatars(ctx context.Context, database *sql.DB) error {
	return execSchemaStatements(ctx, database, []schemaStatement{
		{
			name: "create guild_icons table",
			sql: `
				CREATE TABLE IF NOT EXISTS guild_icons (
					guild_id TEXT PRIMARY KEY REFERENCES guilds(id) ON DELETE CASCADE,
					icon_url TEXT NOT NULL,
					downloaded_at TEXT,
					sha256 TEXT,
					last_seen_at TEXT,
					download_attempted_at TEXT
				)
			`,
		},
		{
			name: "create guild_icons index",
			sql:  `CREATE INDEX IF NOT EXISTS idx_guild_icons_guild ON guild_icons(guild_id)`,
		},
		{
			name: "create user_avatars table",
			sql: `
				CREATE TABLE IF NOT EXISTS user_avatars (
					user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
					avatar_url TEXT NOT NULL,
					downloaded_at TEXT,
					sha256 TEXT,
					last_seen_at TEXT,
					download_attempted_at TEXT
				)
			`,
		},
		{
			name: "create user_avatars index",
			sql:  `CREATE INDEX IF NOT EXISTS idx_user_avatars_user ON user_avatars(user_id)`,
		},
	})
}

func migrateDMMetadata(ctx context.Context, database *sql.DB) error {
	return execSchemaStatements(ctx, database, []schemaStatement{
		{
			name: "create channel_recipients table",
			sql: `
				CREATE TABLE IF NOT EXISTS channel_recipients (
					channel_id TEXT NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
					user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
					last_seen_at TEXT,
					PRIMARY KEY (channel_id, user_id)
				)
			`,
		},
		{
			name: "create channel_recipients index",
			sql:  `CREATE INDEX IF NOT EXISTS idx_channel_recipients_channel ON channel_recipients(channel_id)`,
		},
		{
			name: "create archive_meta table",
			sql: `
				CREATE TABLE IF NOT EXISTS archive_meta (
					key TEXT PRIMARY KEY,
					value TEXT NOT NULL,
					updated_at TEXT NOT NULL
				)
			`,
		},
	})
}

func migrateLinkPreviews(ctx context.Context, database *sql.DB) error {
	if err := execSchemaStatements(ctx, database, []schemaStatement{
		{
			name: "create link_previews table",
			sql: `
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
				)
			`,
		},
		{
			name: "create link_previews index",
			sql:  `CREATE INDEX IF NOT EXISTS idx_link_previews_fetched_at ON link_previews(fetched_at)`,
		},
	}); err != nil {
		return err
	}

	for _, columnName := range []string{"image_sha256", "image_downloaded_at", "image_download_attempted_at"} {
		if err := ensureColumn(ctx, database, "link_previews", columnName, "TEXT"); err != nil {
			return fmt.Errorf("ensure link_previews.%s column: %w", columnName, err)
		}
	}

	return nil
}

type timestampColumn struct {
	table  string
	column string
}

func migrateSortableTimestamps(ctx context.Context, database *sql.DB) error {
	columns := []timestampColumn{
		{table: "guilds", column: "updated_at"},
		{table: "channels", column: "updated_at"},
		{table: "users", column: "updated_at"},
		{table: "messages", column: "created_at"},
		{table: "messages", column: "first_seen_at"},
		{table: "messages", column: "last_seen_at"},
		{table: "messages", column: "deleted_at"},
		{table: "message_versions", column: "observed_at"},
		{table: "message_versions", column: "edited_timestamp"},
		{table: "attachments", column: "downloaded_at"},
		{table: "attachments", column: "last_seen_at"},
		{table: "attachments", column: "download_attempted_at"},
		{table: "guild_icons", column: "downloaded_at"},
		{table: "guild_icons", column: "last_seen_at"},
		{table: "guild_icons", column: "download_attempted_at"},
		{table: "user_avatars", column: "downloaded_at"},
		{table: "user_avatars", column: "last_seen_at"},
		{table: "user_avatars", column: "download_attempted_at"},
		{table: "channel_recipients", column: "last_seen_at"},
		{table: "archive_meta", column: "updated_at"},
		{table: "link_previews", column: "image_downloaded_at"},
		{table: "link_previews", column: "image_download_attempted_at"},
		{table: "link_previews", column: "fetched_at"},
	}

	for _, item := range columns {
		if err := normalizeTimestampColumn(ctx, database, item.table, item.column); err != nil {
			return fmt.Errorf("normalize %s.%s timestamps: %w", item.table, item.column, err)
		}
	}

	return nil
}

func normalizeTimestampColumn(ctx context.Context, database *sql.DB, tableName string, columnName string) error {
	rows, err := database.QueryContext(ctx, fmt.Sprintf("SELECT rowid, %s FROM %s WHERE %s IS NOT NULL AND %s != ''", columnName, tableName, columnName, columnName))
	if err != nil {
		return err
	}
	defer rows.Close()

	type rowUpdate struct {
		rowID int64
		value string
	}

	updates := make([]rowUpdate, 0)
	for rows.Next() {
		var (
			rowID int64
			value string
		)
		if err := rows.Scan(&rowID, &value); err != nil {
			return err
		}

		normalized, err := NormalizeTimestamp(value)
		if err != nil {
			return fmt.Errorf("parse %q: %w", value, err)
		}
		if normalized != value {
			updates = append(updates, rowUpdate{rowID: rowID, value: normalized})
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, update := range updates {
		if _, err := database.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s = ? WHERE rowid = ?", tableName, columnName), update.value, update.rowID); err != nil {
			return err
		}
	}

	return nil
}

type schemaStatement struct {
	name string
	sql  string
}

func execSchemaStatements(ctx context.Context, database *sql.DB, statements []schemaStatement) error {
	for _, statement := range statements {
		if _, err := database.ExecContext(ctx, statement.sql); err != nil {
			return fmt.Errorf("%s: %w", statement.name, err)
		}
	}
	return nil
}

func tableHasColumn(ctx context.Context, database *sql.DB, tableName string, columnName string) (bool, error) {
	rows, err := database.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", tableName))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			columnType string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultVal, &pk); err != nil {
			return false, err
		}
		if name == columnName {
			return true, nil
		}
	}

	if err := rows.Err(); err != nil {
		return false, err
	}

	return false, nil
}

func ensureColumn(ctx context.Context, database *sql.DB, tableName string, columnName string, columnType string) error {
	hasColumn, err := tableHasColumn(ctx, database, tableName, columnName)
	if err != nil {
		return err
	}
	if hasColumn {
		return nil
	}
	_, err = database.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", tableName, columnName, columnType))
	return err
}

func ensureParentDir(path string) error {
	parent := filepath.Dir(path)
	if err := osMkdirAll(parent); err != nil {
		return fmt.Errorf("create database directory: %w", err)
	}
	return nil
}

var osMkdirAll = func(path string) error {
	return os.MkdirAll(path, 0o755)
}
