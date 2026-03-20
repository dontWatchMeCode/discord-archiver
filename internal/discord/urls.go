package discord

import "strings"

var knownHosts = []string{"discord.com", "discord.gg", "discord.net", "discordapp.com", "discordapp.net"}

func IsKnownHost(host string) bool {
	host = strings.ToLower(host)
	for _, suffix := range knownHosts {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}

func UserAvatarURL(userID string, avatarHash string) string {
	if userID == "" || avatarHash == "" {
		return ""
	}
	return "https://cdn.discordapp.com/avatars/" + userID + "/" + avatarHash + ".png"
}
