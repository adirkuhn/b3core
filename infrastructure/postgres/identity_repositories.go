package postgres

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/internal/txctx"
)

const (
	uniqueViolation = "23505"
	// setupLock is an arbitrary number that identifies the setup.
	setupLock = 7203001
)

// UserRepository implements identity.Users.
type UserRepository struct{}

// SessionRepository implements identity.Sessions.
type SessionRepository struct{}

// Directory implements identity.Directory. It needs no tenant, because it only
// calls the login functions of the database.
type Directory struct{ db *gorm.DB }

var (
	_ identity.Users     = UserRepository{}
	_ identity.Sessions  = SessionRepository{}
	_ identity.Directory = Directory{}
)

// NewDirectory returns a directory that uses the given pool.
func NewDirectory(db *gorm.DB) Directory { return Directory{db: db} }

type userModel struct {
	ID            uuid.UUID `gorm:"primaryKey"`
	TenantID      uuid.UUID
	Email         string
	PasswordHash  *string
	Role          string
	PlatformAdmin bool
	CreatedAt     time.Time
}

func (userModel) TableName() string { return "users" }

// Create implements identity.Users.
func (UserRepository) Create(ctx context.Context, u identity.User) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	model := userModel{
		ID: u.ID, TenantID: u.TenantID, Email: u.Email, Role: string(u.Role),
		PlatformAdmin: u.PlatformAdmin, CreatedAt: u.CreatedAt,
	}
	if u.PasswordHash != "" {
		model.PasswordHash = &u.PasswordHash
	}
	if !u.PlatformAdmin {
		// The app role may not write this column at all.
		tx = tx.Omit("PlatformAdmin")
	}
	err = tx.Create(&model).Error
	if isUniqueViolation(err, "users_email_key") {
		return identity.ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

// LockPlatformAdmins implements identity.Users. Only the admin role sees the
// admins of all tenants.
func (UserRepository) LockPlatformAdmins(ctx context.Context) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", setupLock).Error; err != nil {
		return false, fmt.Errorf("lock setup: %w", err)
	}
	return PlatformAdminExists(tx)
}

// LinkGoogle implements identity.Users.
func (UserRepository) LinkGoogle(ctx context.Context, userID uuid.UUID, subject string) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec("UPDATE users SET google_subject = ? WHERE id = ?", subject, userID).Error
	if isUniqueViolation(err, "users_google_subject_key") {
		return identity.ErrGoogleTaken
	}
	return err
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == constraint
}

// PlatformAdminExists reports whether the setup is done. It needs the admin
// role.
func PlatformAdminExists(db *gorm.DB) (bool, error) {
	var exists bool
	if err := db.Raw("SELECT EXISTS (SELECT 1 FROM users WHERE platform_admin)").Scan(&exists).Error; err != nil {
		return false, fmt.Errorf("find platform admin: %w", err)
	}
	return exists, nil
}

// tokenHash is one bytea value. GORM would expand a plain byte slice into a list
// of numbers.
type tokenHash [32]byte

// Value implements driver.Valuer.
func (h tokenHash) Value() (driver.Value, error) { return h[:], nil }

// Create implements identity.Sessions.
func (SessionRepository) Create(ctx context.Context, s identity.Session) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO sessions (token_hash, tenant_id, user_id, created_at, last_seen_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`, tokenHash(s.TokenHash), s.TenantID, s.UserID, s.CreatedAt, s.CreatedAt, s.ExpiresAt).Error
	if err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	return nil
}

// Touch implements identity.Sessions.
func (SessionRepository) Touch(ctx context.Context, hash [32]byte, at time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	return tx.Exec("UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?", at, tokenHash(hash)).Error
}

// Delete implements identity.Sessions.
func (SessionRepository) Delete(ctx context.Context, hash [32]byte) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	deleted := tx.Exec("DELETE FROM sessions WHERE token_hash = ?", tokenHash(hash))
	return deleted.RowsAffected > 0, deleted.Error
}

// LoginByEmail implements identity.Directory.
func (d Directory) LoginByEmail(ctx context.Context, email string) (identity.Login, bool, error) {
	var login identity.Login
	found := d.db.WithContext(ctx).Raw(
		"SELECT user_id, tenant_id, coalesce(password_hash, '') AS password_hash FROM find_login_by_email(?)", email).Scan(&login)
	return login, found.RowsAffected == 1, found.Error
}

// LoginByGoogle implements identity.Directory.
func (d Directory) LoginByGoogle(ctx context.Context, subject string) (identity.Login, bool, error) {
	var login identity.Login
	found := d.db.WithContext(ctx).Raw("SELECT user_id, tenant_id FROM find_login_by_google(?)", subject).Scan(&login)
	return login, found.RowsAffected == 1, found.Error
}

// IdentityBySession implements identity.Directory.
func (d Directory) IdentityBySession(ctx context.Context, hash [32]byte) (identity.Identity, bool, error) {
	var user identity.Identity
	found := d.db.WithContext(ctx).Raw("SELECT * FROM find_session(?)", tokenHash(hash)).Scan(&user)
	return user, found.RowsAffected == 1, found.Error
}
