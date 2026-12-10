package stack

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"sync"
)

const pbkdf2Rounds = 600_000

var hashed sync.Map // salt → its pbkdf2 hash, since Render runs often

// pbkdf2Hash hashes a password the way Tautulli stores its login:
// PBKDF2$sha256$<rounds>$<salt>$<base64 key>. The salt is an HMAC of the
// password with saltKey, so the hash, and the rendered stack, stay the same
// until the password changes, while the salt (stored in the clear) can't be
// used to check guesses without dockarr's key.
func pbkdf2Hash(saltKey []byte, password string) (string, error) {
	m := hmac.New(sha256.New, saltKey)
	m.Write([]byte(password))
	salt := base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:12])
	if v, ok := hashed.Load(salt); ok {
		return v.(string), nil
	}
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), pbkdf2Rounds, 24)
	if err != nil {
		return "", err
	}
	out := fmt.Sprintf("PBKDF2$sha256$%d$%s$%s", pbkdf2Rounds, salt, base64.StdEncoding.EncodeToString(key))
	hashed.Store(salt, out)
	return out, nil
}
