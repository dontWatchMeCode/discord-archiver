package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/Roachbones/discordless/discordless-go/internal/archive"
	"github.com/Roachbones/discordless/discordless-go/internal/certs"
	"github.com/Roachbones/discordless/discordless-go/internal/config"
	"github.com/Roachbones/discordless/discordless-go/internal/ingest"
	"github.com/Roachbones/discordless/discordless-go/internal/proxy"
)

func main() {
	cfg, err := config.Parse()
	if err != nil {
		slog.Error("parse config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ca, err := certs.LoadOrCreateForDB(cfg.Database)
	if err != nil {
		logger.Error("load mitm CA", "error", err)
		os.Exit(1)
	}
	if ca.Created {
		logger.Info("generated local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	} else {
		logger.Info("loaded local MITM CA", "cert", ca.CertPath, "key", ca.KeyPath)
	}

	store, err := archive.Open(context.Background(), cfg.Database)
	if err != nil {
		logger.Error("open archive", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	processor := ingest.NewProcessor(logger, ingest.NewService(store), 2, 2048)
	defer processor.Close()

	server := proxy.NewServer(cfg.ListenAddr, logger, processor, cfg.Verbose, ca.Certificate)
	if err := server.ListenAndServe(); err != nil {
		logger.Error("proxy stopped", "error", err)
		os.Exit(1)
	}
}
