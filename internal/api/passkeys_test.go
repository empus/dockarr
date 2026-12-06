package api

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"

	"github.com/empus/dockarr/internal/auth"
	"github.com/empus/dockarr/internal/store/sqlite"
)

const testOrigin = "https://dockarr.test"

// TestPasskeyFlow registers two passkeys with a software authenticator, signs
// in with one, rejects a replay, and removes the other.
func TestPasskeyFlow(t *testing.T) {
	st, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	pk, err := auth.NewPasskeys(testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(Deps{Store: st, Passkeys: pk}).Handler())
	defer ts.Close()

	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	call := func(method, path string, body any, want int) json.RawMessage {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, ts.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out json.RawMessage
		json.NewDecoder(res.Body).Decode(&out)
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, want, out)
		}
		return out
	}
	options := func(raw json.RawMessage) json.RawMessage {
		var o struct{ Options json.RawMessage }
		json.Unmarshal(raw, &o)
		return o.Options
	}
	list := func() []PasskeyInfo {
		var l struct{ Items []PasskeyInfo }
		json.Unmarshal(call("GET", "/api/passkeys", nil, 200), &l)
		return l.Items
	}

	call("POST", "/api/auth/setup", map[string]string{"username": "admin", "password": "long-enough-pw"}, 200)
	laptop, phone := newAuthenticator(t, "laptop"), newAuthenticator(t, "phone")
	for _, a := range []*authenticator{laptop, phone} {
		opts := options(call("POST", "/api/passkeys/begin", nil, 200))
		call("POST", "/api/passkeys", map[string]any{"name": a.name, "credential": a.create(t, opts)}, 201)
	}
	if l := list(); len(l) != 2 || l[0].Name != "laptop" || l[1].Name != "phone" || l[0].LastUsedAt != nil {
		t.Fatalf("passkeys after register: %+v", l)
	}

	call("POST", "/api/auth/logout", nil, 204)
	cred := laptop.get(t, options(call("POST", "/api/auth/passkey/begin", nil, 200)))
	call("POST", "/api/auth/passkey/finish", map[string]any{"credential": cred}, 200)
	call("POST", "/api/auth/passkey/finish", map[string]any{"credential": cred}, 401) // replay
	if l := list(); l[0].LastUsedAt == nil {
		t.Fatal("lastUsedAt not recorded")
	}

	id := list()[1].ID
	call("DELETE", "/api/passkeys/"+id, nil, 204)
	call("DELETE", "/api/passkeys/"+id, nil, 404)
	if l := list(); len(l) != 1 || l[0].Name != "laptop" {
		t.Fatalf("passkeys after delete: %+v", l)
	}

	call("POST", "/api/auth/logout", nil, 204)
	cred = phone.get(t, options(call("POST", "/api/auth/passkey/begin", nil, 200)))
	call("POST", "/api/auth/passkey/finish", map[string]any{"credential": cred}, 401) // removed
}

// authenticator is a minimal software WebAuthn authenticator (ES256, "none"
// attestation) that answers the server's JSON options like a browser would.
type authenticator struct {
	name   string
	key    *ecdsa.PrivateKey
	id     []byte
	handle []byte
}

func newAuthenticator(t *testing.T, name string) *authenticator {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := &authenticator{name: name, key: key, id: make([]byte, 16)}
	rand.Read(a.id)
	return a
}

func (a *authenticator) create(t *testing.T, opts json.RawMessage) json.RawMessage {
	var o struct{ User struct{ ID string } }
	json.Unmarshal(opts, &o)
	a.handle, _ = b64.DecodeString(o.User.ID)

	pub, err := a.key.PublicKey.Bytes() // 0x04 || X || Y
	if err != nil {
		t.Fatal(err)
	}
	cose, _ := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: pub[1:33], -3: pub[33:]})
	attested := append(make([]byte, 16), binary.BigEndian.AppendUint16(nil, uint16(len(a.id)))...)
	attested = append(append(attested, a.id...), cose...)
	att, _ := webauthncbor.Marshal(map[string]any{
		"fmt": "none", "attStmt": map[string]any{}, "authData": authData(0x45, attested), // UP|UV|AT
	})
	return a.credential(map[string]any{
		"clientDataJSON": b64.EncodeToString(clientData("webauthn.create", opts)), "attestationObject": b64.EncodeToString(att),
	})
}

func (a *authenticator) get(t *testing.T, opts json.RawMessage) json.RawMessage {
	cd := clientData("webauthn.get", opts)
	ad := authData(0x05, nil) // UP|UV
	cdHash := sha256.Sum256(cd)
	digest := sha256.Sum256(append(ad, cdHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return a.credential(map[string]any{
		"clientDataJSON": b64.EncodeToString(cd), "authenticatorData": b64.EncodeToString(ad),
		"signature": b64.EncodeToString(sig), "userHandle": b64.EncodeToString(a.handle),
	})
}

func (a *authenticator) credential(response map[string]any) json.RawMessage {
	b, _ := json.Marshal(map[string]any{
		"id": b64.EncodeToString(a.id), "rawId": b64.EncodeToString(a.id), "type": "public-key",
		"response": response, "clientExtensionResults": map[string]any{},
	})
	return b
}

func clientData(typ string, opts json.RawMessage) []byte {
	var o struct{ Challenge string }
	json.Unmarshal(opts, &o)
	b, _ := json.Marshal(map[string]any{"type": typ, "challenge": o.Challenge, "origin": testOrigin, "crossOrigin": false})
	return b
}

func authData(flags byte, attested []byte) []byte {
	rp := sha256.Sum256([]byte("dockarr.test"))
	return append(append(rp[:], flags, 0, 0, 0, 0), attested...)
}
