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
	Tasks       *app.Tasks
	Health      *app.Health
	Syncer      SyncRunner
	Settings    *app.SettingsService
	Brief       *app.Brief
	Binding     *app.BindingService
	Connector   *app.Connector
	Submissions *app.SubmissionLinker
	SetupCode   string
	Clock       clock.Clock
	Location    *time.Location
	Version     string
	Logger      *slog.Logger
}

type Bot struct {
	cfg     Config
	deps    Deps
	log     *slog.Logger
	session *discordgo.Session

	ctx       context.Context
	ready     chan error
	readyOnce sync.Once

	mu         sync.Mutex
	appID      string
	registered map[string]bool
}

var ErrNotSetUp = errors.New("discord: heed is not set up yet")

const invitePermissions = 19456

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
	b := &Bot{cfg: cfg, deps: deps, log: log, session: s, ready: make(chan error, 1), registered: map[string]bool{}}
	s.AddHandler(b.onReady)
	s.AddHandler(b.onGuildCreate)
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
	b.mu.Lock()
	b.appID = r.User.ID
	if r.Application != nil && r.Application.ID != "" {
		b.appID = r.Application.ID
	}
	b.mu.Unlock()

	var err error
	if b.cfg.GuildID != "" {
		err = b.register(b.cfg.GuildID)
	}
	if err == nil {
		b.log.Info("discord ready", "user", r.User.Username, "servers", len(r.Guilds), "invite", b.InviteURL())
	}
	b.readyOnce.Do(func() { b.ready <- err })
}

func (b *Bot) onGuildCreate(_ *discordgo.Session, g *discordgo.GuildCreate) {
	if b.cfg.GuildID != "" && g.ID != b.cfg.GuildID {
		return
	}
	if err := b.register(g.ID); err != nil {
		b.log.Error("command registration failed", "server", g.Name, "error", err)
		return
	}
	b.log.Info("commands registered", "server", g.Name)
}

func (b *Bot) register(guildID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.registered[guildID] {
		return nil
	}
	if _, err := b.session.ApplicationCommandBulkOverwrite(b.appID, guildID, commands()); err != nil {
		return fmt.Errorf("discord: register commands: %w", err)
	}
	b.registered[guildID] = true
	return nil
}

func (b *Bot) InviteURL() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return fmt.Sprintf("https://discord.com/oauth2/authorize?client_id=%s&scope=bot%%20applications.commands&permissions=%d", b.appID, invitePermissions)
}

func (b *Bot) Notify(ctx context.Context, d reminder.Decision) error {
	card := present.ReminderCard(d)
	return b.send(ctx, card, b.mentionOwner(ctx), buttons(card.ItemID), 0)
}

func (b *Bot) SendBrief(ctx context.Context, c app.BriefContent) error {
	return b.send(ctx, present.BriefCard(c, b.deps.Clock.Now(), b.deps.Location), false, nil, 0)
}

func (b *Bot) NotifyChanges(ctx context.Context, src domain.Source, c app.SyncChanges) error {
	return b.send(ctx, present.ChangesCard(src, c), false, nil, discordgo.MessageFlagsSuppressNotifications)
}

func (b *Bot) SyncFailing(ctx context.Context, src domain.Source, failures int, cause error) error {
	return b.send(ctx, present.SyncFailingCard(src, failures, cause), true, nil, 0)
}

func (b *Bot) SyncRecovered(ctx context.Context, src domain.Source, failures int) error {
	return b.send(ctx, present.SyncRecoveredCard(src, failures), false, nil, 0)
}

func (b *Bot) send(ctx context.Context, card present.Card, mention bool, components []discordgo.MessageComponent, flags discordgo.MessageFlags) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	binding := b.deps.Binding.Current()
	if !binding.Bound() {
		return ErrNotSetUp
	}
	msg := &discordgo.MessageSend{
		Embeds:          []*discordgo.MessageEmbed{cardEmbed(card)},
		Components:      components,
		AllowedMentions: &discordgo.MessageAllowedMentions{},
		Flags:           flags,
	}
	if mention {
		msg.Content = "<@" + binding.OwnerID + ">"
		msg.AllowedMentions.Users = []string{binding.OwnerID}
	}
	if _, err := b.session.ChannelMessageSendComplex(binding.ChannelID, msg, discordgo.WithContext(ctx)); err != nil {
		return fmt.Errorf("discord: send message: %w", err)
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
	if card.Footer != "" {
		embed.Footer = &discordgo.MessageEmbedFooter{Text: card.Footer}
	}
	if !card.Timestamp.IsZero() {
		embed.Timestamp = card.Timestamp.UTC().Format(time.RFC3339)
	}
	return embed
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

	if i.Type == discordgo.InteractionApplicationCommand && i.ApplicationCommandData().Name == "setup" {
		b.cmdSetup(ctx, i)
		return
	}
	binding := b.deps.Binding.Current()
	switch {
	case !binding.Bound():
		b.replyText(i, present.NotSetUp)
		return
	case !Authorized(binding, i.ChannelID, userID(i)):
		b.replyText(i, "🔒 Heed only responds to its owner in its own channel.")
		return
	}
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		b.handleCommand(ctx, i)
	case discordgo.InteractionMessageComponent:
		b.handleComponent(ctx, i)
	case discordgo.InteractionModalSubmit:
		b.handleModal(i)
	}
}

func (b *Bot) respond(i *discordgo.InteractionCreate, resp *discordgo.InteractionResponse) {
	if err := b.session.InteractionRespond(i.Interaction, resp); err != nil {
		b.log.Warn("interaction response failed", "error", err)
	}
}

func (b *Bot) replyText(i *discordgo.InteractionCreate, content string) {
	b.respond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: content, Flags: discordgo.MessageFlagsEphemeral},
	})
}

func (b *Bot) replyCard(i *discordgo.InteractionCreate, card present.Card) {
	b.respond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds: []*discordgo.MessageEmbed{cardEmbed(card)},
			Flags:  discordgo.MessageFlagsEphemeral,
		},
	})
}

func (b *Bot) replyError(i *discordgo.InteractionCreate, err error) {
	b.replyText(i, "❌ "+b.userMessage(err))
}

func (b *Bot) handleComponent(ctx context.Context, i *discordgo.InteractionCreate) {
	id, act, err := parseCustomID(i.MessageComponentData().CustomID)
	if err != nil {
		b.replyText(i, "❌ This button is no longer recognized.")
		return
	}

	var item domain.Item
	switch act {
	case actionDone:
		item, err = b.deps.Tasks.Complete(ctx, id)
	case actionDismiss:
		item, err = b.deps.Tasks.Dismiss(ctx, id)
	default:
		d, _ := act.snoozeFor()
		item, err = b.deps.Tasks.Snooze(ctx, id, d)
	}
	if err != nil {
		b.replyError(i, err)
		return
	}
	note := present.ActionNote(act == actionDone, act == actionDismiss, item.SnoozedUntil, b.deps.Location)

	var embeds []*discordgo.MessageEmbed
	if i.Message != nil {
		embeds = i.Message.Embeds
	}
	if len(embeds) > 0 {
		embeds[0].Footer = &discordgo.MessageEmbedFooter{Text: note}
		embeds[0].Color = levelColor(present.LevelMuted)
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
		return "Task not found. It may have been removed from Brone."
	case errors.Is(err, app.ErrNotActive):
		return "This task is no longer active."
	case errors.Is(err, app.ErrTooCloseToDeadline):
		return "The deadline is too close to snooze."
	}
	var invalid *app.InvalidSettingError
	if errors.As(err, &invalid) {
		return "That value is not valid. " + present.SettingExample(invalid.Key)
	}
	b.log.Error("interaction failed", "error", err)
	return "Something went wrong. Please try again in a moment."
}
