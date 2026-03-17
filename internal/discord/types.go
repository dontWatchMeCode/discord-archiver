package discord

import (
	"fmt"
	"net/url"
	"time"
)

const discordEpochMS = int64(1420070400000)

type User struct {
	ID            string `json:"id"`
	Username      string `json:"username"`
	GlobalName    string `json:"global_name"`
	Discriminator string `json:"discriminator"`
	Avatar        string `json:"avatar"`
	Bot           bool   `json:"bot"`
}

type Attachment struct {
	ID          string `json:"id"`
	Filename    string `json:"filename"`
	URL         string `json:"url"`
	ProxyURL    string `json:"proxy_url"`
	ContentType string `json:"content_type"`
}

func (a Attachment) CanonicalURL() string {
	if a.URL == "" {
		return ""
	}

	parsed, err := url.Parse(a.URL)
	if err != nil {
		return a.URL
	}

	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

type Message struct {
	ID              string       `json:"id"`
	ChannelID       string       `json:"channel_id"`
	GuildID         string       `json:"guild_id"`
	Timestamp       string       `json:"timestamp"`
	EditedTimestamp string       `json:"edited_timestamp"`
	Content         string       `json:"content"`
	Author          User         `json:"author"`
	Attachments     []Attachment `json:"attachments"`
}

func (m Message) CreatedAt() (time.Time, error) {
	if m.Timestamp != "" {
		ts, err := time.Parse(time.RFC3339Nano, m.Timestamp)
		if err == nil {
			return ts.UTC(), nil
		}
	}

	id, err := ParseSnowflake(m.ID)
	if err != nil {
		return time.Time{}, err
	}

	unixMS := (id >> 22) + discordEpochMS
	return time.UnixMilli(unixMS).UTC(), nil
}

func ParseSnowflake(value string) (int64, error) {
	var id int64
	_, err := fmt.Sscanf(value, "%d", &id)
	if err != nil {
		return 0, fmt.Errorf("parse snowflake %q: %w", value, err)
	}
	return id, nil
}
