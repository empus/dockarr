package auth

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// ErrCeremonyExpired means the begin step was too long ago, already used, or
// never happened (for example, dockarr restarted in between).
var ErrCeremonyExpired = errors.New("passkey request expired, try again")

const (
	ceremonyTTL = 5 * time.Minute
	maxPending  = 1000 // bounds memory used by unauthenticated sign-in attempts
)

// Passkeys runs WebAuthn registration and sign-in ceremonies. Between the
// begin and finish steps the challenge is held in memory, keyed by itself.
type Passkeys struct {
	wa      *webauthn.WebAuthn
	mu      sync.Mutex
	pending map[string]webauthn.SessionData
}

// Account is a user as WebAuthn sees it. Build it with NewAccount.
type Account struct {
	ID          int64
	Name        string
	credentials []webauthn.Credential
}

func (a Account) WebAuthnID() []byte                         { return userHandle(a.ID) }
func (a Account) WebAuthnName() string                       { return a.Name }
func (a Account) WebAuthnDisplayName() string                { return a.Name }
func (a Account) WebAuthnCredentials() []webauthn.Credential { return a.credentials }

// NewAccount decodes stored credential records (as returned by the Finish
// methods) into an Account.
func NewAccount(id int64, name string, records [][]byte) (Account, error) {
	a := Account{ID: id, Name: name, credentials: make([]webauthn.Credential, len(records))}
	for i, r := range records {
		if err := json.Unmarshal(r, &a.credentials[i]); err != nil {
			return Account{}, fmt.Errorf("decode passkey: %w", err)
		}
	}
	return a, nil
}

// Credential is a verified passkey ready to store. Record is opaque.
type Credential struct {
	ID     []byte
	Record []byte
}

// userHandle is the WebAuthn user ID: the account ID, which is not personal data.
func userHandle(id int64) []byte { return binary.BigEndian.AppendUint64(nil, uint64(id)) }

// NewPasskeys configures WebAuthn for the origin dockarr is reached at, such as
// https://dockarr.example.com. The relying party ID is that origin's host name.
func NewPasskeys(origin string) (*Passkeys, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, fmt.Errorf("DOCKARR_URL %q: want an absolute http(s) URL", origin)
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPID:          u.Hostname(),
		RPDisplayName: "dockarr",
		RPOrigins:     []string{u.Scheme + "://" + u.Host},
	})
	if err != nil {
		return nil, fmt.Errorf("configure passkeys: %w", err)
	}
	return &Passkeys{wa: wa, pending: map[string]webauthn.SessionData{}}, nil
}

// BeginRegistration returns creation options for navigator.credentials.create.
func (p *Passkeys) BeginRegistration(a Account) (json.RawMessage, error) {
	exclude := make([]protocol.CredentialDescriptor, len(a.credentials))
	for i := range a.credentials {
		exclude[i] = a.credentials[i].Descriptor()
	}
	opts, sd, err := p.wa.BeginRegistration(a,
		webauthn.WithExclusions(exclude),
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		}),
	)
	if err != nil {
		return nil, err
	}
	return p.begin(sd, opts.Response)
}

// FinishRegistration verifies the browser's PublicKeyCredential JSON.
func (p *Passkeys) FinishRegistration(a Account, response []byte) (Credential, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return Credential{}, err
	}
	sd, err := p.take(parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return Credential{}, err
	}
	c, err := p.wa.CreateCredential(a, sd, parsed)
	if err != nil {
		return Credential{}, err
	}
	return encode(c)
}

// BeginLogin returns request options for a usernameless sign-in.
func (p *Passkeys) BeginLogin() (json.RawMessage, error) {
	opts, sd, err := p.wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	return p.begin(sd, opts.Response)
}

// FinishLogin verifies an assertion. lookup loads the account that owns it.
// It returns the updated credential record to save.
func (p *Passkeys) FinishLogin(response []byte, lookup func(userID int64) (Account, error)) (Credential, error) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return Credential{}, err
	}
	sd, err := p.take(parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return Credential{}, err
	}
	_, c, err := p.wa.ValidatePasskeyLogin(func(_, handle []byte) (webauthn.User, error) {
		if len(handle) != 8 {
			return nil, errors.New("unknown user handle")
		}
		return lookup(int64(binary.BigEndian.Uint64(handle)))
	}, sd, parsed)
	if err != nil {
		return Credential{}, err
	}
	return encode(c)
}

func encode(c *webauthn.Credential) (Credential, error) {
	rec, err := json.Marshal(c)
	return Credential{ID: c.ID, Record: rec}, err
}

func (p *Passkeys) begin(sd *webauthn.SessionData, opts any) (json.RawMessage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for k, v := range p.pending {
		if now.After(v.Expires) {
			delete(p.pending, k)
		}
	}
	if len(p.pending) >= maxPending {
		return nil, errors.New("too many pending passkey requests, try again shortly")
	}
	if sd.Expires.IsZero() || sd.Expires.After(now.Add(ceremonyTTL)) {
		sd.Expires = now.Add(ceremonyTTL)
	}
	p.pending[sd.Challenge] = *sd
	return json.Marshal(opts)
}

// take returns and forgets a pending ceremony, so each challenge works once.
func (p *Passkeys) take(challenge string) (webauthn.SessionData, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	sd, ok := p.pending[challenge]
	delete(p.pending, challenge)
	if !ok || time.Now().After(sd.Expires) {
		return webauthn.SessionData{}, ErrCeremonyExpired
	}
	return sd, nil
}
