package discord

import (
	"context"
	"time"

	"github.com/bwmarrin/discordgo"

	"heed/internal/app"
	"heed/internal/domain"
	"heed/internal/present"
)

const (
	listLimit    = 15
	syncTimeout  = time.Minute
	syncCooldown = time.Minute
)

func commands() []*discordgo.ApplicationCommand {
	return []*discordgo.ApplicationCommand{
		{
			Name:        "tasks",
			Description: "List upcoming tasks",
			Options: []*discordgo.ApplicationCommandOption{{
				Type:        discordgo.ApplicationCommandOptionString,
				Name:        "range",
				Description: "How far ahead to look (default: next 7 days)",
				Choices: []*discordgo.ApplicationCommandOptionChoice{
					{Name: "Next 7 days", Value: "7d"},
					{Name: "Next 30 days", Value: "30d"},
					{Name: "All upcoming", Value: "all"},
				},
			}},
		},
		{Name: "brief", Description: "Show today's tasks and the next 3 days"},
		{Name: "sync", Description: "Sync tasks from Brone now"},
		{Name: "status", Description: "Show sync health and open tasks"},
		{Name: "settings", Description: "View or change settings", Options: settingsOptions()},
		{Name: "help", Description: "List commands and data sources"},
		{Name: "ping", Description: "Check that Heed is online"},
	}
}

func settingsOptions() []*discordgo.ApplicationCommandOption {
	sub := func(name, desc string, opts ...*discordgo.ApplicationCommandOption) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionSubCommand, Name: name, Description: desc, Options: opts}
	}
	text := func(name, desc string, required bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionString, Name: name, Description: desc, Required: required}
	}
	flag := func(name, desc string, required bool) *discordgo.ApplicationCommandOption {
		return &discordgo.ApplicationCommandOption{Type: discordgo.ApplicationCommandOptionBoolean, Name: name, Description: desc, Required: required}
	}
	return []*discordgo.ApplicationCommandOption{
		sub("view", "Show the current settings"),
		sub("reminders", "Choose when reminders are sent before a deadline",
			text("offsets", "For example 3d,1d,3h (d = days, h = hours, m = minutes)", true)),
		sub("quiet-hours", "Choose when reminders are held back",
			text("range", "For example 23:00-06:00, or off", true)),
		sub("brief", "Configure the morning brief",
			text("time", "For example 06:30, or off", false),
			flag("always", "Send the brief even when nothing is due", false)),
		sub("mentions", "Mention you on reminders",
			flag("enabled", "Turn mentions on or off", true)),
		sub("reset", "Restore all default settings"),
	}
}

func helpGroups() (map[string][]present.CommandHelp, []string) {
	order := []string{"📚 Tasks", "🔄 Sync", "⚙️ Settings", "🛠️ Other"}
	return map[string][]present.CommandHelp{
		"📚 Tasks": {
			{Name: "tasks", Description: "upcoming tasks, for 7 days, 30 days, or all"},
			{Name: "brief", Description: "today and the next 3 days at a glance"},
		},
		"🔄 Sync": {
			{Name: "sync", Description: "fetch the latest tasks from Brone"},
			{Name: "status", Description: "sync health, open tasks, and uptime"},
		},
		"⚙️ Settings": {
			{Name: "settings view", Description: "current settings"},
			{Name: "settings reminders", Description: "reminder offsets"},
			{Name: "settings quiet-hours", Description: "do-not-disturb window"},
			{Name: "settings brief", Description: "morning brief time"},
			{Name: "settings mentions", Description: "mention you on reminders"},
			{Name: "settings reset", Description: "restore defaults"},
		},
		"🛠️ Other": {
			{Name: "help", Description: "this message"},
			{Name: "ping", Description: "check that Heed is online"},
		},
	}, order
}

func (b *Bot) handleCommand(ctx context.Context, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	switch data.Name {
	case "tasks":
		b.cmdTasks(ctx, i, data)
	case "brief":
		b.cmdBrief(ctx, i)
	case "sync":
		b.cmdSync(ctx, i)
	case "status":
		b.cmdStatus(ctx, i)
	case "settings":
		b.cmdSettings(ctx, i, data)
	case "help":
		groups, order := helpGroups()
		b.replyCard(i, present.HelpCard(groups, order, b.deps.Version))
	case "ping":
		b.replyText(i, "🏓 Pong! Heed is online.")
	default:
		b.replyText(i, "❌ Unknown command.")
	}
}

func parseRange(v string) (time.Duration, string) {
	switch v {
	case "30d":
		return 30 * 24 * time.Hour, "📚 Tasks · next 30 days"
	case "all":
		return 0, "📚 All upcoming tasks"
	default:
		return 7 * 24 * time.Hour, "📚 Tasks · next 7 days"
	}
}

func (b *Bot) cmdTasks(ctx context.Context, i *discordgo.InteractionCreate, data discordgo.ApplicationCommandInteractionData) {
	choice := ""
	for _, o := range data.Options {
		if o.Name == "range" {
			choice = o.StringValue()
		}
	}
	window, title := parseRange(choice)

	items, err := b.deps.Tasks.Upcoming(ctx, window, listLimit+1)
	if err != nil {
		b.replyError(i, err)
		return
	}
	more := len(items) > listLimit
	if more {
		items = items[:listLimit]
	}
	b.replyCard(i, present.TasksCard(title, items, more, b.deps.Clock.Now()))
}

func (b *Bot) cmdBrief(ctx context.Context, i *discordgo.InteractionCreate) {
	now := b.deps.Clock.Now()
	content, err := b.deps.Brief.Compose(ctx, now, b.deps.Location)
	if err != nil {
		b.replyError(i, err)
		return
	}
	b.replyCard(i, present.BriefCard(content, now, b.deps.Location))
}

func (b *Bot) cmdStatus(ctx context.Context, i *discordgo.InteractionCreate) {
	snap, err := b.deps.Health.Snapshot(ctx)
	if err != nil {
		b.replyError(i, err)
		return
	}
	open, err := b.deps.Tasks.OpenCount(ctx)
	if err != nil {
		open = -1
	}
	b.replyCard(i, present.StatusCard(snap, open, b.deps.Version, b.deps.Location))
}

func (b *Bot) cmdSync(ctx context.Context, i *discordgo.InteractionCreate) {
	now := b.deps.Clock.Now()
	sh, err := b.deps.Health.Source(ctx, domain.SourceBrone)
	if err == nil && sh.HasRun && sh.Last.OK && now.Sub(sh.Last.At) < syncCooldown {
		b.replyCard(i, present.SyncResultCard(sh, nil, true))
		return
	}

	b.respond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseDeferredChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral},
	})

	base := b.ctx
	if base == nil {
		base = context.Background()
	}
	runCtx, cancel := context.WithTimeout(base, syncTimeout)
	defer cancel()
	_, runErr := b.deps.Syncer.Run(runCtx)

	sh, err = b.deps.Health.Source(runCtx, domain.SourceBrone)
	if err != nil {
		sh = app.SourceHealth{Source: domain.SourceBrone}
	}
	embeds := []*discordgo.MessageEmbed{cardEmbed(present.SyncResultCard(sh, runErr, false))}
	if _, err := b.session.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Embeds: &embeds}); err != nil {
		b.log.Warn("interaction edit failed", "error", err)
	}
}

func (b *Bot) cmdSettings(ctx context.Context, i *discordgo.InteractionCreate, data discordgo.ApplicationCommandInteractionData) {
	if len(data.Options) == 0 {
		b.replyText(i, "❌ Choose a subcommand.")
		return
	}
	sub := data.Options[0]
	opts := map[string]*discordgo.ApplicationCommandInteractionDataOption{}
	for _, o := range sub.Options {
		opts[o.Name] = o
	}

	var err error
	title := "✅ Settings saved"
	switch sub.Name {
	case "view":
		title = "⚙️ Settings"
	case "reminders":
		err = b.deps.Settings.Set(ctx, app.KeyOffsets, opts["offsets"].StringValue())
	case "quiet-hours":
		err = b.deps.Settings.Set(ctx, app.KeyQuietHours, opts["range"].StringValue())
	case "brief":
		if len(opts) == 0 {
			b.replyText(i, "❌ Provide `time`, `always`, or both.")
			return
		}
		if o, ok := opts["time"]; ok {
			err = b.deps.Settings.Set(ctx, app.KeyBriefTime, o.StringValue())
		}
		if o, ok := opts["always"]; ok && err == nil {
			err = b.deps.Settings.Set(ctx, app.KeyBriefAlways, onOff(o.BoolValue()))
		}
	case "mentions":
		err = b.deps.Settings.Set(ctx, app.KeyMention, onOff(opts["enabled"].BoolValue()))
	case "reset":
		err = b.deps.Settings.Reset(ctx)
		title = "↩️ Settings restored to defaults"
	default:
		b.replyText(i, "❌ Unknown subcommand.")
		return
	}
	if err != nil {
		b.replyError(i, err)
		return
	}

	st, err := b.deps.Settings.Current(ctx)
	if err != nil {
		b.replyError(i, err)
		return
	}
	b.replyCard(i, present.SettingsCard(title, st))
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}
