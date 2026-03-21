package discord

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"
)

const discordEpochMS = int64(1420070400000)

type User struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	GlobalName string `json:"global_name"`
	Avatar     string `json:"avatar"`
	Bot        bool   `json:"bot"`
}

type Guild struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Icon       string           `json:"icon"`
	IconHash   string           `json:"icon_hash"`
	Properties *GuildProperties `json:"properties"`
	Guild      *Guild           `json:"guild"`
}

type GuildProperties struct {
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	IconHash string `json:"icon_hash"`
}

func (g Guild) IconURL() string {
	id := g.EffectiveID()
	icon := g.EffectiveIcon()
	if id == "" || icon == "" {
		return ""
	}
	return fmt.Sprintf("https://cdn.discordapp.com/icons/%s/%s.png", id, icon)
}

func (g Guild) EffectiveID() string {
	if g.ID != "" {
		return g.ID
	}
	if g.Guild != nil {
		return g.Guild.EffectiveID()
	}
	return ""
}

func (g Guild) EffectiveName() string {
	if g.Name != "" {
		return g.Name
	}
	if g.Properties != nil && g.Properties.Name != "" {
		return g.Properties.Name
	}
	if g.Guild != nil {
		return g.Guild.EffectiveName()
	}
	return ""
}

func (g Guild) EffectiveIcon() string {
	if g.Icon != "" {
		return g.Icon
	}
	if g.IconHash != "" {
		return g.IconHash
	}
	if g.Properties != nil {
		if g.Properties.Icon != "" {
			return g.Properties.Icon
		}
		if g.Properties.IconHash != "" {
			return g.Properties.IconHash
		}
	}
	if g.Guild != nil {
		return g.Guild.EffectiveIcon()
	}
	return ""
}

type Channel struct {
	ID         string `json:"id"`
	GuildID    string `json:"guild_id"`
	Name       string `json:"name"`
	Type       int64  `json:"type"`
	Topic      string `json:"topic"`
	Recipients []User `json:"recipients"`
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

type GatewayPayload struct {
	T string          `json:"t"`
	D json.RawMessage `json:"d"`
}

type ReadyEvent struct {
	User            User         `json:"user"`
	Guilds          []ReadyGuild `json:"guilds"`
	PrivateChannels []Channel    `json:"private_channels"`
}

type ReadyGuild struct {
	ID         string          `json:"id"`
	Properties GuildProperties `json:"properties"`
	Channels   []Channel       `json:"channels"`
	Threads    []ReadyThread   `json:"threads"`
}

type ReadyThread struct {
	ID   string `json:"id"`
	Name string `json:"name"`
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
