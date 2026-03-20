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

	"github.com/dontWatchMeCode/discord-archiver/internal/db"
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

type downloadResult struct {
	sha256Hash  string
	contentType string
}

func (f *Fetcher) FetchPending(ctx context.Context) (FetchStats, error) {
	attachments, err := f.queries.ListPendingAttachments(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending attachments: %w", err)
	}
	return runPendingDownloads(ctx, attachments, f.delay, func(att db.Attachment) error {
		return f.downloadAttachment(ctx, att)
	}, func(att db.Attachment, err error) {
		f.logger.Warn("download failed", "id", att.ID, "error", err)
	})
}

func (f *Fetcher) Recheck(ctx context.Context, forceRedownload bool) (FetchStats, error) {
	attachments, err := f.loadAttachmentsForRecheck(ctx, forceRedownload)
	if err != nil {
		return FetchStats{}, err
	}

	stats := FetchStats{Total: len(attachments)}
	for _, att := range attachments {
		switch result := f.recheckAttachment(ctx, att); result {
		case recheckSkipped:
			stats.Skipped++
		case recheckPassed:
			stats.Downloaded++
		default:
			stats.Failed++
		}
	}

	return stats, nil
}

func (f *Fetcher) loadAttachmentsForRecheck(ctx context.Context, forceRedownload bool) ([]db.Attachment, error) {
	var (
		attachments []db.Attachment
		err         error
	)
	if forceRedownload {
		attachments, err = f.queries.ListAllAttachments(ctx)
	} else {
		attachments, err = f.queries.ListDownloadedAttachments(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	return attachments, nil
}

type recheckResult uint8

const (
	recheckPassed recheckResult = iota
	recheckSkipped
	recheckFailed
)

func (f *Fetcher) recheckAttachment(ctx context.Context, att db.Attachment) recheckResult {
	if !att.Sha256.Valid || att.Sha256.String == "" {
		return recheckSkipped
	}

	expectedHash := att.Sha256.String
	blobPath, ok := f.blobPathIfExists(att.ID, expectedHash)
	if !ok {
		f.clearMissingDownload(ctx, att.ID, expectedHash)
		return recheckFailed
	}

	actualHash, err := hashFile(blobPath)
	if err != nil {
		f.logger.Warn("hash blob", "id", att.ID, "error", err)
		return recheckFailed
	}
	if actualHash == expectedHash {
		return recheckPassed
	}

	f.logger.Warn("hash mismatch", "id", att.ID, "expected", expectedHash, "actual", actualHash)
	f.clearMissingDownload(ctx, att.ID, expectedHash)
	return recheckFailed
}

func (f *Fetcher) blobPathIfExists(attachmentID string, expectedHash string) (string, bool) {
	blobPath := f.blobPath(expectedHash)
	if _, err := os.Stat(blobPath); err != nil {
		if os.IsNotExist(err) {
			f.logger.Warn("missing blob", "id", attachmentID, "sha256", expectedHash)
		} else {
			f.logger.Warn("stat blob", "id", attachmentID, "error", err)
		}
		return "", false
	}
	return blobPath, true
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	return fileSHA256(file)
}

func (f *Fetcher) clearMissingDownload(ctx context.Context, attachmentID string, expectedHash string) {
	// Clearing the stored download markers makes the attachment show up in the
	// next pending-download pass after the file disappears or no longer matches.
	if err := f.markMissing(ctx, attachmentID); err != nil {
		f.logger.Warn("mark missing", "id", attachmentID, "sha256", expectedHash, "error", err)
	}
}

func fileSHA256(file *os.File) (string, error) {
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (f *Fetcher) downloadAttachment(ctx context.Context, att db.Attachment) error {
	if att.CanonicalUrl == "" {
		return fmt.Errorf("empty canonical_url")
	}
	return f.downloadAsset(
		ctx,
		att.Url,
		"retrying download",
		"id",
		att.ID,
		[]any{"id", att.ID},
		func() error {
			return f.queries.MarkDownloadAttempted(ctx, db.MarkDownloadAttemptedParams{
				ID:                  att.ID,
				DownloadAttemptedAt: nullString(time.Now().UTC().Format(time.RFC3339Nano)),
			})
		},
		func(result downloadResult) error {
			if err := f.markDownloaded(ctx, att.ID, result.sha256Hash, result.contentType); err != nil {
				return fmt.Errorf("mark downloaded: %w", err)
			}
			f.logger.Info("downloaded attachment", "id", att.ID, "sha256", result.sha256Hash)
			return nil
		},
	)
}

func (f *Fetcher) downloadBlob(ctx context.Context, url string) (downloadResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return downloadResult{}, fmt.Errorf("create request: %w", err)
	}

	ua := f.userAgent
	if ua == "" {
		ua = randomUserAgent()
	}
	req.Header.Set("User-Agent", ua)

	resp, err := f.client.Do(req)
	if err != nil {
		return downloadResult{}, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return downloadResult{}, fmt.Errorf("http status %d", resp.StatusCode)
	}

	if err := os.MkdirAll(f.mediaDir, 0o755); err != nil {
		return downloadResult{}, fmt.Errorf("create media dir: %w", err)
	}

	tempFile, err := os.CreateTemp(f.mediaDir, "download-*.tmp")
	if err != nil {
		return downloadResult{}, fmt.Errorf("create temp file: %w", err)
	}
	tempPath := tempFile.Name()

	hash := sha256.New()
	writer := io.MultiWriter(tempFile, hash)

	_, err = io.Copy(writer, resp.Body)
	if err != nil {
		tempFile.Close()
		os.Remove(tempPath)
		return downloadResult{}, fmt.Errorf("write body: %w", err)
	}
	tempFile.Close()

	sha256Hash := hex.EncodeToString(hash.Sum(nil))
	blobPath := f.blobPath(sha256Hash)

	if err := os.MkdirAll(filepath.Dir(blobPath), 0o755); err != nil {
		os.Remove(tempPath)
		return downloadResult{}, fmt.Errorf("create blob dir: %w", err)
	}

	if err := os.Rename(tempPath, blobPath); err != nil {
		os.Remove(tempPath)
		return downloadResult{}, fmt.Errorf("rename to blob: %w", err)
	}

	return downloadResult{
		sha256Hash:  sha256Hash,
		contentType: resp.Header.Get("Content-Type"),
	}, nil
}

func (f *Fetcher) blobPath(sha256Hash string) string {
	return filepath.Join(f.mediaDir, "sha256", sha256Hash[:2], sha256Hash)
}

func runPendingDownloads[T any](ctx context.Context, items []T, delay time.Duration, process func(T) error, logFailure func(T, error)) (FetchStats, error) {
	stats := FetchStats{Total: len(items)}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		if err := sleepContext(ctx, delay); err != nil {
			return stats, err
		}
		if err := process(item); err != nil {
			if logFailure != nil {
				logFailure(item, err)
			}
			stats.Failed++
			continue
		}
		stats.Downloaded++
	}
	return stats, nil
}

func (f *Fetcher) markAttempted(key string, value string, mark func() error) {
	if err := mark(); err != nil {
		f.logger.Warn("mark download attempted", key, value, "error", err)
	}
}

func (f *Fetcher) downloadAsset(ctx context.Context, url string, retryMessage string, attemptKey string, attemptValue string, attrs []any, markAttempted func() error, markDownloaded func(downloadResult) error) error {
	f.markAttempted(attemptKey, attemptValue, markAttempted)
	return f.retryDownload(ctx, retryMessage, attrs, func() error {
		result, err := f.downloadBlob(ctx, url)
		if err != nil {
			return err
		}
		return markDownloaded(result)
	})
}

func (f *Fetcher) retryDownload(ctx context.Context, message string, attrs []any, download func() error) error {
	var lastErr error
	for attempt := 0; attempt <= f.retries; attempt++ {
		if attempt > 0 {
			f.logger.Debug(message, append(attrs, "attempt", attempt)...)
			if err := sleepContext(ctx, 500*time.Millisecond); err != nil {
				return err
			}
		}

		lastErr = download()
		if lastErr == nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return lastErr
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (f *Fetcher) markDownloaded(ctx context.Context, id string, sha256Hash string, contentType string) error {
	_, err := f.db.ExecContext(ctx,
		"UPDATE attachments SET downloaded_at = ?, sha256 = ?, content_type = COALESCE(?, content_type) WHERE id = ?",
		nowText(),
		sha256Hash,
		nullString(contentType),
		id,
	)
	return err
}

func nowText() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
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
