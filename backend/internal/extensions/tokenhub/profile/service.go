package profile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	maxPhoneRunes   = 32
	maxCompanyRunes = 120
)

type UpdateRequest struct {
	Username                       *string
	AvatarURL                      *string
	BalanceNotifyEnabled           *bool
	BalanceNotifyThreshold         *float64
	Phone                          *string
	Company                        *string
	PreferredLanguage              *string
	UITheme                        *string
	CallAnomalyNotifyEnabled       *bool
	RechargeNotifyEnabled          *bool
	ModelPriceNotifyEnabled        *bool
	SystemMaintenanceNotifyEnabled *bool
	APISecurityNotifyEnabled       *bool
}

type Service struct {
	db   *sql.DB
	core *coreservice.UserService
}

func NewService(db *sql.DB, core *coreservice.UserService) *Service {
	return &Service{db: db, core: core}
}

func (s *Service) Get(ctx context.Context, userID int64) (*coreservice.User, error) {
	user, err := s.core.GetProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if s == nil || s.db == nil {
		return user, nil
	}
	var profile userProfile
	err = s.db.QueryRowContext(ctx, `
		SELECT phone, company, preferred_language, ui_theme,
			call_anomaly_notify_enabled, recharge_notify_enabled,
			model_price_notify_enabled, system_maintenance_notify_enabled,
			api_security_notify_enabled, terms_confirmed_at,
			privacy_confirmed_at, platform_spec_confirmed_at
		FROM tokenhub_user_profiles WHERE user_id = $1
	`, userID).Scan(
		&profile.phone, &profile.company, &profile.preferredLanguage, &profile.uiTheme,
		&profile.callAnomalyNotifyEnabled, &profile.rechargeNotifyEnabled,
		&profile.modelPriceNotifyEnabled, &profile.systemMaintenanceNotifyEnabled,
		&profile.apiSecurityNotifyEnabled, &profile.termsConfirmedAt,
		&profile.privacyConfirmedAt, &profile.platformSpecConfirmedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return user, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get tokenhub user profile: %w", err)
	}
	applyProfile(user, profile)
	return user, nil
}

func (s *Service) Update(ctx context.Context, userID int64, request UpdateRequest) (*coreservice.User, error) {
	current, err := s.Get(ctx, userID)
	if err != nil {
		return nil, err
	}

	profile, err := profileFromUser(current, request)
	if err != nil {
		return nil, err
	}
	coreRequest := coreservice.UpdateProfileRequest{
		Username: request.Username, AvatarURL: request.AvatarURL,
		BalanceNotifyEnabled:   request.BalanceNotifyEnabled,
		BalanceNotifyThreshold: request.BalanceNotifyThreshold,
	}
	if hasCoreUpdate(request) {
		if _, err := s.core.UpdateProfile(ctx, userID, coreRequest); err != nil {
			return nil, err
		}
	}
	if hasExtensionUpdate(request) {
		if err := s.persist(ctx, userID, profile); err != nil {
			return nil, err
		}
	}
	return s.Get(ctx, userID)
}

func (s *Service) ConfirmAgreement(ctx context.Context, userID int64, document string) (*coreservice.User, error) {
	current, err := s.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	profile, err := profileFromUser(current, UpdateRequest{})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	switch normalizeAgreement(document) {
	case "terms":
		profile.termsConfirmedAt = sql.NullTime{Time: now, Valid: true}
	case "privacy":
		profile.privacyConfirmedAt = sql.NullTime{Time: now, Valid: true}
	case "platform_spec":
		profile.platformSpecConfirmedAt = sql.NullTime{Time: now, Valid: true}
	case "all":
		confirmed := sql.NullTime{Time: now, Valid: true}
		profile.termsConfirmedAt, profile.privacyConfirmedAt, profile.platformSpecConfirmedAt = confirmed, confirmed, confirmed
	default:
		return nil, infraerrors.BadRequest("AGREEMENT_DOCUMENT_INVALID", "agreement document is invalid")
	}
	if err := s.persist(ctx, userID, profile); err != nil {
		return nil, err
	}
	return s.Get(ctx, userID)
}

type userProfile struct {
	phone, company, preferredLanguage, uiTheme string
	callAnomalyNotifyEnabled                   bool
	rechargeNotifyEnabled                      bool
	modelPriceNotifyEnabled                    bool
	systemMaintenanceNotifyEnabled             bool
	apiSecurityNotifyEnabled                   bool
	termsConfirmedAt                           sql.NullTime
	privacyConfirmedAt                         sql.NullTime
	platformSpecConfirmedAt                    sql.NullTime
}

func profileFromUser(user *coreservice.User, request UpdateRequest) (userProfile, error) {
	if user == nil {
		return userProfile{}, coreservice.ErrUserNotFound
	}
	profile := userProfile{
		phone: user.Phone, company: user.Company,
		preferredLanguage: user.PreferredLanguage, uiTheme: user.UITheme,
		callAnomalyNotifyEnabled:       user.CallAnomalyNotifyEnabled,
		rechargeNotifyEnabled:          user.RechargeNotifyEnabled,
		modelPriceNotifyEnabled:        user.ModelPriceNotifyEnabled,
		systemMaintenanceNotifyEnabled: user.SystemMaintenanceNotifyEnabled,
		apiSecurityNotifyEnabled:       user.APISecurityNotifyEnabled,
	}
	profile.termsConfirmedAt = nullableTime(user.TermsConfirmedAt)
	profile.privacyConfirmedAt = nullableTime(user.PrivacyConfirmedAt)
	profile.platformSpecConfirmedAt = nullableTime(user.PlatformSpecConfirmedAt)

	var err error
	if request.Phone != nil {
		profile.phone, err = normalizeText(*request.Phone, maxPhoneRunes, "PROFILE_PHONE_INVALID", "phone is too long")
		if err != nil {
			return userProfile{}, err
		}
	}
	if request.Company != nil {
		profile.company, err = normalizeText(*request.Company, maxCompanyRunes, "PROFILE_COMPANY_INVALID", "company is too long")
		if err != nil {
			return userProfile{}, err
		}
	}
	if request.PreferredLanguage != nil {
		profile.preferredLanguage = normalizeLanguage(*request.PreferredLanguage)
	}
	if request.UITheme != nil {
		profile.uiTheme, err = normalizeTheme(*request.UITheme)
		if err != nil {
			return userProfile{}, err
		}
	}
	if request.CallAnomalyNotifyEnabled != nil {
		profile.callAnomalyNotifyEnabled = *request.CallAnomalyNotifyEnabled
	}
	if request.RechargeNotifyEnabled != nil {
		profile.rechargeNotifyEnabled = *request.RechargeNotifyEnabled
	}
	if request.ModelPriceNotifyEnabled != nil {
		profile.modelPriceNotifyEnabled = *request.ModelPriceNotifyEnabled
	}
	if request.SystemMaintenanceNotifyEnabled != nil {
		profile.systemMaintenanceNotifyEnabled = *request.SystemMaintenanceNotifyEnabled
	}
	if request.APISecurityNotifyEnabled != nil {
		profile.apiSecurityNotifyEnabled = *request.APISecurityNotifyEnabled
	}
	return profile, nil
}

func (s *Service) persist(ctx context.Context, userID int64, profile userProfile) (err error) {
	if s == nil || s.db == nil {
		return errors.New("tokenhub profile database is not configured")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO tokenhub_user_profiles (
			user_id, phone, company, preferred_language, ui_theme,
			call_anomaly_notify_enabled, recharge_notify_enabled,
			model_price_notify_enabled, system_maintenance_notify_enabled,
			api_security_notify_enabled, terms_confirmed_at, privacy_confirmed_at,
			platform_spec_confirmed_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NOW(),NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			phone=EXCLUDED.phone, company=EXCLUDED.company,
			preferred_language=EXCLUDED.preferred_language, ui_theme=EXCLUDED.ui_theme,
			call_anomaly_notify_enabled=EXCLUDED.call_anomaly_notify_enabled,
			recharge_notify_enabled=EXCLUDED.recharge_notify_enabled,
			model_price_notify_enabled=EXCLUDED.model_price_notify_enabled,
			system_maintenance_notify_enabled=EXCLUDED.system_maintenance_notify_enabled,
			api_security_notify_enabled=EXCLUDED.api_security_notify_enabled,
			terms_confirmed_at=EXCLUDED.terms_confirmed_at,
			privacy_confirmed_at=EXCLUDED.privacy_confirmed_at,
			platform_spec_confirmed_at=EXCLUDED.platform_spec_confirmed_at,
			updated_at=NOW()
	`, userID, profile.phone, profile.company, profile.preferredLanguage, profile.uiTheme,
		profile.callAnomalyNotifyEnabled, profile.rechargeNotifyEnabled,
		profile.modelPriceNotifyEnabled, profile.systemMaintenanceNotifyEnabled,
		profile.apiSecurityNotifyEnabled, nullTimeValue(profile.termsConfirmedAt),
		nullTimeValue(profile.privacyConfirmedAt), nullTimeValue(profile.platformSpecConfirmedAt))
	if err != nil {
		return fmt.Errorf("upsert tokenhub user profile: %w", err)
	}
	// Transitional rollback compatibility: keep the legacy columns current in
	// the same SQL transaction as the sidecar write.
	_, err = tx.ExecContext(ctx, `
		UPDATE users SET phone=$2, company=$3, preferred_language=$4, ui_theme=$5,
			call_anomaly_notify_enabled=$6, recharge_notify_enabled=$7,
			model_price_notify_enabled=$8, system_maintenance_notify_enabled=$9,
			api_security_notify_enabled=$10, terms_confirmed_at=$11,
			privacy_confirmed_at=$12, platform_spec_confirmed_at=$13, updated_at=NOW()
		WHERE id=$1 AND deleted_at IS NULL
	`, userID, profile.phone, profile.company, profile.preferredLanguage, profile.uiTheme,
		profile.callAnomalyNotifyEnabled, profile.rechargeNotifyEnabled,
		profile.modelPriceNotifyEnabled, profile.systemMaintenanceNotifyEnabled,
		profile.apiSecurityNotifyEnabled, nullTimeValue(profile.termsConfirmedAt),
		nullTimeValue(profile.privacyConfirmedAt), nullTimeValue(profile.platformSpecConfirmedAt))
	if err != nil {
		return fmt.Errorf("dual-write legacy user profile: %w", err)
	}
	return tx.Commit()
}

func applyProfile(user *coreservice.User, profile userProfile) {
	user.Phone, user.Company = profile.phone, profile.company
	user.PreferredLanguage, user.UITheme = profile.preferredLanguage, profile.uiTheme
	user.CallAnomalyNotifyEnabled = profile.callAnomalyNotifyEnabled
	user.RechargeNotifyEnabled = profile.rechargeNotifyEnabled
	user.ModelPriceNotifyEnabled = profile.modelPriceNotifyEnabled
	user.SystemMaintenanceNotifyEnabled = profile.systemMaintenanceNotifyEnabled
	user.APISecurityNotifyEnabled = profile.apiSecurityNotifyEnabled
	user.TermsConfirmedAt = timePointer(profile.termsConfirmedAt)
	user.PrivacyConfirmedAt = timePointer(profile.privacyConfirmedAt)
	user.PlatformSpecConfirmedAt = timePointer(profile.platformSpecConfirmedAt)
}

func hasCoreUpdate(r UpdateRequest) bool {
	return r.Username != nil || r.AvatarURL != nil || r.BalanceNotifyEnabled != nil || r.BalanceNotifyThreshold != nil
}

func hasExtensionUpdate(r UpdateRequest) bool {
	return r.Phone != nil || r.Company != nil || r.PreferredLanguage != nil || r.UITheme != nil ||
		r.CallAnomalyNotifyEnabled != nil || r.RechargeNotifyEnabled != nil || r.ModelPriceNotifyEnabled != nil ||
		r.SystemMaintenanceNotifyEnabled != nil || r.APISecurityNotifyEnabled != nil
}

func normalizeText(raw string, max int, code, message string) (string, error) {
	value := strings.TrimSpace(raw)
	if len([]rune(value)) > max {
		return "", infraerrors.BadRequest(code, message)
	}
	return value, nil
}

func normalizeLanguage(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "en", "en-us", "english":
		return "en-US"
	default:
		return "zh-CN"
	}
}

func normalizeTheme(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "system":
		return "system", nil
	case "light":
		return "light", nil
	case "dark":
		return "dark", nil
	default:
		return "", infraerrors.BadRequest("PROFILE_THEME_INVALID", "theme is invalid")
	}
}

func normalizeAgreement(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "terms", "term", "tos", "service_terms":
		return "terms"
	case "privacy", "privacy_policy":
		return "privacy"
	case "platform", "platform_spec", "platform_usage", "usage_spec":
		return "platform_spec"
	case "all":
		return "all"
	default:
		return ""
	}
}

func nullableTime(value *time.Time) sql.NullTime {
	if value == nil {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: *value, Valid: true}
}

func timePointer(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	v := value.Time
	return &v
}

func nullTimeValue(value sql.NullTime) any {
	if !value.Valid {
		return nil
	}
	return value.Time
}
