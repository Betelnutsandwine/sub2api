package auth

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/extension"
)

type LoginObserver struct {
	db *sql.DB
}

func NewLoginObserver(db *sql.DB) *LoginObserver {
	return &LoginObserver{db: db}
}

func (o *LoginObserver) ObserveLogin(ctx context.Context, event extension.LoginEvent) error {
	if o == nil || o.db == nil || event.UserID <= 0 {
		return nil
	}
	loginAt := event.LoginAt
	if loginAt.IsZero() {
		loginAt = time.Now().UTC()
	}
	status := strings.TrimSpace(event.Metadata["status"])
	if status == "" {
		status = "success"
	}
	_, err := o.db.ExecContext(ctx, `
		INSERT INTO user_login_records
			(user_id, login_at, device, region, ip_address, user_agent, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, event.UserID, loginAt,
		truncate(strings.TrimSpace(event.Metadata["device"]), 120),
		truncate(strings.TrimSpace(event.Metadata["region"]), 120),
		truncate(strings.TrimSpace(event.IP), 64),
		strings.TrimSpace(event.UserAgent),
		truncate(status, 32),
	)
	if err != nil {
		return err
	}
	_, _ = o.db.ExecContext(ctx, `
		DELETE FROM user_login_records
		WHERE user_id = $1 AND id NOT IN (
			SELECT id FROM user_login_records
			WHERE user_id = $1 ORDER BY login_at DESC, id DESC LIMIT 50
		)
	`, event.UserID)
	return nil
}

func truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
