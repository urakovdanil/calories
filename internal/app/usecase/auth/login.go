package auth

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidCredentials = errors.New("invalid user name or password")
	ErrTooManyAttempts    = errors.New("too many failed attempts, try again later")
	ErrBusy               = errors.New("server busy, try again")
)

// maxPasswordBytes bounds what reaches argon2 at login.
const maxPasswordBytes = 1024

// LoginConfig bounds the CPU an attacker can burn through the login form
// and how many guesses one account gets.
type LoginConfig struct {
	PerIPName     Limit         // failures per (IP, name)
	PerIP         Limit         // failures per IP, across names
	PerName       Limit         // failures per name, across IPs
	MaxConcurrent int           // argon2 verifications running at once
	QueueWait     time.Duration // max wait for a verification slot
	MaxTracked    int           // keys remembered per limit
	// Now is the clock; nil means time.Now. Tests inject a fake clock.
	Now func() time.Time
}

// DefaultLoginConfig is the production login policy.
func DefaultLoginConfig() LoginConfig {
	return LoginConfig{
		PerIPName:     Limit{Max: 5, Window: 10 * time.Minute},
		PerIP:         Limit{Max: 30, Window: 10 * time.Minute},
		PerName:       Limit{Max: 20, Window: time.Hour},
		MaxConcurrent: 2,
		QueueWait:     5 * time.Second,
		MaxTracked:    10000,
	}
}

// Settings configures an Authenticator.
type Settings struct {
	Users    Users
	Sessions *Sessions
	Login    LoginConfig
}

// Authenticator logs users in and verifies their sessions. Every password
// check is throttled and runs in a bounded slot.
type Authenticator struct {
	users    Users
	sessions *Sessions
	cfg      LoginConfig
	slots    chan struct{}
	dummy    string
	throttle *throttle
}

// New returns an Authenticator.
func New(_ context.Context, s Settings) (*Authenticator, error) {
	c := s.Login
	switch {
	case len(s.Users) == 0 || s.Sessions == nil:
		return nil, errors.New("auth: Settings.Users and Sessions are required")
	case c.MaxConcurrent < 1 || c.MaxTracked < 1:
		return nil, errors.New("auth: Settings.Login needs MaxConcurrent and MaxTracked of at least 1")
	case c.PerIPName.Max < 1 || c.PerIP.Max < 1 || c.PerName.Max < 1:
		return nil, errors.New("auth: Settings.Login limits must allow at least one failure")
	}
	dummy, err := HashPassword(GeneratePassword())
	if err != nil {
		return nil, err
	}
	return &Authenticator{
		users: s.Users, sessions: s.Sessions, cfg: c,
		slots:    make(chan struct{}, c.MaxConcurrent),
		dummy:    dummy,
		throttle: newThrottle(c),
	}, nil
}

// Login checks credentials and returns a session token and its expiry.
//
// Every failure is ErrInvalidCredentials, and an unknown name costs the same
// argon2 check as a known one. A failure is reserved *before* the check and
// released once the password is right, so parallel attempts cannot all slip
// under the limits.
func (a *Authenticator) Login(ctx context.Context, ip, name, password string) (string, time.Time, error) {
	now := a.Now()
	name = strings.ToLower(strings.TrimSpace(name))
	if !a.throttle.reserve(ip, name, now) {
		return "", time.Time{}, ErrTooManyAttempts
	}
	timer := time.NewTimer(a.cfg.QueueWait)
	defer timer.Stop()
	select {
	case a.slots <- struct{}{}:
	case <-timer.C:
		a.throttle.release(ip, name, now)
		return "", time.Time{}, ErrBusy
	case <-ctx.Done():
		a.throttle.release(ip, name, now)
		return "", time.Time{}, ctx.Err()
	}
	hash, exists := a.users[name]
	if !exists {
		hash = a.dummy // same cost for unknown users: no user enumeration by timing
	}
	ok := len(password) <= maxPasswordBytes && verifyPassword(password, hash) && exists
	<-a.slots
	if !ok {
		return "", time.Time{}, ErrInvalidCredentials
	}
	a.throttle.release(ip, name, now)
	tok, exp := a.sessions.Issue(name, hash, now)
	return tok, exp, nil
}

// Authenticate verifies a session token against the current users.
func (a *Authenticator) Authenticate(token string) (Claims, bool) {
	return a.sessions.Verify(token, a.users, a.Now())
}

// Renew returns a refreshed token when the session is past half its TTL.
func (a *Authenticator) Renew(c Claims) (string, time.Time, bool) {
	return a.sessions.Renew(c, a.Now())
}

// Now returns the authenticator's clock time.
func (a *Authenticator) Now() time.Time {
	if a.cfg.Now != nil {
		return a.cfg.Now()
	}
	return time.Now()
}
