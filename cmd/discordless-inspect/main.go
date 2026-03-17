package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/Roachbones/discordless/discordless-go/internal/archive"
	"github.com/Roachbones/discordless/discordless-go/internal/db"
)

func main() {
	var databasePath string
	var channelID string
	var limit int

	flag.StringVar(&databasePath, "db", defaultDBPath(), "sqlite database path")
	flag.StringVar(&channelID, "channel", "", "channel id to inspect")
	flag.IntVar(&limit, "limit", 20, "number of messages to print")
	flag.Parse()

	store, err := archive.Open(context.Background(), databasePath)
	if err != nil {
		slog.Error("open archive", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	count, err := store.Queries.GetMessageCount(context.Background())
	if err != nil {
		slog.Error("count messages", "error", err)
		os.Exit(1)
	}

	fmt.Printf("messages: %d\n", count)
	if channelID == "" {
		return
	}

	rows, err := store.Queries.GetLatestMessagesByChannel(context.Background(), db.GetLatestMessagesByChannelParams{
		ChannelID: channelID,
		Limit:     int64(limit),
	})
	if err != nil {
		slog.Error("load channel messages", "error", err)
		os.Exit(1)
	}

	for _, row := range rows {
		fmt.Printf("%s %s\n", row.CreatedAt, row.Content)
	}
}

func defaultDBPath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "archive.db"
	}
	return homeDir + "/.local/share/discordless-go/archive.db"
}
