package discord

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"heed/internal/present"
)

const (
	listLimit = 15 // tasks shown by /tugas
)

// commands returns the slash command definitions.
func commands() []*discordgo.ApplicationCommand {
	return []*discordgo.ApplicationCommand{
		{
			Name:        "ping",
			Description: "Cek apakah bot hidup",
		},
		{
			Name:        "status",
			Description: "Status bot dan sinkronisasi terakhir",
		},
		{
			Name:        "tugas",
			Description: "Daftar tugas yang akan datang",
			Options: []*discordgo.ApplicationCommandOption{{
				Type:        discordgo.ApplicationCommandOptionString,
				Name:        "rentang",
				Description: "Seberapa jauh ke depan (default: 7 hari)",
				Choices: []*discordgo.ApplicationCommandOptionChoice{
					{Name: "7 hari", Value: "7d"},
					{Name: "30 hari", Value: "30d"},
					{Name: "Semua", Value: "all"},
				},
			}},
		},
	}
}

func (b *Bot) handleCommand(ctx context.Context, i *discordgo.InteractionCreate) {
	data := i.ApplicationCommandData()
	switch data.Name {
	case "ping":
		b.reply(i, "🏓 Pong!", false)
	case "status":
		b.cmdStatus(ctx, i)
	case "tugas":
		b.cmdTugas(ctx, i, data)
	default:
		b.reply(i, "Perintah tidak dikenal.", true)
	}
}

// parseRange maps the /tugas "rentang" choice to a window and a title.
func parseRange(v string) (time.Duration, string) {
	switch v {
	case "30d":
		return 30 * 24 * time.Hour, "📚 Tugas 30 hari ke depan"
	case "all":
		return 0, "📚 Semua tugas mendatang"
	default:
		return 7 * 24 * time.Hour, "📚 Tugas 7 hari ke depan"
	}
}

func (b *Bot) cmdTugas(ctx context.Context, i *discordgo.InteractionCreate, data discordgo.ApplicationCommandInteractionData) {
	choice := ""
	for _, o := range data.Options {
		if o.Name == "rentang" {
			choice = o.StringValue()
		}
	}
	window, title := parseRange(choice)

	items, err := b.deps.Tasks.Upcoming(ctx, window, listLimit+1)
	if err != nil {
		b.reply(i, b.userMessage(err), true)
		return
	}
	truncated := len(items) > listLimit
	if truncated {
		items = items[:listLimit]
	}

	embed := &discordgo.MessageEmbed{
		Title:       title,
		Description: present.TaskList(items, b.deps.Clock.Now(), b.deps.Location),
		Color:       colorInfo,
	}
	if truncated {
		embed.Footer = &discordgo.MessageEmbedFooter{Text: fmt.Sprintf("Menampilkan %d tugas terdekat", listLimit)}
	}
	b.replyEmbed(i, embed, false)
}

func (b *Bot) cmdStatus(ctx context.Context, i *discordgo.InteractionCreate) {
	now := b.deps.Clock.Now()
	snap := b.deps.Health.Snapshot()

	var sync strings.Builder
	if len(snap.Syncs) == 0 {
		sync.WriteString("⏳ Belum ada sinkronisasi")
	}
	for _, s := range snap.Syncs {
		if s.OK {
			fmt.Fprintf(&sync, "✅ **%s**: %s lalu · %d item", s.Source, present.Duration(now.Sub(s.At)), s.Report.Fetched)
		} else {
			fmt.Fprintf(&sync, "❌ **%s**: gagal %s lalu\n`%s`", s.Source, present.Duration(now.Sub(s.At)), present.Truncate(s.Error, 200))
		}
		sync.WriteString("\n")
	}

	open := "?"
	if n, err := b.deps.Tasks.OpenCount(ctx); err == nil {
		open = fmt.Sprint(n)
	}

	b.replyEmbed(i, &discordgo.MessageEmbed{
		Title: "ℹ️ Status Heed",
		Color: colorInfo,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Versi", Value: b.deps.Version, Inline: true},
			{Name: "Aktif sejak", Value: present.Duration(now.Sub(snap.StartedAt)), Inline: true},
			{Name: "Zona waktu", Value: b.deps.Location.String(), Inline: true},
			{Name: "Tugas terbuka", Value: open, Inline: true},
			{Name: "Sinkronisasi", Value: strings.TrimSpace(sync.String())},
		},
	}, true)
}
