package discord

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"ubot/internal/present"
)

// action is what a button does.
type action string

const (
	actionDone     action = "done"
	actionSnooze1h action = "snooze1h"
	actionSnooze3h action = "snooze3h"
	actionDismiss  action = "dismiss"
)

const customIDPrefix = "item"

// snoozeFor returns the snooze length of a snooze action.
func (a action) snoozeFor() (time.Duration, bool) {
	switch a {
	case actionSnooze1h:
		return time.Hour, true
	case actionSnooze3h:
		return 3 * time.Hour, true
	}
	return 0, false
}

// customID encodes "item:<id>:<action>". Discord allows up to 100 characters.
func customID(itemID int64, a action) string {
	return fmt.Sprintf("%s:%d:%s", customIDPrefix, itemID, a)
}

// parseCustomID is the inverse of customID.
func parseCustomID(s string) (int64, action, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 || parts[0] != customIDPrefix {
		return 0, "", fmt.Errorf("unrecognised component id %q", s)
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

// buttons builds the action row attached to every reminder.
func buttons(itemID int64) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{
		discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: "✅ Selesai", Style: discordgo.SuccessButton, CustomID: customID(itemID, actionDone)},
			discordgo.Button{Label: "⏰ Tunda 1 jam", Style: discordgo.SecondaryButton, CustomID: customID(itemID, actionSnooze1h)},
			discordgo.Button{Label: "⏰ Tunda 3 jam", Style: discordgo.SecondaryButton, CustomID: customID(itemID, actionSnooze3h)},
			discordgo.Button{Label: "🙈 Abaikan", Style: discordgo.DangerButton, CustomID: customID(itemID, actionDismiss)},
		}},
	}
}

// Embed colours.
const (
	colorInfo   = 0x3498DB
	colorWarn   = 0xF39C12
	colorUrgent = 0xE74C3C
	colorDone   = 0x95A5A6
)

func levelColor(l present.Level) int {
	switch l {
	case present.LevelUrgent:
		return colorUrgent
	case present.LevelWarn:
		return colorWarn
	default:
		return colorInfo
	}
}
