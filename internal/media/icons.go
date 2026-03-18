package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Roachbones/discordless/discordless-go/internal/db"
)

func (f *Fetcher) FetchGuildIcons(ctx context.Context) (FetchStats, error) {
	icons, err := f.queries.ListPendingGuildIcons(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending guild icons: %w", err)
	}

	stats := FetchStats{Total: len(icons)}
	for _, icon := range icons {
		if f.delay > 0 {
			time.Sleep(f.delay)
		}
		if err := f.downloadGuildIcon(ctx, icon); err != nil {
			f.logger.Warn("download guild icon failed", "guild_id", icon.GuildID, "error", err)
			stats.Failed++
			continue
		}
		stats.Downloaded++
	}

	return stats, nil
}

func (f *Fetcher) FetchUserAvatars(ctx context.Context) (FetchStats, error) {
	avatars, err := f.queries.ListPendingUserAvatars(ctx)
	if err != nil {
		return FetchStats{}, fmt.Errorf("list pending user avatars: %w", err)
	}

	stats := FetchStats{Total: len(avatars)}
	for _, avatar := range avatars {
		if f.delay > 0 {
			time.Sleep(f.delay)
		}
		if err := f.downloadUserAvatar(ctx, avatar); err != nil {
			f.logger.Warn("download user avatar failed", "user_id", avatar.UserID, "error", err)
			stats.Failed++
			continue
		}
		stats.Downloaded++
	}

	return stats, nil
}

func (f *Fetcher) downloadGuildIcon(ctx context.Context, icon db.GuildIcon) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := f.db.ExecContext(ctx,
		"UPDATE guild_icons SET download_attempted_at = ? WHERE guild_id = ?",
		now, icon.GuildID,
	); err != nil {
		f.logger.Warn("mark download attempted", "guild_id", icon.GuildID, "error", err)
	}

	var lastErr error
	for attempt := 0; attempt <= f.retries; attempt++ {
		if attempt > 0 {
			f.logger.Debug("retrying guild icon download", "guild_id", icon.GuildID, "attempt", attempt)
			time.Sleep(500 * time.Millisecond)
		}

		sha256Hash, err := f.downloadURL(ctx, icon.IconUrl)
		if err != nil {
			lastErr = err
			continue
		}

		if err := f.queries.MarkGuildIconDownloaded(ctx, db.MarkGuildIconDownloadedParams{
			DownloadedAt: nullString(time.Now().UTC().Format(time.RFC3339Nano)),
			Sha256:       nullString(sha256Hash),
			GuildID:      icon.GuildID,
		}); err != nil {
			return fmt.Errorf("mark guild icon downloaded: %w", err)
		}
		f.logger.Info("downloaded guild icon", "guild_id", icon.GuildID)
		return nil
	}
	return lastErr
}

func (f *Fetcher) downloadUserAvatar(ctx context.Context, avatar db.UserAvatar) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := f.db.ExecContext(ctx,
		"UPDATE user_avatars SET download_attempted_at = ? WHERE user_id = ?",
		now, avatar.UserID,
	); err != nil {
		f.logger.Warn("mark download attempted", "user_id", avatar.UserID, "error", err)
	}

	var lastErr error
	for attempt := 0; attempt <= f.retries; attempt++ {
		if attempt > 0 {
			f.logger.Debug("retrying user avatar download", "user_id", avatar.UserID, "attempt", attempt)
			time.Sleep(500 * time.Millisecond)
		}

		sha256Hash, err := f.downloadURL(ctx, avatar.AvatarUrl)
		if err != nil {
			lastErr = err
			continue
		}

		if err := f.queries.MarkUserAvatarDownloaded(ctx, db.MarkUserAvatarDownloadedParams{
			DownloadedAt: nullString(time.Now().UTC().Format(time.RFC3339Nano)),
			Sha256:       nullString(sha256Hash),
			UserID:       avatar.UserID,
		}); err != nil {
			return fmt.Errorf("mark user avatar downloaded: %w", err)
		}
		f.logger.Info("downloaded user avatar", "user_id", avatar.UserID)
		return nil
	}
	return lastErr
}

func (f *Fetcher) downloadURL(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	ua := f.userAgent
	if ua == "" {
		ua = randomUserAgent()
	}
	req.Header.Set("User-Agent", ua)

	resp, err := f.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("http status %d", resp.StatusCode)
	}

	if err := os.MkdirAll(f.mediaDir, 0o755); err != nil {
		return "", fmt.Errorf("create media dir: %w", err)
	}

	tempFile, err := os.CreateTemp(f.mediaDir, "download-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temp file: %w", err)
	}
	tempPath := tempFile.Name()

	hash := sha256.New()
	writer := io.MultiWriter(tempFile, hash)

	_, err = io.Copy(writer, resp.Body)
	if err != nil {
		tempFile.Close()
		os.Remove(tempPath)
		return "", fmt.Errorf("write body: %w", err)
	}
	tempFile.Close()

	sha256Hash := hex.EncodeToString(hash.Sum(nil))
	blobPath := f.blobPath(sha256Hash)

	if err := os.MkdirAll(filepath.Dir(blobPath), 0o755); err != nil {
		os.Remove(tempPath)
		return "", fmt.Errorf("create blob dir: %w", err)
	}

	if err := os.Rename(tempPath, blobPath); err != nil {
		os.Remove(tempPath)
		return "", fmt.Errorf("rename to blob: %w", err)
	}

	return sha256Hash, nil
}
