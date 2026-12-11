package admin

import (
	"context"
	"time"

	"github.com/liomix/pavo-server/internal/platform/audit"
)

// Repository is the storage port required by Service. It is declared here, at
// the point of use, so implementations (PostgreSQL now, a remote API later)
// stay free of this package's internals beyond the entities themselves.
type Repository interface {
	// CreateAccount stores a new account. It returns an error wrapping
	// apperr.ErrConflict when the username is already taken.
	CreateAccount(ctx context.Context, a *Account) error
	// GetAccount returns the account with the given ID, or an error wrapping
	// apperr.ErrNotFound.
	GetAccount(ctx context.Context, accountID string) (*Account, error)
	// GetAccountByUsername returns the account with the given normalized
	// username. Usernames are unique case-insensitively.
	GetAccountByUsername(ctx context.Context, username string) (*Account, error)
	// ListAccounts returns the accounts matching q, newest first.
	ListAccounts(ctx context.Context, q AccountQuery) ([]*Account, error)
	// UpdateAccount stores every mutable field of a. The caller has already
	// validated it and decided what changed.
	UpdateAccount(ctx context.Context, a *Account) error
	// UpdateLastLogin records a successful sign-in without writing the other
	// columns: a full update here would race with a concurrent password change
	// and could resurrect the old digest.
	UpdateLastLogin(ctx context.Context, accountID string, at time.Time) error
	// DeleteAccount removes an account. Its sessions go with it.
	DeleteAccount(ctx context.Context, accountID string) error
	// Settings returns every stored console preference as a key/value map.
	// Missing keys are simply absent; the caller supplies defaults.
	Settings(ctx context.Context) (map[string]string, error)
	// PutSettings stores the given preferences, overwriting existing keys.
	PutSettings(ctx context.Context, values map[string]string) error
	// CountAccounts reports how many accounts exist, optionally in one status.
	// An empty status counts every account.
	//
	// It exists so the service can refuse to remove the last active
	// administrator: a count via List would page, and the answer would be
	// wrong exactly when it matters.
	CountAccounts(ctx context.Context, status AccountStatus) (int, error)

	// CreateSession stores a new session. It returns an error wrapping
	// apperr.ErrConflict when the token digest already exists.
	CreateSession(ctx context.Context, s *Session) error
	// GetSessionByTokenHash returns the session a presented token belongs to,
	// or an error wrapping apperr.ErrNotFound.
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (*Session, error)
	// GetSession returns one session by ID.
	GetSession(ctx context.Context, sessionID string) (*Session, error)
	// TouchSession records that the session was used at the given time. It
	// does not extend the expiry: the lifetime is absolute so a stolen token
	// cannot be kept alive forever by an active attacker.
	TouchSession(ctx context.Context, sessionID string, at time.Time) error
	// RevokeSession marks one session as signed out. It returns an error
	// wrapping apperr.ErrNotFound when the session does not exist or is
	// already revoked.
	RevokeSession(ctx context.Context, sessionID string, at time.Time) error
	// RevokeAccountSessions marks every live session of an account as signed
	// out. Used when a password changes.
	RevokeAccountSessions(ctx context.Context, accountID string, at time.Time) error
	// ListSessions returns the live sessions of an account at the given time,
	// newest first.
	ListSessions(ctx context.Context, accountID string, at time.Time) ([]*Session, error)
	// DeleteExpiredSessions removes sessions that expired before the given
	// time and reports how many went away. Revoked rows are kept until they
	// expire so the audit trail can still name them.
	DeleteExpiredSessions(ctx context.Context, before time.Time) (int64, error)
}

// AuditStore is the console's access to the operator trail: newest-first pages,
// plus removing rows that should never have been written.
//
// It is a separate port from audit.Recorder because the two are configured
// separately: a deployment can record without exposing a reader, and a test can
// assert what was recorded without a second implementation of a query language.
// *audit.Store implements both.
type AuditStore interface {
	List(ctx context.Context, q audit.Query) ([]*audit.Entry, string, error)
	// Delete removes the named entries and reports how many rows went away.
	// An id that no longer exists is not an error: a page rendered before
	// someone else's purge is a normal thing to submit.
	Delete(ctx context.Context, ids []string) (int, error)
}
