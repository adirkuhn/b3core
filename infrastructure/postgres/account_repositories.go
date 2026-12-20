package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/adirkuhn/b3core/domain/identity"
	"github.com/adirkuhn/b3core/domain/settings"
	"github.com/adirkuhn/b3core/domain/tenancy"
	"github.com/adirkuhn/b3core/internal/txctx"
)

// APIKeyRepository implements identity.APIKeys.
type APIKeyRepository struct{}

// MemberRepository implements identity.Members.
type MemberRepository struct{ UserRepository }

// TenantQueries implements tenancy.Queries. It needs the admin role.
type TenantQueries struct{ db *gorm.DB }

var (
	_ identity.APIKeys      = APIKeyRepository{}
	_ identity.Members      = MemberRepository{}
	_ identity.KeyDirectory = Directory{}
	_ tenancy.Queries       = TenantQueries{}
)

// Create implements identity.APIKeys.
func (APIKeyRepository) Create(ctx context.Context, k identity.APIKey) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	err = tx.Exec(`INSERT INTO api_keys (id, tenant_id, user_id, name, hint, token_hash, access, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		k.ID, k.TenantID, k.UserID, k.Name, k.Hint, tokenHash(k.TokenHash), k.Access, k.CreatedAt, k.ExpiresAt).Error
	if err != nil {
		return fmt.Errorf("insert API key: %w", err)
	}
	return nil
}

// CountValid implements identity.APIKeys.
func (APIKeyRepository) CountValid(ctx context.Context, userID uuid.UUID, now time.Time) (int, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return 0, err
	}
	if err := tx.Exec("SELECT 1 FROM users WHERE id = ? FOR NO KEY UPDATE", userID).Error; err != nil {
		return 0, fmt.Errorf("lock user: %w", err)
	}
	var count int
	return count, tx.Raw("SELECT count(*) FROM api_keys WHERE user_id = ? AND expires_at > ?", userID, now).Scan(&count).Error
}

// List implements identity.APIKeys. It does not return the hashes.
func (APIKeyRepository) List(ctx context.Context, ofUser uuid.NullUUID, page identity.Page) ([]identity.APIKey, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	query := tx.Table("api_keys k").Joins("JOIN users u ON u.id = k.user_id").
		Select("k.id, k.tenant_id, k.user_id, u.email, k.name, k.hint, k.access, k.created_at, k.expires_at, k.last_used_at").
		Order("k.id DESC").Limit(page.Limit)
	if ofUser.Valid {
		query = query.Where("k.user_id = ?", ofUser.UUID)
	}
	if page.Before.Valid {
		query = query.Where("k.id < ?", page.Before.UUID)
	}
	var rows []struct {
		ID, TenantID, UserID      uuid.UUID
		Email, Name, Hint, Access string
		CreatedAt, ExpiresAt      time.Time
		LastUsedAt                *time.Time
	}
	if err := query.Scan(&rows).Error; err != nil {
		return nil, err
	}
	keys := make([]identity.APIKey, len(rows))
	for i, r := range rows {
		keys[i] = identity.APIKey{ID: r.ID, TenantID: r.TenantID, UserID: r.UserID, Email: r.Email, Name: r.Name, Hint: r.Hint,
			Access: identity.Access(r.Access), CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, LastUsedAt: r.LastUsedAt}
	}
	return keys, nil
}

// Delete implements identity.APIKeys.
func (APIKeyRepository) Delete(ctx context.Context, id uuid.UUID, ofUser uuid.NullUUID) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	deleted := tx.Exec("DELETE FROM api_keys WHERE id = ? AND (?::uuid IS NULL OR user_id = ?)", id, ofUser, ofUser)
	return deleted.RowsAffected > 0, deleted.Error
}

// Touch implements identity.APIKeys.
func (APIKeyRepository) Touch(ctx context.Context, id uuid.UUID, at time.Time) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	return tx.Exec("UPDATE api_keys SET last_used_at = ? WHERE id = ?", at, id).Error
}

// IdentityByAPIKey implements identity.KeyDirectory.
func (d Directory) IdentityByAPIKey(ctx context.Context, hash [32]byte) (identity.KeyUse, bool, error) {
	var row struct {
		KeyID, UserID, TenantID uuid.UUID
		Access, Email, Role     string
		LastUsedAt              *time.Time
	}
	found := d.db.WithContext(ctx).Raw("SELECT * FROM find_api_key(?)", tokenHash(hash)).Scan(&row)
	return identity.KeyUse{KeyID: row.KeyID, Access: identity.Access(row.Access), LastUsedAt: row.LastUsedAt,
		Identity: identity.Identity{UserID: row.UserID, TenantID: row.TenantID, Email: row.Email, Role: identity.Role(row.Role)},
	}, found.RowsAffected == 1, found.Error
}

// List implements identity.Members.
func (MemberRepository) List(ctx context.Context, page identity.Page) ([]identity.User, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	query := tx.Table("users").Select("id, tenant_id, email, role, created_at").Order("id DESC").Limit(page.Limit)
	if page.Before.Valid {
		query = query.Where("id < ?", page.Before.UUID)
	}
	var users []identity.User
	return users, query.Scan(&users).Error
}

// RemoveMember implements identity.Members. Other tables follow by cascade.
func (MemberRepository) RemoveMember(ctx context.Context, id uuid.UUID) (bool, error) {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return false, err
	}
	deleted := tx.Exec("DELETE FROM users WHERE id = ? AND role = 'member'", id)
	return deleted.RowsAffected > 0, deleted.Error
}

// SetPassword implements identity.Members.
func (MemberRepository) SetPassword(ctx context.Context, userID uuid.UUID, hash string) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	return tx.Exec("UPDATE users SET password_hash = ? WHERE id = ?", hash, userID).Error
}

// EndOtherSessions implements identity.Members.
func (MemberRepository) EndOtherSessions(ctx context.Context, userID uuid.UUID, keep [32]byte) error {
	tx, err := txctx.FromContext(ctx)
	if err != nil {
		return err
	}
	return tx.Exec("DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?", userID, tokenHash(keep)).Error
}

// NewTenantQueries returns queries that use the given pool.
func NewTenantQueries(db *gorm.DB) TenantQueries { return TenantQueries{db: db} }

// List implements tenancy.Queries. It leaves out the system tenant.
func (q TenantQueries) List(ctx context.Context, before uuid.NullUUID, limit int) ([]tenancy.Tenant, error) {
	query := q.db.WithContext(ctx).Table("tenants").Where("id <> ?", settings.SystemTenant).Order("id DESC").Limit(limit)
	if before.Valid {
		query = query.Where("id < ?", before.UUID)
	}
	var tenants []tenancy.Tenant
	return tenants, query.Scan(&tenants).Error
}
