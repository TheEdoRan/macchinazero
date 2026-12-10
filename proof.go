package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"strconv"
	"strings"
)

func token() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("system randomness unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func digest(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// Domain-separate tickets by purpose and owner. Anonymous passes deliberately
// have no owner. No challenge state is allocated until a proof succeeds.
func (s *store) sign(kind, owner, payload string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(kind + "\x00" + owner + "\x00" + payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (s *store) issue(kind, owner string, now int64) string {
	data := num(now) + "." + token()
	return data + "." + s.sign(kind, owner, data)
}
func (s *store) check(raw, kind, owner string, now, lifetime int64) (int64, bool) {
	timestamp, rest, ok := strings.Cut(raw, ".")
	nonce, mac, ok2 := strings.Cut(rest, ".")
	stamp, err := strconv.ParseInt(timestamp, 10, 64)
	if !ok || !ok2 || err != nil || len(nonce) != 43 || stamp > now || stamp < now-lifetime {
		return 0, false
	}
	return stamp, hmac.Equal([]byte(mac), []byte(s.sign(kind, owner, timestamp+"."+nonce)))
}

type challenge struct {
	Ticket, Seed string
	Bits, Rounds int
}

// Increase sequential work, not the peak size of the worker's two tables.
// Only a burst on this network can make the next signup more expensive.
// The registration script enforces the same threshold at commit time.
func roundsFor(kind string, joins int) int {
	if kind != "join" {
		return 6
	}
	if joins >= 3 {
		return 192
	}
	return 96
}

func (s *store) challenge(kind, owner string, now int64) challenge {
	return s.puzzle(kind, owner, now, roundsFor(kind, 0))
}

func (s *store) puzzle(kind, owner string, now int64, rounds int) challenge {
	level := strconv.Itoa(rounds)
	ticket := level + "." + s.issue(kind+"-"+level, owner, now)
	return challenge{ticket, digest(ticket), 16, rounds}
}

// The worker solves a small generalized birthday problem (k=3). Each leaf
// contributes four b-bit words from SHA-256. Pairs cancel the first word,
// pairs of pairs cancel the second and the full tree must XOR to zero.
// The reference solver builds collision tables. A verifier hashes eight
// distinct indexed leaves per round and never allocates those tables.
func validRound(seed [32]byte, proof []byte, bits int) bool {
	var block [40]byte
	copy(block[:], seed[:])
	copy(block[32:], proof[:4])
	var values [8]uint64
	var indices [8]uint32
	mask := uint64(1<<bits) - 1
	for i := range indices {
		b := proof[4+i*4 : 8+i*4]
		idx := binary.BigEndian.Uint32(b)
		if idx >= 1<<(bits+1) {
			return false
		}
		for _, previous := range indices[:i] {
			if idx == previous {
				return false
			}
		}
		indices[i] = idx
		copy(block[36:], b)
		hash := sha256.Sum256(block[:])
		values[i] = binary.BigEndian.Uint64(hash[:8])
	}
	for width := 1; width < 8; width *= 2 {
		for j := 0; j < 8; j += width * 2 {
			if indices[j] >= indices[j+width] {
				return false
			}
			v := values[j] ^ values[j+width]
			if v&mask != 0 {
				return false
			}
			values[j] = v >> bits
		}
	}
	return values[0]&mask == 0
}

func (s *store) verify(ticket, solution, kind, owner string, now int64) (int64, error) {
	level, signed, _ := strings.Cut(ticket, ".")
	rounds, err := strconv.Atoi(level)
	stamp, ok := s.check(signed, kind+"-"+level, owner, now, 900)
	if !ok || err != nil || rounds < roundsFor(kind, 0) || rounds > 384 {
		return 0, bad("Challenge expired. Reload and try again.")
	}
	data, err := hex.DecodeString(solution)
	if err != nil || len(data) != 36*rounds {
		return 0, bad("Invalid proof of work.")
	}
	seed := sha256.Sum256([]byte(ticket))
	for len(data) > 0 {
		if !validRound(seed, data[:36], 16) {
			return 0, bad("Invalid proof of work.")
		}
		seed = sha256.Sum256(append(seed[:], data[:36]...))
		data = data[36:]
	}
	return stamp, nil
}
