package discord

import (
	"context"
	"fmt"
	"strings"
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
		{
			Name:        "sinkron",
			Description: "Sinkronkan tugas dari Brone sekarang",
		},
		{
			Name:        "bantuan",
			Description: "Daftar perintah dan fitur yang aktif",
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
	case "sinkron":
		b.cmdSinkron(ctx, i)
	case "bantuan":
		b.cmdBantuan(i)
	default:
		b.reply(i, "Perintah tidak dikenal.", true)
	}
}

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
	snap, err := b.deps.Health.Snapshot(ctx)
	if err != nil {
		b.reply(i, b.userMessage(err), true)
		return
	}

	lines := make([]string, 0, len(snap.Sources))
	for _, sh := range snap.Sources {
		lines = append(lines, syncLine(sh, now))
	}
	sync := strings.Join(lines, "\n")
	if sync == "" {
		sync = "⏳ Belum ada sinkronisasi"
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
			{Name: "Sinkronisasi", Value: sync},
		},
	}, true)
}

func syncLine(sh app.SourceHealth, now time.Time) string {
	name := present.SourceName(sh.Source)
	if !sh.HasRun {
		return fmt.Sprintf("⏳ **%s**: belum pernah disinkronkan", name)
	}
	ago := present.Duration(now.Sub(sh.Last.At))
	if sh.Last.OK {
		return fmt.Sprintf("✅ **%s**: %s lalu · %s", name, ago, present.SyncCounts(sh.Last))
	}
	last := "belum pernah berhasil"
	if !sh.LastSuccess.IsZero() {
		last = "terakhir berhasil " + present.Duration(now.Sub(sh.LastSuccess)) + " lalu"
	}
	return fmt.Sprintf("❌ **%s**: gagal %d kali berturut-turut · %s\n%s",
		name, sh.FailStreak, last, present.Code(present.Truncate(sh.Last.Error, 200)))
}

func (b *Bot) cmdSinkron(ctx context.Context, i *discordgo.InteractionCreate) {
	now := b.deps.Clock.Now()
	sh, err := b.deps.Health.Source(ctx, domain.SourceBrone)
	if err == nil && sh.HasRun && sh.Last.OK && now.Sub(sh.Last.At) < syncCooldown {
		b.reply(i, "Baru saja disinkronkan.\n"+syncLine(sh, now), true)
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

	content := "✅ Sinkronisasi selesai."
	if runErr != nil {
		content = "❌ Sinkronisasi gagal.\n" + present.SyncHint(domain.SourceBrone, runErr)
	}
	if sh, err := b.deps.Health.Source(runCtx, domain.SourceBrone); err == nil && sh.HasRun {
		content += "\n" + syncLine(sh, b.deps.Clock.Now())
	}
	if _, err := b.session.InteractionResponseEdit(i.Interaction, &discordgo.WebhookEdit{Content: &content}); err != nil {
		b.log.Warn("interaction edit failed", "error", err)
	}
}

func (b *Bot) cmdBantuan(i *discordgo.InteractionCreate) {
	cmds := commands()
	lines := make([]string, 0, len(cmds))
	for _, c := range cmds {
		lines = append(lines, fmt.Sprintf("`/%s` — %s", c.Name, c.Description))
	}
	b.replyEmbed(i, &discordgo.MessageEmbed{
		Title: "📖 Bantuan Heed",
		Color: colorInfo,
		Fields: []*discordgo.MessageEmbedField{
			{Name: "Perintah", Value: strings.Join(lines, "\n")},
			{Name: "Sumber data", Value: "✅ Brone\n🕒 Google Calendar (segera)\n🕒 Jadwal kuliah dan presensi (segera)"},
		},
		Footer: &discordgo.MessageEmbedFooter{Text: "Heed " + b.deps.Version},
	}, true)
}
