package media

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Roachbones/discordless/discordless-go/internal/db"
)

type Fetcher struct {
	logger    *slog.Logger
	queries   *db.Queries
	db        *sql.DB
	mediaDir  string
	client    *http.Client
	delay     time.Duration
	retries   int
	userAgent string
}

func NewFetcher(logger *slog.Logger, database *sql.DB, mediaDir string, delayMs int, retries int, userAgent string) *Fetcher {
	delay := time.Duration(delayMs) * time.Millisecond
	if delayMs < 0 {
		delay = 0
	}
	if retries < 0 {
		retries = 0
	}
	return &Fetcher{
		logger:    logger,
		queries:   db.New(database),
		db:        database,
		mediaDir:  mediaDir,
		delay:     delay,
		retries:   retries,
		userAgent: userAgent,
		client: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

type FetchStats struct {
	Total      int
	Downloaded int
	Skipped    int
	Failed     int
}

func (f *Fetcher) FetchPending(ctx context.Context) (FetchStats, error) {
	attachments, err := f.queries.ListPendingAttachments(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending attachments: %w", err)
	}

	stats := FetchStats{Total: len(attachments)}
	for _, att := range attachments {
		if f.delay > 0 {
			time.Sleep(f.delay)
		}
		if err := f.downloadAttachment(ctx, att); err != nil {
			f.logger.Warn("download failed", "id", att.ID, "error", err)
			stats.Failed++
			continue
		}
		stats.Downloaded++
	}

	return stats, nil
}

func (f *Fetcher) Recheck(ctx context.Context, forceRedownload bool) (FetchStats, error) {
	var attachments []db.Attachment
	var err error

	if forceRedownload {
		attachments, err = f.queries.ListAllAttachments(ctx)
	} else {
		attachments, err = f.queries.ListDownloadedAttachments(ctx)
	}
	if err != nil {
		return FetchStats{}, fmt.Errorf("list attachments: %w", err)
	}

	stats := FetchStats{Total: len(attachments)}
	for _, att := range attachments {
		if !att.Sha256.Valid || att.Sha256.String == "" {
			stats.Skipped++
			continue
		}

		expectedHash := att.Sha256.String
		blobPath := f.blobPath(expectedHash)

		_, err = os.Stat(blobPath)
		if os.IsNotExist(err) {
			f.logger.Warn("missing blob", "id", att.ID, "sha256", expectedHash)
			if err := f.markMissing(ctx, att.ID); err != nil {
				f.logger.Warn("mark missing", "id", att.ID, "error", err)
			}
			stats.Failed++
			continue
		}
		if err != nil {
			f.logger.Warn("stat blob", "id", att.ID, "error", err)
			stats.Failed++
			continue
		}

		file, err := os.Open(blobPath)
		if err != nil {
			f.logger.Warn("open blob", "id", att.ID, "error", err)
			stats.Failed++
			continue
		}

		hash := sha256.New()
		_, err = io.Copy(hash, file)
		file.Close()
		if err != nil {
			f.logger.Warn("hash blob", "id", att.ID, "error", err)
			stats.Failed++
			continue
		}

		actualHash := hex.EncodeToString(hash.Sum(nil))
		if actualHash != expectedHash {
			f.logger.Warn("hash mismatch", "id", att.ID, "expected", expectedHash, "actual", actualHash)
			if err := f.markMissing(ctx, att.ID); err != nil {
				f.logger.Warn("mark mismatch", "id", att.ID, "error", err)
			}
			stats.Failed++
			continue
		}

		stats.Downloaded++
	}

	return stats, nil
}

func (f *Fetcher) downloadAttachment(ctx context.Context, att db.Attachment) error {
	if att.CanonicalUrl == "" {
		return fmt.Errorf("empty canonical_url")
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := f.queries.MarkDownloadAttempted(ctx, db.MarkDownloadAttemptedParams{
		ID:                  att.ID,
		DownloadAttemptedAt: sql.NullString{String: now, Valid: true},
	}); err != nil {
		f.logger.Warn("mark download attempted", "id", att.ID, "error", err)
	}

	var lastErr error
	for attempt := 0; attempt <= f.retries; attempt++ {
		if attempt > 0 {
			f.logger.Debug("retrying download", "id", att.ID, "attempt", attempt)
			time.Sleep(500 * time.Millisecond)
		}

		lastErr = f.doDownload(ctx, att)
		if lastErr == nil {
			return nil
		}
	}
	return lastErr
}

func (f *Fetcher) doDownload(ctx context.Context, att db.Attachment) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, att.Url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	ua := f.userAgent
	if ua == "" {
		ua = randomUserAgent()
	}
	req.Header.Set("User-Agent", ua)

	resp, err := f.client.Do(req)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http status %d", resp.StatusCode)
	}

	if err := os.MkdirAll(f.mediaDir, 0o755); err != nil {
		return fmt.Errorf("create media dir: %w", err)
	}

	tempFile, err := os.CreateTemp(f.mediaDir, "download-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tempPath := tempFile.Name()

	hash := sha256.New()
	writer := io.MultiWriter(tempFile, hash)

	_, err = io.Copy(writer, resp.Body)
	if err != nil {
		tempFile.Close()
		os.Remove(tempPath)
		return fmt.Errorf("write body: %w", err)
	}
	tempFile.Close()

	sha256Hash := hex.EncodeToString(hash.Sum(nil))
	blobPath := f.blobPath(sha256Hash)

	if err := os.MkdirAll(filepath.Dir(blobPath), 0o755); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("create blob dir: %w", err)
	}

	if err := os.Rename(tempPath, blobPath); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("rename to blob: %w", err)
	}

	contentType := resp.Header.Get("Content-Type")

	if err := f.markDownloaded(ctx, att.ID, sha256Hash, contentType); err != nil {
		return fmt.Errorf("mark downloaded: %w", err)
	}

	f.logger.Info("downloaded attachment", "id", att.ID, "sha256", sha256Hash)
	return nil
}

func (f *Fetcher) blobPath(sha256Hash string) string {
	return filepath.Join(f.mediaDir, "sha256", sha256Hash[:2], sha256Hash)
}

func (f *Fetcher) markDownloaded(ctx context.Context, id string, sha256Hash string, contentType string) error {
	_, err := f.db.ExecContext(ctx,
		"UPDATE attachments SET downloaded_at = ?, sha256 = ?, content_type = COALESCE(?, content_type) WHERE id = ?",
		time.Now().UTC().Format(time.RFC3339Nano),
		sha256Hash,
		nullString(contentType),
		id,
	)
	return err
}

func (f *Fetcher) markMissing(ctx context.Context, id string) error {
	_, err := f.db.ExecContext(ctx,
		"UPDATE attachments SET downloaded_at = NULL, sha256 = NULL WHERE id = ?",
		id,
	)
	return err
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
