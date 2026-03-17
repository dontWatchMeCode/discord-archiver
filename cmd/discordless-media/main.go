package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Roachbones/discordless/discordless-go/internal/archive"
	"github.com/Roachbones/discordless/discordless-go/internal/media"
)

func main() {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve home directory: %v\n", err)
		os.Exit(1)
	}
	defaultDB := filepath.Join(homeDir, ".local", "share", "discordless-go", "archive.db")
	defaultMedia := filepath.Join(homeDir, ".local", "share", "discordless-go", "media")

	var (
		dbPath      string
		mediaDir    string
		recheck     bool
		forceAll    bool
		delayMs     int
		retries     int
		watch       bool
		intervalSec int
		userAgent   string
	)
	flag.StringVar(&dbPath, "db", defaultDB, "sqlite database path")
	flag.StringVar(&mediaDir, "media", defaultMedia, "media directory path")
	flag.BoolVar(&recheck, "recheck", false, "recheck downloaded files (verify sha256)")
	flag.BoolVar(&forceAll, "all", false, "with -recheck: also recheck attachments missing sha256")
	flag.IntVar(&delayMs, "delay", 100, "delay between downloads in milliseconds (0 for no delay)")
	flag.IntVar(&retries, "retries", 1, "number of retry attempts per download (0 for no retries)")
	flag.BoolVar(&watch, "watch", false, "continuously watch for new attachments")
	flag.IntVar(&intervalSec, "interval", 10, "watch interval in seconds")
	flag.StringVar(&userAgent, "user-agent", "", "custom user agent (empty for random browser UA)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	store, err := archive.Open(context.Background(), dbPath)
	if err != nil {
		logger.Error("open archive", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	fetcher := media.NewFetcher(logger, store.DB, mediaDir, delayMs, retries, userAgent)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if watch {
		runWatch(ctx, logger, fetcher, time.Duration(intervalSec)*time.Second)
		return
	}

	var stats media.FetchStats
	if recheck {
		stats, err = fetcher.Recheck(ctx, forceAll)
		if err != nil {
			logger.Error("recheck failed", "error", err)
			os.Exit(1)
		}
	} else {
		stats, err = fetcher.FetchPending(ctx)
		if err != nil {
			logger.Error("fetch pending failed", "error", err)
			os.Exit(1)
		}
	}

	fmt.Printf("total: %d, downloaded: %d, skipped: %d, failed: %d\n",
		stats.Total, stats.Downloaded, stats.Skipped, stats.Failed)
}

func runWatch(ctx context.Context, logger *slog.Logger, fetcher *media.Fetcher, interval time.Duration) {
	for {
		stats, err := fetcher.FetchPending(ctx)
		if err != nil {
			logger.Error("fetch pending failed", "error", err)
		} else if stats.Total > 0 {
			logger.Info("fetch completed",
				"total", stats.Total,
				"downloaded", stats.Downloaded,
				"skipped", stats.Skipped,
				"failed", stats.Failed)
		}

		select {
		case <-ctx.Done():
			logger.Info("watch stopped")
			return
		case <-time.After(interval):
			continue
		}
	}
}
