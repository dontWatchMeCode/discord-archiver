package media

import (
	"context"
	"fmt"
	"time"

	"github.com/dontWatchMeCode/discord-archiver/internal/db"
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
	f.markAttempted(ctx, "guild_id", icon.GuildID, func() error {
		_, err := f.db.ExecContext(ctx,
			"UPDATE guild_icons SET download_attempted_at = ? WHERE guild_id = ?",
			time.Now().UTC().Format(time.RFC3339Nano), icon.GuildID,
		)
		return err
	})

	return f.retryDownload(ctx, "retrying guild icon download", []any{"guild_id", icon.GuildID}, func() error {
		result, err := f.downloadBlob(ctx, icon.IconUrl)
		if err != nil {
			return err
		}

		if err := f.queries.MarkGuildIconDownloaded(ctx, db.MarkGuildIconDownloadedParams{
			DownloadedAt: nullString(time.Now().UTC().Format(time.RFC3339Nano)),
			Sha256:       nullString(result.sha256Hash),
			GuildID:      icon.GuildID,
		}); err != nil {
			return fmt.Errorf("mark guild icon downloaded: %w", err)
		}
		f.logger.Info("downloaded guild icon", "guild_id", icon.GuildID)
		return nil
	})
}

func (f *Fetcher) downloadUserAvatar(ctx context.Context, avatar db.UserAvatar) error {
	f.markAttempted(ctx, "user_id", avatar.UserID, func() error {
		_, err := f.db.ExecContext(ctx,
			"UPDATE user_avatars SET download_attempted_at = ? WHERE user_id = ?",
			time.Now().UTC().Format(time.RFC3339Nano), avatar.UserID,
		)
		return err
	})

	return f.retryDownload(ctx, "retrying user avatar download", []any{"user_id", avatar.UserID}, func() error {
		result, err := f.downloadBlob(ctx, avatar.AvatarUrl)
		if err != nil {
			return err
		}

		if err := f.queries.MarkUserAvatarDownloaded(ctx, db.MarkUserAvatarDownloadedParams{
			DownloadedAt: nullString(time.Now().UTC().Format(time.RFC3339Nano)),
			Sha256:       nullString(result.sha256Hash),
			UserID:       avatar.UserID,
		}); err != nil {
			return fmt.Errorf("mark user avatar downloaded: %w", err)
		}
		f.logger.Info("downloaded user avatar", "user_id", avatar.UserID)
		return nil
	})
}
