package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Sessions issues and verifies stateless session tokens:
//
//	base64url(name|issuedUnix|expiryUnix|fingerprint) "." base64url(HMAC-SHA256)
//
// The fingerprint is bound to the user's password hash, so a new password in
// USERS signs the user out everywhere, and removing the user ends their
// sessions. A session is valid until expiry (TTL after issue or last renewal)
// and never beyond issued+MaxAge. Active users get a renewed token once half
// the TTL has passed, so an idle stolen token dies within the TTL.
type Sessions struct {
	key    []byte
	policy Policy
}

// Policy is the lifetime of a session.
type Policy struct {
	TTL    time.Duration // renewed while active
	MaxAge time.Duration // hard limit since login
}

// Claims are the verified contents of a session token.
type Claims struct {
	Name   string
	Issued time.Time
	Expiry time.Time
	hash   string // the password hash the token was bound to; needed to renew
}

// NewSessions returns Sessions signing with key.
func NewSessions(key []byte, p Policy) (*Sessions, error) {
	if len(key) < 32 {
		return nil, errors.New("session key must be at least 32 bytes")
	}
	if p.TTL <= 0 || p.MaxAge < p.TTL {
		return nil, errors.New("session ttl must be positive and not exceed the max age")
	}
	return &Sessions{key: key, policy: p}, nil
}

func (s *Sessions) mac(domain, data string) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(domain))
	m.Write([]byte{0})
	m.Write([]byte(data))
	return m.Sum(nil)
}

func (s *Sessions) fingerprint(name, hash string) string {
	return hex.EncodeToString(s.mac("fingerprint", name+"\x00"+hash)[:8])
}

func (s *Sessions) encode(name, hash string, issued, expiry time.Time) string {
	payload := name + "|" + strconv.FormatInt(issued.Unix(), 10) + "|" + strconv.FormatInt(expiry.Unix(), 10) + "|" + s.fingerprint(name, hash)
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(payload)) + "." + enc.EncodeToString(s.mac("session/v1", payload))
}

// Issue returns a new token for the user with this password hash, and its expiry.
func (s *Sessions) Issue(name, hash string, now time.Time) (string, time.Time) {
	exp := now.Add(s.policy.TTL)
	return s.encode(name, hash, now, exp), exp
}

// Verify returns the claims if token is authentic, unexpired, within the max
// age, and still bound to the user's current password hash in users.
func (s *Sessions) Verify(token string, users Users, now time.Time) (Claims, bool) {
	enc := base64.RawURLEncoding
	p64, m64, ok := strings.Cut(token, ".")
	if !ok || len(token) > 1024 {
		return Claims{}, false
	}
	payloadB, err1 := enc.DecodeString(p64)
	macB, err2 := enc.DecodeString(m64)
	if err1 != nil || err2 != nil {
		return Claims{}, false
	}
	payload := string(payloadB)
	if !hmac.Equal(macB, s.mac("session/v1", payload)) {
		return Claims{}, false
	}
	parts := strings.Split(payload, "|")
	if len(parts) != 4 {
		return Claims{}, false
	}
	name := parts[0]
	iss, err1 := strconv.ParseInt(parts[1], 10, 64)
	exp, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil || now.Unix() >= exp || now.Unix() >= iss+int64(s.policy.MaxAge/time.Second) {
		return Claims{}, false
	}
	hash, ok := users[name]
	if !ok || !hmac.Equal([]byte(parts[3]), []byte(s.fingerprint(name, hash))) {
		return Claims{}, false
	}
	return Claims{Name: name, Issued: time.Unix(iss, 0), Expiry: time.Unix(exp, 0), hash: hash}, true
}

// Renew returns a fresh token for verified claims once half the TTL has
// passed; the new expiry never exceeds issued+MaxAge. ok is false when no
// renewal is due.
func (s *Sessions) Renew(c Claims, now time.Time) (token string, expiry time.Time, ok bool) {
	if c.Expiry.Sub(now) > s.policy.TTL/2 {
		return "", time.Time{}, false
	}
	exp := now.Add(s.policy.TTL)
	if limit := c.Issued.Add(s.policy.MaxAge); exp.After(limit) {
		exp = limit
	}
	if !exp.After(c.Expiry) {
		return "", time.Time{}, false
	}
	return s.encode(c.Name, c.hash, c.Issued, exp), exp, true
}
