package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

// Limit allows Max failures per key within Window.
type Limit struct {
	Max    int
	Window time.Duration
}

// throttle counts failed password checks under three keys at once:
// (IP, name), IP and name. The pair stops guessing one account from one
// place without locking out an office behind one NAT; the per-IP cap stops
// spraying many names; the per-name cap stops one account being guessed
// from many IPs. Names are kept only as hashes.
type throttle struct {
	mu         sync.Mutex
	maxTracked int
	ipName     window
	ip         window
	name       window
}

type window struct {
	Limit
	hits map[string][]time.Time
}

func newThrottle(cfg LoginConfig) *throttle {
	w := func(l Limit) window { return window{Limit: l, hits: map[string][]time.Time{}} }
	return &throttle{maxTracked: cfg.MaxTracked, ipName: w(cfg.PerIPName), ip: w(cfg.PerIP), name: w(cfg.PerName)}
}

// nameKey is the throttle's key for a login name: never the name itself, so
// a password pasted into the name field is not kept in memory as is.
func nameKey(name string) string {
	h := sha256.Sum256([]byte(name))
	return hex.EncodeToString(h[:12])
}

func (t *throttle) keys(ip, name string) [3]string {
	n := nameKey(name)
	return [3]string{ip + "\x00" + n, ip, n}
}

func (t *throttle) windows() [3]*window { return [3]*window{&t.ipName, &t.ip, &t.name} }

// reserve checks every limit and, when none is reached, records a
// provisional failure under all three keys. It returns false, recording
// nothing, when any key is at its limit.
func (t *throttle) reserve(ip, name string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	keys, ws := t.keys(ip, name), t.windows()
	for i, w := range ws {
		if len(w.prune(keys[i], now)) >= w.Max {
			return false
		}
	}
	for i, w := range ws {
		w.add(keys[i], now, t.maxTracked)
	}
	return true
}

// release removes the provisional failure recorded at at under all three keys.
func (t *throttle) release(ip, name string, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	keys := t.keys(ip, name)
	for i, w := range t.windows() {
		w.remove(keys[i], at)
	}
}

// add records a failure. When the table is full of keys with live failures
// it records nothing: the argon2 slots still bound the CPU an attacker gets.
func (w *window) add(key string, now time.Time, maxTracked int) {
	list := w.hits[key]
	if list == nil && len(w.hits) >= maxTracked {
		for k := range w.hits {
			w.prune(k, now)
		}
		if len(w.hits) >= maxTracked {
			return
		}
	}
	w.hits[key] = append(list, now)
}

func (w *window) remove(key string, at time.Time) {
	list := w.hits[key]
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Equal(at) {
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(w.hits, key)
	} else {
		w.hits[key] = list
	}
}

// prune drops failures older than the window; the caller holds the lock.
func (w *window) prune(key string, now time.Time) []time.Time {
	list := w.hits[key]
	i := 0
	for i < len(list) && now.Sub(list[i]) >= w.Window {
		i++
	}
	list = list[i:]
	if len(list) == 0 {
		delete(w.hits, key)
		return nil
	}
	w.hits[key] = list
	return list
}
