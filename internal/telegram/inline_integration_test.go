package telegram

import (
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/go-telegram/bot/models"
	"github.com/gotd/td/tg"
	"github.com/sleroq/zefxi/internal/bridge"
	"github.com/sleroq/zefxi/internal/store"
)

func TestInlineBotResultForwardedFromEitherTelegramFeed(t *testing.T) {
	ctx := t.Context()
	c, _ := testClient(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected Telegram API request: %s", r.URL.Path)
	})
	c.chatID = -1000000000042
	c.botCatchupUntil.Store(1)

	db, err := store.Open(filepath.Join(t.TempDir(), "bridge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	dc := &inlineResultDiscord{}
	c.handler = bridge.New(db, c, dc)
	d := tg.NewUpdateDispatcher()
	c.registerUserUpdates(d, nil, nil, c.handler)

	const result = "/whois"
	c.update(ctx, c.bot, &models.Update{Message: &models.Message{
		ID: 1, Date: 2, Chat: models.Chat{ID: c.chatID},
		From: &models.User{ID: 7, FirstName: "Ada"}, ViaBot: &models.User{ID: 9, IsBot: true}, Text: result,
	}})
	if len(dc.messages) != 1 {
		t.Fatalf("Bot API inline result not forwarded: %+v", dc.messages)
	}

	// The same result can arrive on MTProto. Also exercise an outgoing result
	// only seen by the user session, with text that looks like a bridge command.
	for _, id := range []int{1, 2} {
		m := &tg.Message{
			ID: id, Out: true, PeerID: &tg.PeerChannel{ChannelID: 42},
			FromID: &tg.PeerUser{UserID: 7}, Message: result,
		}
		m.SetViaBotID(9)
		if err := d.Handle(ctx, &tg.Updates{
			Users:   []tg.UserClass{&tg.User{ID: 7, FirstName: "Ada", Self: true}, &tg.User{ID: 9, Bot: true}},
			Updates: []tg.UpdateClass{&tg.UpdateNewChannelMessage{Message: m}},
		}); err != nil {
			t.Fatal(err)
		}
		if len(dc.messages) != id {
			t.Fatalf("after MTProto message %d, Discord messages: %+v", id, dc.messages)
		}
	}
	for _, m := range dc.messages {
		if m.Author.ID != "7" || m.Author.Name != "Ada" || m.Text != result {
			t.Fatalf("unexpected Discord message: %+v", m)
		}
	}
}

type inlineResultDiscord struct {
	bridge.DiscordClient
	messages []bridge.OutboundMessage
}

func (d *inlineResultDiscord) Send(_ context.Context, msg bridge.OutboundMessage) ([]string, error) {
	d.messages = append(d.messages, msg)
	return []string{strconv.Itoa(len(d.messages))}, nil
}
