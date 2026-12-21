// Package auth implements login against the fixed user list of USERS,
// stateless signed session cookies and login throttling.
//
// Copied from the real-estate service's admin login, without its orgs,
// roles and one-time passwords.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// argon2id parameters: OWASP minimum recommendation (m=19 MiB, t=2, p=1).
const (
	argonTime    = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
	saltLen      = 16
	keyLen       = 32
)

var b64 = base64.RawStdEncoding

// HashPassword returns a PHC-formatted argon2id hash:
// $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>
func HashPassword(password string) (string, error) {
	return hashWith(password, argonMemory, argonTime)
}

// hashWith is HashPassword with the given memory (KiB) and time cost.
func hashWith(password string, memory, time uint32) (string, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, time, memory, argonThreads, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, time, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// GeneratePassword returns a random 26-character password (~130 bits).
func GeneratePassword() string { return rand.Text() }

type argonHash struct {
	mem     uint32
	time    uint32
	threads uint8
	salt    []byte
	key     []byte
}

func parseHash(encoded string) (argonHash, error) {
	var h argonHash
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return h, errors.New("not an argon2id PHC string")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return h, errors.New("unsupported argon2 version")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &h.mem, &h.time, &h.threads); err != nil {
		return h, errors.New("bad argon2 parameters")
	}
	// Guard against a misconfigured hash pinning the 512 MB instance.
	if h.mem < 1024 || h.mem > 64*1024 || h.time < 1 || h.time > 10 || h.threads < 1 || h.threads > 4 {
		return h, errors.New("argon2 parameters out of allowed range")
	}
	var err error
	if h.salt, err = b64.DecodeString(parts[4]); err != nil || len(h.salt) < 8 {
		return h, errors.New("bad salt")
	}
	if h.key, err = b64.DecodeString(parts[5]); err != nil || len(h.key) < 16 {
		return h, errors.New("bad hash")
	}
	return h, nil
}

func verifyPassword(password, encoded string) bool {
	h, err := parseHash(encoded)
	if err != nil {
		return false
	}
	key := argon2.IDKey([]byte(password), h.salt, h.time, h.mem, h.threads, uint32(len(h.key)))
	return subtle.ConstantTimeCompare(key, h.key) == 1
}
