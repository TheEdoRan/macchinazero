package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	recovery   = script("recovery")
	botName    = regexp.MustCompile(`^[a-zA-Z0-9_]{5,32}$`)
	invitation = regexp.MustCompile(`^/start ([A-Za-z0-9_-]{43})$`)
)

// Long polling keeps the bot token off public HTTP endpoints. Only one
// process should poll a given bot. Failure here must not take down the site.
type telegram struct {
	endpoint string
	client   http.Client
	name     atomic.Value
}

func (a *app) BotName() string {
	if a.bot == nil {
		return ""
	}
	name, _ := a.bot.name.Load().(string)
	return name
}

func newTelegram(token string) *telegram {
	return &telegram{endpoint: "https://api.telegram.org/bot" + token + "/",
		client: http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}}
}

func (b *telegram) call(ctx context.Context, method string, params any, dest any) error {
	data, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", b.endpoint+method, bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid Telegram configuration")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	// net/http errors can contain the entire request URL, including the key.
	if err != nil {
		return errors.New("Telegram request failed")
	}
	defer resp.Body.Close()
	var reply struct {
		OK     bool
		Result json.RawMessage
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&reply) != nil || !reply.OK {
		return errors.New("Telegram rejected the request")
	}
	if dest != nil {
		return json.Unmarshal(reply.Result, dest)
	}
	return nil
}

type telegramUpdate struct {
	ID      int64 `json:"update_id"`
	Message struct {
		Text string
		Date int64
		Chat struct {
			ID   int64
			Type string
		}
		From struct {
			ID  int64
			Bot bool `json:"is_bot"`
		}
	}
}

func (a *app) pollTelegram(ctx context.Context) {
	var offset int64
	for ctx.Err() == nil {
		var err error
		if a.BotName() == "" {
			var me struct{ Username string }
			err = a.bot.call(ctx, "getMe", struct{}{}, &me)
			if err == nil && botName.MatchString(me.Username) {
				a.bot.name.Store(me.Username)
			} else {
				err = errors.New("cannot identify bot")
			}
		}
		if err == nil {
			var updates []telegramUpdate
			err = a.bot.call(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": 25, "limit": 20, "allowed_updates": []string{"message"}}, &updates)
			if err == nil && len(updates) > 0 {
				a.telegramBatch(ctx, updates)
				offset = updates[len(updates)-1].ID + 1
			}
		}
		if err != nil && ctx.Err() == nil {
			log.Print("Telegram poll failed. Retrying in 15 seconds.")
			select {
			case <-ctx.Done():
				return
			case <-time.After(15 * time.Second):
			}
		}
	}
}

// Validate in update order. Only accepted requests take a delivery slot.
// Finish the bounded batch before advancing the poll offset.
func (a *app) telegramBatch(ctx context.Context, updates []telegramUpdate) {
	var sends sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, update := range updates {
		if ctx.Err() != nil {
			break
		}
		text, err := a.telegramReply(update)
		if err != nil {
			log.Print("Telegram message could not be processed")
		}
		if text == "" {
			continue
		}
		slots <- struct{}{}
		sends.Go(func() {
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			params := map[string]any{"chat_id": update.Message.Chat.ID, "text": text, "protect_content": true}
			if err := a.bot.call(ctx, "sendMessage", params, nil); err != nil {
				log.Print("Telegram message could not be delivered")
			}
		})
	}
	sends.Wait()
}

func (a *app) telegramReply(update telegramUpdate) (string, error) {
	msg := update.Message
	age := time.Now().Unix() - msg.Date
	if msg.Chat.Type != "private" || msg.From.Bot || msg.From.ID <= 0 || msg.From.ID != msg.Chat.ID || age > 300 || age < -30 {
		return "", nil
	}
	op, secret := "recover", ""
	if match := invitation.FindStringSubmatch(msg.Text); match != nil {
		op, secret = "pair", digest(match[1])
	} else if msg.Text != "/recover" && msg.Text != "/start recover" {
		return "", nil
	}
	// A reset is public, so use a copyable 132-bit secret. There is no
	// username-wide attempt counter an attacker could exhaust. Pairing
	// already requires the original session and the current access key.
	var code string
	if op == "recover" {
		code = token()[:22]
	} else {
		n, err := rand.Int(rand.Reader, big.NewInt(100000000))
		if err != nil {
			return "", err
		}
		code = fmt.Sprintf("%08d", n.Int64())
	}
	chat := a.sign("telegram-chat", "", num(msg.Chat.ID))
	result, err := a.run(recovery, op, chat, a.sign("telegram-code", op, code), secret)
	if err != nil {
		return "", err
	}
	// Never spend an outbound API request on an unknown chat, an
	// invalid invitation or a duplicate during the recovery cooldown.
	if result != "sent" {
		return "", nil
	}
	purpose := "replace your access key"
	if op == "pair" {
		purpose = "link this chat to your account"
	}
	text := "Use " + code + " to " + purpose + " at " + a.origin + ". Expires in five minutes. Never share this code. This bot will never ask for your access key."
	return text, nil
}

func (q *request) telegramAction(path string, f url.Values) error {
	name := q.viewer()
	if path == "/telegram/unlink" && name != "" {
		if !q.User.accepts(strings.TrimSpace(f.Get("key"))) {
			return bad("Incorrect access key.")
		}
		if _, err := q.run(recovery, "unlink", name, q.User.keyHash); err != nil {
			return err
		}
		return q.redirect("/account")
	}
	if q.BotName() == "" {
		return missing()
	}
	code := strings.TrimSpace(f.Get("code"))
	if path == "/recover" && name == "" {
		user := strings.ToLower(strings.TrimSpace(f.Get("name")))
		if !username.MatchString(user) || len(code) != 22 {
			return bad("Invalid username or code.")
		}
		proof := q.sign("telegram-code", "recover", code)
		if _, err := q.run(recovery, "verify", user, proof); err != nil {
			return err
		}
		key := "mz_" + q.sign("recover-key", q.CSRF, user+"."+proof)
		return q.offerKey("recover", user, key, proof)
	}
	if name == "" {
		return missing()
	}
	binding := digest(q.CSRF)
	switch path {
	case "/telegram/link":
		nonce := token()
		if _, err := q.run(recovery, "begin", name, digest(nonce), "", binding); err != nil {
			return err
		}
		return q.render(200, &page{request: q, View: "link", Title: "Link Telegram", Secret: nonce})
	case "/telegram/confirm":
		if !q.User.accepts(strings.TrimSpace(f.Get("key"))) {
			return bad("Incorrect access key.")
		}
		if _, err := q.run(recovery, "confirm", name, q.sign("telegram-code", "pair", code), q.User.keyHash, binding); err != nil {
			return err
		}
		return q.redirect("/account")
	}
	return missing()
}
