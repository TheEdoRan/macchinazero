package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"
)

func TestTelegramRecovery(t *testing.T) {
	db := testStore(t)
	key := founder(t, db, "alice")
	a, err := newApp(db, "https://example.test")
	must(t, err)
	// The test only talks to this loopback stand-in. It has no bot token.
	replies := make(chan string, 10)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sendMessage" {
			t.Errorf("unexpected Telegram endpoint %s", r.URL.Path)
		}
		var message struct {
			Text string
			Chat int64 `json:"chat_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil || message.Chat != 123456789 {
			t.Error("unexpected Telegram recipient")
		}
		replies <- message.Text
		fmt.Fprint(w, `{"ok":true,"result":{}}`)
	}))
	defer fake.Close()
	a.bot = &telegram{endpoint: fake.URL + "/", client: *fake.Client()}
	a.bot.name.Store("mz_test_bot")
	now := time.Now().Unix()
	var update telegramUpdate
	update.Message.Chat.ID = 123456789
	update.Message.From.ID = 123456789
	update.Message.Date = now
	deliver := func(text string) {
		t.Helper()
		update.Message.Text = text
		must(t, a.handleTelegram(context.Background(), update))
	}
	getCode := func() string {
		t.Helper()
		select {
		case message := <-replies:
			code := regexp.MustCompile(`[A-Za-z0-9_-]{22}|[0-9]{8}`).FindString(message)
			if code == "" {
				t.Fatal("no code in private reply")
			}
			return code
		default:
			t.Fatal("expected a bot reply")
			return ""
		}
	}

	w := httptest.NewRecorder()
	q := &request{app: a, w: w, Now: now, r: httptest.NewRequest("POST", "https://example.test/telegram/confirm", nil)}
	must(t, q.login("alice", key))
	sid := w.Result().Cookies()[0].Value
	must(t, q.telegramAction("/telegram/link", nil))
	match := regexp.MustCompile(`https://t.me/mz_test_bot\?start=([a-zA-Z0-9_-]{43})`).FindStringSubmatch(w.Body.String())
	if len(match) != 2 {
		t.Fatal("private start URL missing")
	}
	start := "/start " + match[1]
	update.Message.Chat.Type = "group"
	deliver(start)
	update.Message.Chat.Type = "private"
	update.Message.From.Bot = true
	deliver(start)
	if len(replies) != 0 {
		t.Fatal("bot or group used a private invitation")
	}
	update.Message.From.Bot = false
	deliver(start)
	pair := getCode()
	confirm := url.Values{"key": {key}, "code": {pair}}
	other := *q
	other.CSRF = token()
	refused(t, other.telegramAction("/telegram/confirm", confirm))
	must(t, q.telegramAction("/telegram/confirm", confirm))
	refused(t, q.telegramAction("/telegram/confirm", confirm))
	u, err := db.lookup("alice")
	must(t, err)
	if !u.Linked {
		t.Fatal("Telegram was not linked")
	}
	record, err := redis.String(db.do("HGET", db.prefix+"u:alice", "telegram"))
	must(t, err)
	if record == "123456789" {
		t.Fatal("raw chat ID persisted")
	}

	guest := &request{app: a, w: httptest.NewRecorder(), Now: now}
	reset := func(code string) error {
		return guest.telegramAction("/recover", url.Values{"name": {"alice"}, "code": {code}})
	}
	deliver("/recover")
	code := getCode()
	ttl, err := redis.Int(db.do("TTL", db.prefix+"tg:recover:alice"))
	must(t, err)
	if ttl < 295 || ttl > 300 {
		t.Fatal("wrong code lifetime")
	}
	deliver("/recover")
	if len(replies) != 0 {
		t.Fatal("rate limit failed")
	}
	if len(code) != 22 {
		t.Fatal("expected a high-entropy recovery code")
	}
	for i := 0; i < 20; i++ {
		refused(t, reset(token()[:22]))
	}
	must(t, reset(code))
	guest.User = nil
	refused(t, reset(code))
	clearCooldown := func() {
		_, err := db.do("DEL", db.prefix+"tg:cool:"+record)
		must(t, err)
	}
	clearCooldown()
	deliver("/start recover")
	guest.w = httptest.NewRecorder()
	code = getCode()
	must(t, reset(code))
	old, err := db.session(sid)
	must(t, err)
	if old != nil || guest.User.accepts(key) {
		t.Fatal("old session or key survived recovery")
	}
	newKey := regexp.MustCompile(`mz_[A-Za-z0-9_-]{43}`).FindString(guest.w.(*httptest.ResponseRecorder).Body.String())
	if newKey == "" || !guest.User.accepts(newKey) {
		t.Fatal("replacement key was not displayed")
	}
	guest.User = nil
	refused(t, reset(code))
	clearCooldown()
	deliver("/recover")
	code = getCode()
	q.User, err = db.lookup("alice")
	must(t, err)
	must(t, q.telegramAction("/telegram/unlink", url.Values{"key": {newKey}}))
	refused(t, reset(code))
	deliver("/recover")
	if !strings.Contains(<-replies, "No matching") {
		t.Fatal("disconnected chat still received OTP")
	}
}
