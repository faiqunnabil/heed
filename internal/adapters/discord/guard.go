// Package discord is the chat adapter: it translates slash commands and
// button presses into calls on the application layer and renders reminders.
//
// This is the only package that imports a Discord library.
package discord

// Config holds the Discord settings of one bot instance.
type Config struct {
	Token     string
	GuildID   string // optional: register commands in one guild (instant) instead of globally
	ChannelID string // the only channel the bot serves
	OwnerID   string // optional: the only user the bot serves
}

// Authorized reports whether an interaction coming from channelID by userID
// may be served.
//
// One bot instance serves one person. Isolation between people comes from
// running separate instances (each with its own token, channel and database),
// so this is only a defensive second line next to Discord's channel
// permissions: the channel must match, and if an owner is configured the user
// must match too.
func Authorized(cfg Config, channelID, userID string) bool {
	if cfg.ChannelID == "" || channelID != cfg.ChannelID {
		return false
	}
	return cfg.OwnerID == "" || userID == cfg.OwnerID
}
