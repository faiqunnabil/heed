package discord

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"heed/internal/present"
)

type action string

const (
	actionDone     action = "done"
	actionSnooze1h action = "snooze1h"
	actionSnooze3h action = "snooze3h"
	actionDismiss  action = "dismiss"
)

const customIDPrefix = "item"

func (a action) snoozeFor() (time.Duration, bool) {
	switch a {
	case actionSnooze1h:
		return time.Hour, true
	case actionSnooze3h:
		return 3 * time.Hour, true
	}
	return 0, false
}

func customID(itemID int64, a action) string {
	return fmt.Sprintf("%s:%d:%s", customIDPrefix, itemID, a)
}

func parseCustomID(s string) (int64, action, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 || parts[0] != customIDPrefix {
		return 0, "", fmt.Errorf("unrecognized component id %q", s)
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, "", fmt.Errorf("invalid item id in %q", s)
	}
	switch a := action(parts[2]); a {
	case actionDone, actionSnooze1h, actionSnooze3h, actionDismiss:
		return id, a, nil
	}
	return 0, "", fmt.Errorf("unknown action in %q", s)
}

func buttons(itemID int64) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "Done", Emoji: &discordgo.ComponentEmoji{Name: "✅"}, Style: discordgo.SuccessButton, CustomID: customID(itemID, actionDone)},
			discordgo.Button{Label: "Snooze 1h", Emoji: &discordgo.ComponentEmoji{Name: "⏰"}, Style: discordgo.SecondaryButton, CustomID: customID(itemID, actionSnooze1h)},
			discordgo.Button{Label: "Snooze 3h", Emoji: &discordgo.ComponentEmoji{Name: "⏰"}, Style: discordgo.SecondaryButton, CustomID: customID(itemID, actionSnooze3h)},
			discordgo.Button{Label: "Dismiss", Emoji: &discordgo.ComponentEmoji{Name: "🙈"}, Style: discordgo.SecondaryButton, CustomID: customID(itemID, actionDismiss)},
		}},
	}
}

const (
	colorInfo    = 0x5865F2
	colorSuccess = 0x57F287
	colorError   = 0xED4245
	colorWarn    = 0xFEE75C
	colorUrgent  = 0xED4245
	colorMuted   = 0x4F545C
)

func levelColor(l present.Level) int {
	switch l {
	case present.LevelUrgent:
		return colorUrgent
	case present.LevelSuccess:
		return colorSuccess
	case present.LevelError:
		return colorError
	case present.LevelMuted:
		return colorMuted
	case present.LevelWarn:
		return colorWarn
	default:
		return colorInfo
	}
}
