package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/discordgo"

	"heed/internal/app"
	"heed/internal/clock"
	"heed/internal/domain"
	"heed/internal/ports"
	"heed/internal/present"
	"heed/internal/reminder"
)

// Deps are the collaborators of the bot.
type Deps struct {
	Tasks    *app.Tasks
	Health   *app.Health
	Clock    clock.Clock
	Location *time.Location
	Version  string
	Logger   *slog.Logger
}

// Bot is the Discord adapter. It implements ports.Notifier.
type Bot struct {
	cfg     Config
	deps    Deps
	log     *slog.Logger
	session *discordgo.Session

	ctx       context.Context
	ready     chan error
	readyOnce sync.Once
}

var _ ports.Notifier = (*Bot)(nil)

// interactionTimeout keeps handlers inside Discord's 3 second acknowledgement window.
const interactionTimeout = 2500 * time.Millisecond

// New creates a Bot. Nothing is sent until Start is called.
func New(cfg Config, deps Deps) (*Bot, error) {
	s, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("discord: %w", err)
	}
	// Slash commands and buttons need no privileged intent.
	s.Identify.Intents = discordgo.IntentsGuilds

	log := deps.Logger
	if log == nil {
		log = slog.Default()
	}
	b := &Bot{cfg: cfg, deps: deps, log: log, session: s, ready: make(chan error, 1)}
	s.AddHandler(b.onReady)
	s.AddHandler(b.onInteraction)
	return b, nil
}

// Start connects to Discord and registers the slash commands. It returns once
// the commands are registered, or when ctx ends or an error occurs.
func (b *Bot) Start(ctx context.Context) error {
	b.ctx = ctx
	if err := b.session.Open(); err != nil {
		return fmt.Errorf("discord: connect: %w", err)
	}
	select {
	case err := <-b.ready:
		if err != nil {
			_ = b.session.Close()
			return err
		}
		return nil
	case <-ctx.Done():
		_ = b.session.Close()
		return ctx.Err()
	case <-time.After(30 * time.Second):
		_ = b.session.Close()
		return errors.New("discord: timed out waiting for the gateway to become ready")
	}
}

// Close disconnects from Discord.
func (b *Bot) Close() error { return b.session.Close() }

func (b *Bot) onReady(_ *discordgo.Session, r *discordgo.Ready) {
	_, err := b.session.ApplicationCommandBulkOverwrite(r.User.ID, b.cfg.GuildID, commands())
	if err != nil {
		err = fmt.Errorf("discord: register commands: %w", err)
		b.log.Error("command registration failed", "error", err)
	} else {
		b.log.Info("discord ready", "user", r.User.Username)
	}
	b.readyOnce.Do(func() { b.ready <- err })
}

// Notify implements ports.Notifier: it posts a reminder with action buttons.
func (b *Bot) Notify(ctx context.Context, d reminder.Decision) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	card := present.ReminderCard(d, b.deps.Location)
	embed := &discordgo.MessageEmbed{
		Title:       card.Title,
		Description: card.Description,
		Color:       levelColor(card.Level),
		Timestamp:   d.At.UTC().Format(time.RFC3339),
	}
	if strings.HasPrefix(card.URL, "https://") || strings.HasPrefix(card.URL, "http://") {
		embed.URL = card.URL
	}
	for _, f := range card.Fields {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: f.Name, Value: f.Value, Inline: f.Inline})
	}

	msg := &discordgo.MessageSend{
		Embeds:     []*discordgo.MessageEmbed{embed},
		Components: buttons(card.ItemID),
	}
	if b.cfg.OwnerID != "" { // a mention makes Discord push-notify the phone
		msg.Content = "<@" + b.cfg.OwnerID + ">"
		msg.AllowedMentions = &discordgo.MessageAllowedMentions{Users: []string{b.cfg.OwnerID}}
	}
	if _, err := b.session.ChannelMessageSendComplex(b.cfg.ChannelID, msg); err != nil {
		return fmt.Errorf("discord: send reminder: %w", err)
	}
	return nil
}

// ---- interactions ---------------------------------------------------------

func userID(i *discordgo.InteractionCreate) string {
	if i.Member != nil && i.Member.User != nil {
		return i.Member.User.ID
	}
	if i.User != nil {
		return i.User.ID
	}
	return ""
}

func (b *Bot) onInteraction(_ *discordgo.Session, i *discordgo.InteractionCreate) {
	base := b.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, interactionTimeout)
	defer cancel()

	if !Authorized(b.cfg, i.ChannelID, userID(i)) {
		b.reply(i, "Bot ini hanya melayani channel dan pemiliknya.", true)
		return
	}
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		b.handleCommand(ctx, i)
	case discordgo.InteractionMessageComponent:
		b.handleComponent(ctx, i)
	}
}

func (b *Bot) respond(i *discordgo.InteractionCreate, resp *discordgo.InteractionResponse) {
	if err := b.session.InteractionRespond(i.Interaction, resp); err != nil {
		b.log.Warn("interaction response failed", "error", err)
	}
}

func (b *Bot) reply(i *discordgo.InteractionCreate, content string, ephemeral bool) {
	data := &discordgo.InteractionResponseData{Content: content}
	if ephemeral {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	b.respond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: data,
	})
}

func (b *Bot) replyEmbed(i *discordgo.InteractionCreate, embed *discordgo.MessageEmbed, ephemeral bool) {
	data := &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{embed}}
	if ephemeral {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	b.respond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: data,
	})
}

// handleComponent processes a press on one of the reminder buttons.
func (b *Bot) handleComponent(ctx context.Context, i *discordgo.InteractionCreate) {
	id, act, err := parseCustomID(i.MessageComponentData().CustomID)
	if err != nil {
		b.reply(i, "Tombol ini tidak dikenali.", true)
		return
	}

	var (
		item domain.Item
		note string
	)
	switch act {
	case actionDone:
		item, err = b.deps.Tasks.Complete(ctx, id)
		note = "✅ Ditandai selesai"
	case actionDismiss:
		item, err = b.deps.Tasks.Dismiss(ctx, id)
		note = "🙈 Diabaikan"
	default:
		d, _ := act.snoozeFor()
		item, err = b.deps.Tasks.Snooze(ctx, id, d)
		note = "⏰ Ditunda sampai " + item.SnoozedUntil.In(b.deps.Location).Format("15.04")
	}
	if err != nil {
		b.reply(i, b.userMessage(err), true)
		return
	}

	// Keep the original embed, stamp the outcome on it and drop the buttons so
	// a reminder cannot be actioned twice.
	var embeds []*discordgo.MessageEmbed
	if i.Message != nil {
		embeds = i.Message.Embeds
	}
	if len(embeds) > 0 {
		embeds[0].Footer = &discordgo.MessageEmbedFooter{Text: note}
		embeds[0].Color = colorDone
	}
	b.respond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Embeds:     embeds,
			Components: []discordgo.MessageComponent{}, // explicit empty list removes the buttons
		},
	})
	b.log.Info("reminder action", "item", item.ID, "action", act)
}

func (b *Bot) userMessage(err error) string {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "Tugas tidak ditemukan. Mungkin sudah dihapus dari Brone."
	case errors.Is(err, app.ErrNotActive):
		return "Tugas ini sudah tidak aktif."
	case errors.Is(err, app.ErrTooCloseToDeadline):
		return "Tenggatnya sudah terlalu dekat untuk ditunda."
	}
	b.log.Error("interaction failed", "error", err)
	return "Terjadi kesalahan. Coba lagi sebentar lagi."
}
