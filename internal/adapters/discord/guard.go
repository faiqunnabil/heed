package discord

type Config struct {
	Token     string
	GuildID   string
	ChannelID string
	OwnerID   string
}

func Authorized(cfg Config, channelID, userID string) bool {
	if cfg.ChannelID == "" || channelID != cfg.ChannelID {
		return false
	}
	return cfg.OwnerID == "" || userID == cfg.OwnerID
}
