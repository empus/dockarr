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

// Event kinds.
const (
	EventProblem = "problem" // something is broken and needs you
	EventWarning = "warning" // an app warns about something
	EventFixed   = "fixed"   // a problem is over
	EventRepair  = "repair"  // dockarr repaired something by itself
	EventAction  = "action"  // someone changed something
	EventUpdate  = "update"  // a newer version of an app or dockarr is out
)

// Event is something that happened in the stack, or that someone did.
type Event struct {
	ID      int64
	Time    time.Time // when it last happened
	App     string    // the app's name for people, or "" for dockarr itself
	Kind    string    // one of the Event* kinds
	Source  string    // what reported it, e.g. "heal", "health" or "audit"
	Message string
	Actor   string // who did it, for actions
	Count   int    // how many times it happened (repeats are merged)
	Open    bool   // a problem or warning that isn't over yet
}

// EventQuery picks events. Zero fields match any.
type EventQuery struct {
	Kinds  []string
	App    string
	Source string
	Open   bool      // only open ones
	Before time.Time // only older ones
	Limit  int       // at most this many (default 50)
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

	// AddEvent records e, or, when the newest event with the same app, kind,
	// source, message and actor happened within merge, updates that one's
	// time and open state and counts it again. It returns the stored event
	// and whether it's new.
	AddEvent(ctx context.Context, e Event, merge time.Duration) (Event, bool, error)
	// CloseEvents marks source's open events of app ("" for every app) as
	// over, and returns how many it closed.
	CloseEvents(ctx context.Context, source, app string) (int64, error)
	// CloseEvent marks one event as over, or returns ErrNotFound.
	CloseEvent(ctx context.Context, id int64) error
	// SyncEvents makes open the events of source that are open now, and
	// only those: it adds (or reopens, within merge) each of open that isn't
	// open yet and closes the rest. It returns the ones it opened and closed.
	SyncEvents(ctx context.Context, source string, open []Event, merge time.Duration) (opened, closed []Event, err error)
	// Events returns the events q picks, newest first.
	Events(ctx context.Context, q EventQuery) ([]Event, error)
	// EventsSeen returns the newest event ID the user has seen, or 0.
	EventsSeen(ctx context.Context, userID int64) (int64, error)
	// SetEventsSeen records that the user has seen events up to id. It
	// never moves back.
	SetEventsSeen(ctx context.Context, userID, id int64) error
	// CountEventsAfter returns how many events of kind came after id.
	CountEventsAfter(ctx context.Context, id int64, kind string) (int, error)
	// LastEventID returns the newest event's ID, or 0.
	LastEventID(ctx context.Context) (int64, error)
	// PruneEvents removes events that are over and older than before.
	PruneEvents(ctx context.Context, before time.Time) error

	// Backup writes a consistent copy of the whole database to a new file at
	// path, while the app keeps running.
	Backup(ctx context.Context, path string) error

	Close() error
}
