package auth

import (
	"fmt"
	"regexp"
	"strings"
)

var userNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,31}$`)

// Users maps lowercase user name → argon2id PHC hash.
type Users map[string]string

// ParseUsers parses the USERS setting: entries "name:hash" separated by ';'
// or newlines. Every entry is validated; any problem fails the whole parse so
// a typo can't silently lock out (or let in) someone.
func ParseUsers(s string) (Users, error) {
	users := Users{}
	for i, entry := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' || r == '\r' }) {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		name, hash, ok := strings.Cut(entry, ":")
		if !ok {
			return nil, fmt.Errorf("USERS entry %d: expected name:hash", i+1)
		}
		name = strings.TrimSpace(name)
		if !userNameRE.MatchString(name) {
			return nil, fmt.Errorf("USERS entry %d: invalid user name %q (lowercase a-z, 0-9, _ . -, max 32)", i+1, name)
		}
		if _, err := parseHash(strings.TrimSpace(hash)); err != nil {
			return nil, fmt.Errorf("USERS entry %d (%s): %v", i+1, name, err)
		}
		if _, dup := users[name]; dup {
			return nil, fmt.Errorf("USERS: duplicate user %q", name)
		}
		users[name] = strings.TrimSpace(hash)
	}
	if len(users) == 0 {
		return nil, fmt.Errorf("USERS is empty")
	}
	return users, nil
}

// ValidUserName reports whether name is acceptable for `adduser`.
func ValidUserName(name string) bool { return userNameRE.MatchString(name) }
