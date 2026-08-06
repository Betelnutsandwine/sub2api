package auth

import (
	"context"
	"database/sql"
	"errors"
)

// queryRower is implemented by both *sql.DB and *sql.Tx. Keeping ownership
// resolution on database/sql lets billing reuse the caller's transaction.
type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type OwnershipResolver struct {
	db *sql.DB
}

func NewOwnershipResolver(db *sql.DB) *OwnershipResolver {
	return &OwnershipResolver{db: db}
}

func (r *OwnershipResolver) ResolveOrganizationID(ctx context.Context, apiKeyID int64) (int64, bool, error) {
	if r == nil || r.db == nil || apiKeyID <= 0 {
		return 0, false, nil
	}
	return resolveOrganizationID(ctx, r.db, apiKeyID)
}

func (r *OwnershipResolver) ResolveOrganizationIDTx(ctx context.Context, tx *sql.Tx, apiKeyID int64) (int64, bool, error) {
	if r == nil || tx == nil || apiKeyID <= 0 {
		return 0, false, nil
	}
	return resolveOrganizationID(ctx, tx, apiKeyID)
}

func resolveOrganizationID(ctx context.Context, q queryRower, apiKeyID int64) (int64, bool, error) {
	var organizationID int64
	err := q.QueryRowContext(ctx, `
		SELECT organization_id
		FROM tokenhub_api_key_owners
		WHERE api_key_id = $1
	`, apiKeyID).Scan(&organizationID)
	if err == nil {
		return organizationID, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}

	// Transitional rollback compatibility: databases upgraded from an older
	// TokenHub binary may still have only the legacy column populated.
	var legacy sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT organization_id FROM api_keys WHERE id = $1`, apiKeyID).Scan(&legacy)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !legacy.Valid) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return legacy.Int64, true, nil
}
