// Package store defines dockarr's persistence interface. Each database engine
// lives in its own subpackage (store/sqlite, later store/postgres) with its own
// master schema, migrations and sqlc-generated queries.
package store

import (
	"context"
	"errors"
	"time"
)

var (
	// ErrNotFound is returned when a row does not exist.
	ErrNotFound = errors.New("not found")
	// ErrSetupDone is returned when creating the first admin after one exists.
	ErrSetupDone = errors.New("setup already completed")
	// ErrExists is returned when creating an account whose name is taken.
	ErrExists = errors.New("already exists")
	// ErrLastAdmin is returned when a change would leave no admin.
	ErrLastAdmin = errors.New("the last admin can't be removed or demoted")
)

// Roles, from least to most access. The api package decides what each may do.
const (
	RoleViewer   = "viewer"
	RoleOperator = "operator"
	RoleAdmin    = "admin"
)

// User is a dockarr account.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         string
}

// Passkey is a registered WebAuthn credential. Credential is an opaque record
// produced and read by the auth package; stores keep it as bytes.
type Passkey struct {
	ID         []byte
	UserID     int64
	Name       string
	Credential []byte
	CreatedAt  time.Time
	LastUsedAt time.Time // zero if never used
}

// Setting is one configuration value. Secret values arrive already sealed;
// stores keep them as opaque text.
type Setting struct {
	Key    string
	Value  string
	Secret bool
}

// ShareUsage is how full the data share was on a day (UTC). A day has one
// record, updated through the day.
type ShareUsage struct {
	Day   time.Time // midnight UTC
	Used  int64     // bytes
	Total int64     // bytes
}

// ChatBot is one IRC bot. Config is its settings as JSON and Secrets a JSON
// object of sealed values; both belong to the chat package, and stores keep
// them as opaque text.
type ChatBot struct {
	ID      int64
	Name    string
	Enabled bool
	Config  string
	Secrets string
	Updated time.Time
}

// ChatUser is one of a bot's users. Data is JSON owned by the chat package.
type ChatUser struct {
	ID     int64
	BotID  int64
	Handle string
	Data   string
}

// ChatAudit is a command that changed something.
type ChatAudit struct {
	ID      int64
	BotID   int64
	Time    time.Time
	Who     string
	Command string
	Result  string
}

// Store is implemented by every supported database engine.
type Store interface {
	// CountUsers returns how many accounts exist (0 means first-run setup).
	CountUsers(ctx context.Context) (int, error)
	// CreateFirstAdmin atomically creates the initial admin, or returns
	// ErrSetupDone if any user already exists.
	CreateFirstAdmin(ctx context.Context, username, passwordHash string) (int64, error)
	// UserByUsername looks up an account case-insensitively.
	UserByUsername(ctx context.Context, username string) (User, error)
	// UserByID looks up an account by ID.
	UserByID(ctx context.Context, id int64) (User, error)
	// Users lists every account, by username.
	Users(ctx context.Context) ([]User, error)
	// CreateUser adds an account, or returns ErrExists if the name is taken
	// (case-insensitively).
	CreateUser(ctx context.Context, username, passwordHash, role string) (int64, error)
	// SetRole changes an account's role. It returns ErrNotFound, or
	// ErrLastAdmin if that would leave no admin.
	SetRole(ctx context.Context, userID int64, role string) error
	// DeleteUser removes an account with its sessions and passkeys. It returns
	// ErrNotFound, or ErrLastAdmin if that would leave no admin.
	DeleteUser(ctx context.Context, userID int64) error

	// SetPassword replaces an account's password hash.
	SetPassword(ctx context.Context, userID int64, hash string) error
	// DeleteOtherSessions signs a user out everywhere except the session
	// keep (a token hash; "" keeps none), and returns how many it removed.
	DeleteOtherSessions(ctx context.Context, userID int64, keep string) (int64, error)

	// CreateSession stores a hashed session token.
	CreateSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error
	// SessionUser returns the owner of an unexpired session.
	SessionUser(ctx context.Context, tokenHash string) (User, error)
	// DeleteSession removes a session (logout).
	DeleteSession(ctx context.Context, tokenHash string) error
	// PurgeExpiredSessions deletes sessions past their expiry.
	PurgeExpiredSessions(ctx context.Context) error

	// CreatePasskey stores a new credential for p.UserID.
	CreatePasskey(ctx context.Context, p Passkey) error
	// PasskeysByUser lists a user's credentials, oldest first.
	PasskeysByUser(ctx context.Context, userID int64) ([]Passkey, error)
	// TouchPasskey saves the updated credential record after a sign-in.
	TouchPasskey(ctx context.Context, id, credential []byte, used time.Time) error
	// DeletePasskey removes one of a user's credentials, or returns ErrNotFound.
	DeletePasskey(ctx context.Context, userID int64, id []byte) error

	// Settings returns every stored setting, ordered by key.
	Settings(ctx context.Context) ([]Setting, error)
	// SaveSettings upserts put and removes del in one transaction.
	SaveSettings(ctx context.Context, put []Setting, del []string) error

	// SaveShareUsage records the share's usage for u.Day, replacing what that
	// day had.
	SaveShareUsage(ctx context.Context, u ShareUsage) error
	// ShareUsageSince returns the days from since on, oldest first.
	ShareUsageSince(ctx context.Context, since time.Time) ([]ShareUsage, error)

	// ChatBots lists every IRC bot, by name.
	ChatBots(ctx context.Context) ([]ChatBot, error)
	// CreateChatBot adds a bot, or returns ErrExists if the name is taken
	// (case-insensitively).
	CreateChatBot(ctx context.Context, b ChatBot) (int64, error)
	// UpdateChatBot replaces a bot's name, state, config and secrets. It
	// returns ErrNotFound, or ErrExists if the new name is taken.
	UpdateChatBot(ctx context.Context, b ChatBot) error
	// DeleteChatBot removes a bot with its users and audit log, or returns
	// ErrNotFound.
	DeleteChatBot(ctx context.Context, id int64) error
	// ChatUsers lists a bot's users, by handle.
	ChatUsers(ctx context.Context, botID int64) ([]ChatUser, error)
	// CreateChatUser adds a user to u.BotID, or returns ErrExists if the bot
	// already has that handle (case-insensitively).
	CreateChatUser(ctx context.Context, u ChatUser) (int64, error)
	// UpdateChatUser replaces a user's handle and data. It returns
	// ErrNotFound, or ErrExists if the new handle is taken.
	UpdateChatUser(ctx context.Context, u ChatUser) error
	// DeleteChatUser removes one of a bot's users, or returns ErrNotFound.
	DeleteChatUser(ctx context.Context, botID, id int64) error
	// AddChatAudit records a command, keeping each bot's newest 1000.
	AddChatAudit(ctx context.Context, a ChatAudit) error
	// ChatAuditLog returns a bot's newest records, newest first.
	ChatAuditLog(ctx context.Context, botID int64, limit int) ([]ChatAudit, error)

	// Backup writes a consistent copy of the whole database to a new file at
	// path, while the app keeps running.
	Backup(ctx context.Context, path string) error

	Close() error
}
