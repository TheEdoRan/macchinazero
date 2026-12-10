package main

import (
	"crypto/sha256"
	"encoding/binary"
	"log"
	"net"
	"net/http"
	"sync"
)

// Fixed tables trade occasional shared limits for bounded memory under
// address churn. No client-supplied identifier can allocate a new bucket.
type admission struct {
	sync.Mutex
	sources [16384]bucket
	readers [16384]counter
}

type counter struct {
	minute int64
	n      int
}

type bucket struct {
	minute                                          int64
	requests, posts, signups, logins, votes, pulses int
}

func slot(id string) int {
	sum := sha256.Sum256([]byte(id))
	return int(binary.BigEndian.Uint16(sum[:])) % 16384
}

// A daily pseudonym lets an operator temporarily block a source from a
// threshold alert. Never log the address, account, URL or request content.
func (a *app) sourceID(ip net.IP, now int64) string {
	address := ip.To4()
	if address == nil {
		address = ip[:8] // Group IPv6 addresses by /64.
	}
	return a.sign("abuse-source", num(now/86400), string(address))[:20]
}

func background(r *http.Request) bool {
	return r.Method == "POST" && (r.URL.Path == "/reading" || r.URL.Path == "/visit" || r.URL.Path == "/replies/read")
}

// Background traffic from a shared address must not use the foreground
// budget. Check both before loading a session or reaching Redis.
func (a *app) allow(source string, r *http.Request, now int64) bool {
	i := slot(source)
	a.limit.Lock()
	b := &a.limit.sources[i]
	if b.minute != now/60 {
		*b = bucket{minute: now / 60}
	}
	allowed, alert := b.count(r)
	a.limit.Unlock()
	if alert != "" {
		log.Printf("abuse threshold=%s source=%s", alert, source)
	}
	return allowed
}

// Emit an alert once at each threshold, even if the client keeps trying.
func (b *bucket) count(r *http.Request) (bool, string) {
	if background(r) {
		b.pulses++
		return threshold(b.pulses, 600, "background")
	}
	b.requests++
	if b.requests > 300 || r.Method != "POST" {
		return threshold(b.requests, 300, "requests")
	}
	b.posts++
	if b.posts > 45 {
		return threshold(b.posts, 45, "posts")
	}
	switch r.URL.Path {
	case "/join":
		b.signups++
		return threshold(b.signups, 4, "signups")
	case "/login":
		b.logins++
		if b.logins == 12 {
			return true, "logins"
		}
	case "/vote":
		b.votes++
		if b.votes == 30 {
			return true, "votes"
		}
	}
	return true, ""
}

func threshold(n, limit int, reason string) (bool, string) {
	if n == limit+1 {
		return false, reason
	}
	return n <= limit, ""
}

// Count only authenticated, CSRF-checked signals against a reader.
func (a *app) allowReader(name string, now int64) bool {
	i := slot(a.sign("reader", name, ""))
	a.limit.Lock()
	defer a.limit.Unlock()
	c := &a.limit.readers[i]
	if c.minute != now/60 {
		*c = counter{minute: now / 60}
	}
	c.n++
	return c.n <= 60
}
