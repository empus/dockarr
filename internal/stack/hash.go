package stack

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"sync"
)

const pbkdf2Rounds = 600_000

var hashed sync.Map // sha256 of a password → its pbkdf2 hash, since Render runs often

// pbkdf2Hash hashes a password the way Tautulli stores its login:
// PBKDF2$sha256$<rounds>$<salt>$<base64 key>. The salt comes from the
// password, so the hash, and the rendered stack, stay the same until the
// password changes.
func pbkdf2Hash(password string) (string, error) {
	sum := sha256.Sum256([]byte("dockarr:" + password))
	if v, ok := hashed.Load(sum); ok {
		return v.(string), nil
	}
	salt := base64.RawURLEncoding.EncodeToString(sum[:12])
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), pbkdf2Rounds, 24)
	if err != nil {
		return "", err
	}
	out := fmt.Sprintf("PBKDF2$sha256$%d$%s$%s", pbkdf2Rounds, salt, base64.StdEncoding.EncodeToString(key))
	hashed.Store(sum, out)
	return out, nil
}
