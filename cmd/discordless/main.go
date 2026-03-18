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
	"github.com/Roachbones/discordless/discordless-go/internal/certs"
	"github.com/Roachbones/discordless/discordless-go/internal/ingest"
	"github.com/Roachbones/discordless/discordless-go/internal/media"
	"github.com/Roachbones/discordless/discordless-go/internal/proxy"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <command> [options]\n\nCommands:\n  proxy  Run MITM proxy\n  media  Download attachments\n  serve  Run proxy + media watcher\n", os.Args[0])
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "proxy":
		runProxy(os.Args[2:])
	case "media":
		runMedia(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", os.Args[1])
		os.Exit(1)
	}
}

func defaultDBPath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "archive.db"
	}
	return filepath.Join(homeDir, ".local", "share", "discordless-go", "archive.db")
}

func defaultMediaPath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "media"
	}
	return filepath.Join(homeDir, ".local", "share", "discordless-go", "media")
}

func runProxy(args []string) {
	fs := flag.NewFlagSet("proxy", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "sqlite database path")
	listen := fs.String("listen", ":8080", "proxy listen address")
	verbose := fs.Bool("verbose", false, "enable verbose proxy logging")
	debug := fs.Bool("debug", false, "enable debug logging for gateway frames")
	fs.Parse(args)

	logLevel := slog.LevelInfo
	if *debug {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))

	ca, err := certs.LoadOrCreateForDB(*dbPath)
	if err != nil {
		logger.Error("load mitm CA", "error", err)
		os.Exit(1)
	}
	if ca.Created {
		logger.Info("generated local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	} else {
		logger.Info("loaded local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	}

	store, err := archive.Open(context.Background(), *dbPath)
	if err != nil {
		logger.Error("open archive", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	processor := ingest.NewProcessor(logger, ingest.NewService(store), 2, 2048)
	defer processor.Close()

	server := proxy.NewServer(*listen, logger, processor, *verbose, ca.Certificate)
	if err := server.ListenAndServe(); err != nil {
		logger.Error("proxy stopped", "error", err)
		os.Exit(1)
	}
}

func runMedia(args []string) {
	fs := flag.NewFlagSet("media", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "sqlite database path")
	mediaDir := fs.String("media", defaultMediaPath(), "media directory path")
	recheck := fs.Bool("recheck", false, "recheck downloaded files (verify sha256)")
	forceAll := fs.Bool("all", false, "with -recheck: also recheck attachments missing sha256")
	delayMs := fs.Int("delay", 100, "delay between downloads in milliseconds (0 for no delay)")
	retries := fs.Int("retries", 1, "number of retry attempts per download (0 for no retries)")
	watch := fs.Bool("watch", false, "continuously watch for new attachments")
	intervalSec := fs.Int("interval", 10, "watch interval in seconds")
	userAgent := fs.String("user-agent", "", "custom user agent (empty for random browser UA)")
	skipIcons := fs.Bool("skip-icons", false, "skip guild icon downloads")
	skipAvatars := fs.Bool("skip-avatars", false, "skip user avatar downloads")
	orphan := fs.Bool("orphan", false, "list files on disk not in database")
	gc := fs.Bool("gc", false, "delete orphaned files (files on disk not in database)")
	fs.Parse(args)

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	store, err := archive.Open(context.Background(), *dbPath)
	if err != nil {
		logger.Error("open archive", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	fetcher := media.NewFetcher(logger, store.DB, *mediaDir, *delayMs, *retries, *userAgent)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if *orphan {
		stats, err := fetcher.FindOrphans(ctx)
		if err != nil {
			logger.Error("find orphans failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("total files: %d, orphans: %d\n", stats.TotalFiles, stats.OrphanCount)
		for _, path := range stats.Orphans {
			fmt.Println(path)
		}
		return
	}

	if *gc {
		removed, err := fetcher.RemoveOrphans(ctx)
		if err != nil {
			logger.Error("remove orphans failed", "error", err)
			os.Exit(1)
		}
		fmt.Printf("removed %d orphaned files\n", removed)
		return
	}

	if *watch {
		runWatch(ctx, logger, fetcher, time.Duration(*intervalSec)*time.Second, !*skipIcons, !*skipAvatars)
		return
	}

	var stats media.FetchStats
	if *recheck {
		stats, err = fetcher.Recheck(ctx, *forceAll)
		if err != nil {
			logger.Error("recheck failed", "error", err)
			os.Exit(1)
		}
	} else {
		stats, err = fetchAll(ctx, logger, fetcher, !*skipIcons, !*skipAvatars)
		if err != nil {
			logger.Error("fetch failed", "error", err)
			os.Exit(1)
		}
	}

	fmt.Printf("total: %d, downloaded: %d, skipped: %d, failed: %d\n",
		stats.Total, stats.Downloaded, stats.Skipped, stats.Failed)
}

func fetchAll(ctx context.Context, logger *slog.Logger, fetcher *media.Fetcher, includeIcons bool, includeAvatars bool) (media.FetchStats, error) {
	var total media.FetchStats

	stats, err := fetcher.FetchPending(ctx)
	if err != nil {
		return total, fmt.Errorf("fetch attachments: %w", err)
	}
	total.Total += stats.Total
	total.Downloaded += stats.Downloaded
	total.Failed += stats.Failed

	if includeIcons {
		stats, err = fetcher.FetchGuildIcons(ctx)
		if err != nil {
			logger.Warn("fetch guild icons failed", "error", err)
		} else {
			total.Total += stats.Total
			total.Downloaded += stats.Downloaded
			total.Failed += stats.Failed
		}
	}

	if includeAvatars {
		stats, err = fetcher.FetchUserAvatars(ctx)
		if err != nil {
			logger.Warn("fetch user avatars failed", "error", err)
		} else {
			total.Total += stats.Total
			total.Downloaded += stats.Downloaded
			total.Failed += stats.Failed
		}
	}

	return total, nil
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	dbPath := fs.String("db", defaultDBPath(), "sqlite database path")
	mediaDir := fs.String("media", defaultMediaPath(), "media directory path")
	listen := fs.String("listen", ":8080", "proxy listen address")
	verbose := fs.Bool("verbose", false, "enable verbose proxy logging")
	debug := fs.Bool("debug", false, "enable debug logging for gateway frames")
	delayMs := fs.Int("delay", 100, "delay between downloads in milliseconds (0 for no delay)")
	retries := fs.Int("retries", 1, "number of retry attempts per download (0 for no retries)")
	intervalSec := fs.Int("interval", 10, "watch interval in seconds")
	userAgent := fs.String("user-agent", "", "custom user agent (empty for random browser UA)")
	skipIcons := fs.Bool("skip-icons", false, "skip guild icon downloads")
	skipAvatars := fs.Bool("skip-avatars", false, "skip user avatar downloads")
	fs.Parse(args)

	logLevel := slog.LevelInfo
	if *debug {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel}))

	ca, err := certs.LoadOrCreateForDB(*dbPath)
	if err != nil {
		logger.Error("load mitm CA", "error", err)
		os.Exit(1)
	}
	if ca.Created {
		logger.Info("generated local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	} else {
		logger.Info("loaded local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	}

	store, err := archive.Open(context.Background(), *dbPath)
	if err != nil {
		logger.Error("open archive", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	processor := ingest.NewProcessor(logger, ingest.NewService(store), 2, 2048)
	defer processor.Close()

	proxyServer := proxy.NewServer(*listen, logger, processor, *verbose, ca.Certificate)

	fetcher := media.NewFetcher(logger, store.DB, *mediaDir, *delayMs, *retries, *userAgent)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	go func() {
		if err := proxyServer.ListenAndServe(); err != nil {
			logger.Error("proxy stopped", "error", err)
			cancel()
		}
	}()

	logger.Info("starting media watcher", "interval", fmt.Sprintf("%ds", *intervalSec))
	runWatch(ctx, logger, fetcher, time.Duration(*intervalSec)*time.Second, !*skipIcons, !*skipAvatars)
}

func runWatch(ctx context.Context, logger *slog.Logger, fetcher *media.Fetcher, interval time.Duration, includeIcons bool, includeAvatars bool) {
	for {
		stats, err := fetchAll(ctx, logger, fetcher, includeIcons, includeAvatars)
		if err != nil {
			logger.Error("fetch failed", "error", err)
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
