package main

import (
	"bytes"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gomodule/redigo/redis"
)

func TestSignupPressure(t *testing.T) {
	s := testStore(t)
	now := time.Now().Unix()
	for count, want := range map[int]int{0: 96, 63: 96, 64: 192, 255: 192, 256: 384} {
		if roundsFor("join", count) != want || roundsFor("visit", count) != 6 {
			t.Fatalf("wrong difficulty after %d registrations", count)
		}
	}
	_, err := s.do("SET", s.prefix+"joins:"+num(now/3600), 256)
	must(t, err)
	a, err := newApp(s, "https://example.test")
	must(t, err)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", a.origin+"/join", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "data-rounds=\"384\"") {
		t.Fatal("heavy signup traffic should raise the puzzle cost and keep signup open")
	}
	ch := s.puzzle("join", "guest", now, 384)
	_, err = s.verify("96"+ch.Ticket[3:], "", "join", "guest", now)
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatal("difficulty was not authenticated")
	}
	for i, delta := range []int64{0, 0, 1, 3600, 86399, 86400} {
		name := "member" + num(int64(i))
		_, err = s.run(accounts, "register", now+delta, name, digest(token()), token(), num(delta/3600), "shared")
		must(t, err)
		want := int64(42)
		if i == 3 || i == 4 {
			want = 0
		}
		balance(t, s, name, want)
	}
	gifts, err := redis.Int(s.do("GET", s.prefix+"welcome:count"))
	must(t, err)
	if gifts != 4 {
		t.Fatal("incorrect number of gifts", gifts)
	}
	for _, name := range []string{"ADMIN", "Mo_derator", "staff", "support", "Macchina_Zero"} {
		if !reservedUsername(name) {
			t.Error("unreserved official name", name)
		}
	}
	if reservedUsername("modena") {
		t.Error("reserved a normal name")
	}
}

func TestBoundedSessions(t *testing.T) {
	s := testStore(t)
	founder(t, s, "reader")
	u, err := s.lookup("reader")
	must(t, err)
	a, err := newApp(s, "https://example.test")
	must(t, err)
	const n = 32
	var wg sync.WaitGroup
	ids := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			q := &request{app: a, w: w}
			if err := q.startSession(u); err != nil {
				t.Error(err)
				return
			}
			ids <- w.Result().Cookies()[0].Value
		}()
	}
	wg.Wait()
	close(ids)
	alive := 0
	var sid string
	for id := range ids {
		got, err := s.session(id)
		must(t, err)
		if got != nil {
			alive++
			sid = id
		}
	}
	if alive != 8 {
		t.Fatalf("%d valid sessions after concurrent logins", alive)
	}
	_, err = s.run(sessions, "logout", "reader", digest(sid))
	must(t, err)
	got, err := s.session(sid)
	must(t, err)
	count, err := redis.Int(s.do("ZCARD", s.prefix+"sessions:reader"))
	must(t, err)
	if got != nil || count != 7 {
		t.Fatal("logout did not remove both records")
	}
	_, err = s.run(accounts, "rotate", time.Now().Unix(), "reader", u.keyHash, digest(token()))
	must(t, err)
	q := &request{app: a, w: httptest.NewRecorder()}
	refused(t, q.startSession(u))
}

func TestDeferredScores(t *testing.T) {
	s := testStore(t)
	now := time.Now().Unix()
	founder(t, s, "writer")
	founder(t, s, "voter")
	post := &item{content: content{Title: "Voting"}}
	_, err := s.insert(post, "writer", "", "", now)
	must(t, err)
	check := func(public, private int) {
		t.Helper()
		for who, want := range map[string]int{"": public, "writer": public, "voter": private} {
			it, err := s.get(post.ID, who)
			must(t, err)
			if it.Score != want || !it.Mod {
				t.Fatalf("viewer %q score %d, want %d, moderator %t", who, it.Score, want, it.Mod)
			}
		}
		rank, err := redis.Float64(s.do("ZSCORE", s.prefix+"top", post.ID))
		must(t, err)
		if (public == 0 && rank != float64(now)) || (public < 0 && rank >= float64(now)) {
			t.Fatalf("public score %d, rank %v", public, rank)
		}
	}
	for i, op := range []string{"up", "down", "up", "down"} {
		at := now + int64(i)*180
		// Expire the same-direction cooldown without sleeping through it.
		_, err = s.do("DEL", s.prefix+"undo:1:voter:"+op)
		must(t, err)
		_, err = s.run(votes, op, at, "voter", post.ID, 3)
		must(t, err)
		want := 1
		if op == "down" {
			want = -1
		}
		check(0, want)
		_, err = s.run(votes, "settle", at+59)
		must(t, err)
		check(0, want)
		if i == 3 {
			_, err = s.run(votes, "settle", at+60)
			must(t, err)
			check(-1, -1)
			_, err = s.run(votes, "undo", at+59, "voter", post.ID)
			refused(t, err)
			balance(t, s, "voter", 4093)
			break
		}
		_, err = s.run(votes, "undo", at+59, "voter", post.ID)
		must(t, err)
		check(0, 0)
		balance(t, s, "voter", 4096)
		_, err = s.run(votes, op, at+60, "voter", post.ID, 3)
		refused(t, err)
	}
	balance(t, s, "writer", 4092)
	// An older binary already counted this upvote before queuing payment.
	_, err = s.do("HSET", s.prefix+"i:1:votes", "legacy", "up:"+num(now)+":2")
	must(t, err)
	_, err = s.do("ZADD", s.prefix+"due", now+60, "1:legacy")
	must(t, err)
	_, err = s.run(votes, "settle", now+601)
	must(t, err)
	check(-1, -1)
	balance(t, s, "writer", 4093)
}

func TestSharedAddress(t *testing.T) {
	a, err := newApp(testStore(t), "https://example.test")
	must(t, err)
	now := time.Now().Unix()
	ip := net.ParseIP("192.0.2.1")
	source := a.sourceID(ip, now)
	for i := 0; i < 200; i++ {
		for _, path := range []string{"/reading", "/replies/read", "/visit"} {
			if !a.allow(source, httptest.NewRequest("POST", path, nil), now) {
				t.Fatal("shared reader blocked")
			}
		}
	}
	if a.allow(source, httptest.NewRequest("POST", "/reading", nil), now) {
		t.Fatal("no background limit")
	}
	for i := 0; i < 46; i++ {
		if a.allow(source, httptest.NewRequest("POST", "/vote", nil), now) != (i < 45) {
			t.Fatal("wrong foreground budget", i)
		}
	}
	for i := 0; i < 61; i++ {
		if a.allowReader("reader", now) != (i < 60) {
			t.Fatal("wrong reader budget", i)
		}
	}
	if a.sourceID(ip, now+86400) == source || a.sourceID(net.ParseIP("2001:db8::1"), now) != a.sourceID(net.ParseIP("2001:db8::2"), now) {
		t.Fatal("incorrect source rotation or IPv6 grouping")
	}
	_, err = a.do("SET", a.prefix+"blocked:"+source, 1, "EX", 60)
	must(t, err)
	r := httptest.NewRequest("GET", a.origin+"/login", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 429 {
		t.Fatal("temporary block ignored")
	}
}

type slowWriter struct {
	*httptest.ResponseRecorder
	started chan<- struct{}
	resume  <-chan struct{}
}

func (w slowWriter) Write(b []byte) (int, error) {
	w.started <- struct{}{}
	<-w.resume
	return len(b), nil
}

func TestBusyDiscussion(t *testing.T) {
	s := testStore(t)
	founder(t, s, "author")
	now := time.Now().Unix()
	post := &item{content: content{Title: "Busy discussion"}}
	_, err := s.insert(post, "author", "", "", now)
	must(t, err)
	text := strings.Repeat("https://e.test/a \n", 220) + "<script>"
	for i := 0; i < 100; i++ {
		_, err = s.insert(&item{Root: post.ID, Parent: post.ID, content: content{Text: text}}, "author", "", "", now)
		must(t, err)
	}
	a, err := newApp(s, "https://example.test")
	must(t, err)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", a.origin+path, nil))
		return w
	}
	start := time.Now()
	w := get("/item/1")
	t.Logf("cold render %d bytes in %s", w.Body.Len(), time.Since(start))
	if w.Code != 200 || w.Body.Len() < 256<<10 || a.cache.size != w.Body.Len() || !bytes.Equal(get("/item/1").Body.Bytes(), w.Body.Bytes()) {
		t.Fatal("large guest discussion was not cached")
	}
	if bytes.Count(w.Body.Bytes(), []byte("ugc nofollow")) != 1600 || bytes.Count(w.Body.Bytes(), []byte("&lt;script&gt;")) != 100 {
		t.Fatal("excess links or unsafe output")
	}
	started := make(chan struct{}, cap(a.threads))
	resume := make(chan struct{})
	var wg sync.WaitGroup
	defer func() { close(resume); wg.Wait() }()
	for i := 0; i < cap(a.threads); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.ServeHTTP(slowWriter{httptest.NewRecorder(), started, resume}, httptest.NewRequest("GET", a.origin+"/item/1", nil))
		}()
	}
	timeout := time.After(5 * time.Second)
	for i := 0; i < cap(a.threads); i++ {
		select {
		case <-started:
		case <-timeout:
			t.Fatal("writers did not start")
		}
	}
	if get("/item/1").Code != 503 || get("/login").Code != 200 {
		t.Fatal("thread saturation leaked to the rest of the site")
	}
}
