package archive

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/Roachbones/discordless/discordless-go/internal/db"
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

	if _, err := database.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		database.Close()
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}

	if _, err := database.ExecContext(ctx, "PRAGMA journal_mode = WAL;"); err != nil {
		database.Close()
		return nil, fmt.Errorf("enable wal mode: %w", err)
	}

	if err := applySchema(ctx, database); err != nil {
		database.Close()
		return nil, err
	}

	if err := migrateAttachmentsCanonicalURL(ctx, database); err != nil {
		database.Close()
		return nil, err
	}

	if err := migrateAttachmentsMedia(ctx, database); err != nil {
		database.Close()
		return nil, err
	}

	if err := migrateIconsAvatars(ctx, database); err != nil {
		database.Close()
		return nil, err
	}

	return &Archive{
		DB:      database,
		Queries: db.New(database),
	}, nil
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
	hasColumn, err := tableHasColumn(ctx, database, "attachments", "canonical_url")
	if err != nil {
		return fmt.Errorf("inspect attachments schema: %w", err)
	}

	if !hasColumn {
		if _, err := database.ExecContext(ctx, "ALTER TABLE attachments ADD COLUMN canonical_url TEXT"); err != nil {
			return fmt.Errorf("add attachments.canonical_url column: %w", err)
		}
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
	hasDownloadedAt, err := tableHasColumn(ctx, database, "attachments", "downloaded_at")
	if err != nil {
		return fmt.Errorf("inspect attachments.downloaded_at: %w", err)
	}
	if !hasDownloadedAt {
		if _, err := database.ExecContext(ctx, "ALTER TABLE attachments ADD COLUMN downloaded_at TEXT"); err != nil {
			return fmt.Errorf("add attachments.downloaded_at: %w", err)
		}
	}

	hasSha256, err := tableHasColumn(ctx, database, "attachments", "sha256")
	if err != nil {
		return fmt.Errorf("inspect attachments.sha256: %w", err)
	}
	if !hasSha256 {
		if _, err := database.ExecContext(ctx, "ALTER TABLE attachments ADD COLUMN sha256 TEXT"); err != nil {
			return fmt.Errorf("add attachments.sha256: %w", err)
		}
	}

	hasLastSeenAt, err := tableHasColumn(ctx, database, "attachments", "last_seen_at")
	if err != nil {
		return fmt.Errorf("inspect attachments.last_seen_at: %w", err)
	}
	if !hasLastSeenAt {
		if _, err := database.ExecContext(ctx, "ALTER TABLE attachments ADD COLUMN last_seen_at TEXT"); err != nil {
			return fmt.Errorf("add attachments.last_seen_at: %w", err)
		}
	}

	hasDownloadAttemptedAt, err := tableHasColumn(ctx, database, "attachments", "download_attempted_at")
	if err != nil {
		return fmt.Errorf("inspect attachments.download_attempted_at: %w", err)
	}
	if !hasDownloadAttemptedAt {
		if _, err := database.ExecContext(ctx, "ALTER TABLE attachments ADD COLUMN download_attempted_at TEXT"); err != nil {
			return fmt.Errorf("add attachments.download_attempted_at: %w", err)
		}
	}

	return nil
}

func migrateIconsAvatars(ctx context.Context, database *sql.DB) error {
	if _, err := database.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS guild_icons (
			guild_id TEXT PRIMARY KEY REFERENCES guilds(id) ON DELETE CASCADE,
			icon_url TEXT NOT NULL,
			downloaded_at TEXT,
			sha256 TEXT,
			last_seen_at TEXT,
			download_attempted_at TEXT
		)
	`); err != nil {
		return fmt.Errorf("create guild_icons table: %w", err)
	}

	if _, err := database.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_guild_icons_guild ON guild_icons(guild_id)
	`); err != nil {
		return fmt.Errorf("create guild_icons index: %w", err)
	}

	if _, err := database.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS user_avatars (
			user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			avatar_url TEXT NOT NULL,
			downloaded_at TEXT,
			sha256 TEXT,
			last_seen_at TEXT,
			download_attempted_at TEXT
		)
	`); err != nil {
		return fmt.Errorf("create user_avatars table: %w", err)
	}

	if _, err := database.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_user_avatars_user ON user_avatars(user_id)
	`); err != nil {
		return fmt.Errorf("create user_avatars index: %w", err)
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
