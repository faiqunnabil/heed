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

type SyncRunner interface {
	Run(ctx context.Context) (app.SyncReport, error)
}

type Deps struct {
	Tasks    *app.Tasks
	Health   *app.Health
	Syncer   SyncRunner
	Settings *app.SettingsService
	Brief    *app.Brief
	Clock    clock.Clock
	Location *time.Location
	Version  string
	Logger   *slog.Logger
}

type Bot struct {
	cfg     Config
	deps    Deps
	log     *slog.Logger
	session *discordgo.Session

	ctx       context.Context
	ready     chan error
	readyOnce sync.Once
}

var (
	_ ports.Notifier     = (*Bot)(nil)
	_ ports.Alerter      = (*Bot)(nil)
	_ app.BriefSender    = (*Bot)(nil)
	_ app.ChangeNotifier = (*Bot)(nil)
)

const interactionTimeout = 2500 * time.Millisecond

func New(cfg Config, deps Deps) (*Bot, error) {
	s, err := discordgo.New("Bot " + cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("discord: %w", err)
	}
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

func (b *Bot) Notify(ctx context.Context, d reminder.Decision) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	card := present.ReminderCard(d, b.deps.Location)
	embed := cardEmbed(card)
	embed.Timestamp = d.At.UTC().Format(time.RFC3339)

	msg := &discordgo.MessageSend{
		Embeds:          []*discordgo.MessageEmbed{embed},
		Components:      buttons(card.ItemID),
		AllowedMentions: &discordgo.MessageAllowedMentions{},
	}
	if b.cfg.OwnerID != "" && b.mentionOwner(ctx) {
		msg.Content = "<@" + b.cfg.OwnerID + ">"
		msg.AllowedMentions.Users = []string{b.cfg.OwnerID}
	}
	if _, err := b.session.ChannelMessageSendComplex(b.cfg.ChannelID, msg, discordgo.WithContext(ctx)); err != nil {
		return fmt.Errorf("discord: send reminder: %w", err)
	}
	return nil
}

func (b *Bot) mentionOwner(ctx context.Context) bool {
	if b.deps.Settings == nil {
		return true
	}
	st, err := b.deps.Settings.Current(ctx)
	if err != nil {
		b.log.Warn("loading settings failed, mentioning owner", "error", err)
		return true
	}
	return st.Mention
}

func (b *Bot) SendBrief(ctx context.Context, c app.BriefContent) error {
	card := present.BriefCard(c, b.deps.Clock.Now(), b.deps.Location)
	return b.sendCard(ctx, card, 0)
}

func (b *Bot) NotifyChanges(ctx context.Context, src domain.Source, c app.SyncChanges) error {
	card := present.ChangesCard(src, c, b.deps.Clock.Now(), b.deps.Location)
	return b.sendCard(ctx, card, discordgo.MessageFlagsSuppressNotifications)
}

func (b *Bot) sendCard(ctx context.Context, card present.Card, flags discordgo.MessageFlags) error {
	msg := &discordgo.MessageSend{
		Embeds:          []*discordgo.MessageEmbed{cardEmbed(card)},
		AllowedMentions: &discordgo.MessageAllowedMentions{},
		Flags:           flags,
	}
	if _, err := b.session.ChannelMessageSendComplex(b.cfg.ChannelID, msg, discordgo.WithContext(ctx)); err != nil {
		return fmt.Errorf("discord: send message: %w", err)
	}
	return nil
}

func cardEmbed(card present.Card) *discordgo.MessageEmbed {
	embed := &discordgo.MessageEmbed{
		Title:       card.Title,
		Description: card.Description,
		Color:       levelColor(card.Level),
	}
	if strings.HasPrefix(card.URL, "https://") {
		embed.URL = card.URL
	}
	for _, f := range card.Fields {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{Name: f.Name, Value: f.Value, Inline: f.Inline})
	}
	return embed
}

func (b *Bot) SyncFailing(ctx context.Context, src domain.Source, failures int, cause error) error {
	return b.sendAlert(ctx, present.SyncFailingAlert(src, failures, cause))
}

func (b *Bot) SyncRecovered(ctx context.Context, src domain.Source, failures int) error {
	return b.sendAlert(ctx, present.SyncRecoveredAlert(src, failures))
}

func (b *Bot) sendAlert(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	msg := &discordgo.MessageSend{
		Content:         text,
		AllowedMentions: &discordgo.MessageAllowedMentions{},
	}
	if b.cfg.OwnerID != "" {
		msg.Content = "<@" + b.cfg.OwnerID + "> " + text
		msg.AllowedMentions.Users = []string{b.cfg.OwnerID}
	}
	if _, err := b.session.ChannelMessageSendComplex(b.cfg.ChannelID, msg, discordgo.WithContext(ctx)); err != nil {
		return fmt.Errorf("discord: send alert: %w", err)
	}
	return nil
}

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
			Embeds: embeds,
			// An explicit empty slice is required for Discord to remove the buttons.
			Components: []discordgo.MessageComponent{},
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
	var invalid *app.InvalidSettingError
	if errors.As(err, &invalid) {
		return "Nilai tidak valid. " + present.SettingExample(invalid.Key)
	}
	b.log.Error("interaction failed", "error", err)
	return "Terjadi kesalahan. Coba lagi sebentar lagi."
}
