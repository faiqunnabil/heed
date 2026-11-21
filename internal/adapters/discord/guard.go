package discord

import "heed/internal/app"

type Config struct {
	Token   string
	GuildID string
}

func Authorized(b app.Binding, channelID, userID string) bool {
	return b.Bound() && channelID == b.ChannelID && userID == b.OwnerID
}
