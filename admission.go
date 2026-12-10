package main

import (
	"log"
	"net"
	"net/http"
	"sync"
	"time"
)

// Keep exact identities for one minute. After the cap, new sources
// share an anonymous fallback. Never attribute its traffic to a caller.
const admissionCap = 16384

type admission struct {
	sync.Mutex
	minute   int64
	sources  map[string]*bucket
	overflow bucket
	readers  map[string]int
}

type bucket struct {
	requests, posts, signups, logins, votes, pulses int
}

func (l *admission) reset(minute int64) {
	if l.sources == nil {
		l.sources = make(map[string]*bucket)
		l.readers = make(map[string]int)
	}
	if minute > l.minute {
		l.minute = minute
		clear(l.sources)
		clear(l.readers)
		l.overflow = bucket{}
	}
}

// A daily pseudonym lets an operator temporarily block a source from a
// threshold alert. Never log the address, account, URL or request content.
func (a *app) sourceID(ip net.IP, now int64) string {
	address := ip.To4()
	if address == nil {
		address = ip[:6] // One budget for all subnets in a /48.
	}
	return a.sign("abuse-source", num(now/86400), string(address))[:20]
}

func background(r *http.Request) bool {
	return r.Method == "POST" && (r.URL.Path == "/reading" || r.URL.Path == "/visit" || r.URL.Path == "/replies/read")
}

// Background traffic from a shared address must not use the foreground
// budget. Check both before loading a session or reaching Redis.
func (a *app) allow(source string, r *http.Request, now int64) bool {
	l := &a.limit
	l.Lock()
	l.reset(now / 60)
	b := l.sources[source]
	if b == nil {
		if len(l.sources) < admissionCap {
			b = &bucket{}
			l.sources[source] = b
		} else {
			b = &l.overflow
		}
	}
	allowed, alert := b.count(r)
	l.Unlock()
	if alert != "" && b != &l.overflow {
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
	l := &a.limit
	l.Lock()
	defer l.Unlock()
	l.reset(now / 60)
	if len(l.readers) >= admissionCap && l.readers[name] == 0 {
		return false
	}
	l.readers[name]++
	return l.readers[name] <= 60
}

// Allow short bursts to drain without tying up slots reserved for the
// rest of the site. Bound both the number of waiters and their lifetime.
func (a *app) acquireThread(r *http.Request) bool {
	select {
	case a.threads <- struct{}{}:
		return true
	default:
	}
	select {
	case a.waiters <- struct{}{}:
		defer func() { <-a.waiters }()
	default:
		return false
	}
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case a.threads <- struct{}{}:
		return true
	case <-timer.C:
	case <-r.Context().Done():
	}
	return false
}
