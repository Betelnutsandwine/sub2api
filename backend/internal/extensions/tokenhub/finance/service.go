package finance

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	coreservice "github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
)

const (
	paymentCodeTTL      = 10 * time.Minute
	paymentCodeCooldown = time.Minute
	paymentLockDuration = 30 * time.Minute
)

type Service struct {
	db               *sql.DB
	redis            *redis.Client
	email            *coreservice.EmailService
	encryptor        coreservice.SecretEncryptor
	pepper           []byte
	keyReady         bool
	evidenceDir      string
	withdrawalsReady bool
	withdrawalMin    decimal.Decimal
	withdrawalMax    decimal.Decimal
	billingCache     *coreservice.BillingCacheService
	settings         *coreservice.SettingService
}

func NewService(db *sql.DB, rdb *redis.Client, cfg *config.Config, email *coreservice.EmailService, encryptor coreservice.SecretEncryptor, billingCache *coreservice.BillingCacheService, settings *coreservice.SettingService) *Service {
	service := &Service{db: db, redis: rdb, email: email, encryptor: encryptor, billingCache: billingCache, settings: settings}
	if cfg != nil && cfg.Totp.EncryptionKeyConfigured {
		if key, err := hex.DecodeString(strings.TrimSpace(cfg.Totp.EncryptionKey)); err == nil && len(key) == 32 {
			mac := hmac.New(sha256.New, key)
			_, _ = mac.Write([]byte("tokenhub-payment-password-pepper-v1"))
			service.pepper = mac.Sum(nil)
			service.keyReady = true
		}
	}
	service.evidenceDir = defaultEvidenceDir()
	service.withdrawalMin = decimal.NewFromInt(1)
	service.withdrawalMax = decimal.NewFromInt(50000)
	if cfg != nil {
		configuredDir := strings.TrimSpace(cfg.Finance.WithdrawalEvidenceDir)
		if configuredDir != "" && filepath.IsAbs(configuredDir) {
			service.evidenceDir = filepath.Clean(configuredDir)
			service.withdrawalsReady = cfg.Finance.WithdrawalEvidenceBackupReady
		}
		if value, err := decimal.NewFromString(strings.TrimSpace(cfg.Finance.WithdrawalMinAmount)); err == nil && value.IsPositive() {
			service.withdrawalMin = value
		}
		if value, err := decimal.NewFromString(strings.TrimSpace(cfg.Finance.WithdrawalMaxAmount)); err == nil && value.IsPositive() {
			service.withdrawalMax = value
		}
	}
	return service
}

func (s *Service) withdrawalExchangeRate(ctx context.Context) (decimal.Decimal, error) {
	if s == nil || s.settings == nil {
		return decimal.Zero, ErrWithdrawalRateUnavailable
	}
	value, err := s.settings.GetWithdrawalUSDToCNYRate(ctx)
	if err != nil {
		return decimal.Zero, ErrWithdrawalRateUnavailable
	}
	rate := decimal.NewFromFloat(value)
	if !rate.IsPositive() {
		return decimal.Zero, ErrWithdrawalRateUnavailable
	}
	return rate, nil
}

func (s *Service) requireWithdrawalEnabled(ctx context.Context) error {
	if s == nil || s.settings == nil || !s.settings.IsWithdrawalEnabled(ctx) {
		return ErrWithdrawalDisabled
	}
	return nil
}

func (s *Service) WithdrawalSettings(ctx context.Context) (WithdrawalSettings, error) {
	if s == nil || s.settings == nil {
		return WithdrawalSettings{}, ErrWithdrawalRateUnavailable
	}
	rate, err := s.settings.GetWithdrawalUSDToCNYRate(ctx)
	if err != nil {
		if errors.Is(err, coreservice.ErrSettingNotFound) {
			return WithdrawalSettings{Enabled: s.settings.IsWithdrawalEnabled(ctx), Currency: "CNY", WalletCurrency: "USD", ExchangeRate: money(decimal.Zero)}, nil
		}
		return WithdrawalSettings{}, err
	}
	return WithdrawalSettings{Enabled: s.settings.IsWithdrawalEnabled(ctx), Currency: "CNY", WalletCurrency: "USD", ExchangeRate: money(decimal.NewFromFloat(rate))}, nil
}

func (s *Service) UpdateWithdrawalSettings(ctx context.Context, enabled bool, exchangeRate float64) (WithdrawalSettings, error) {
	if s == nil || s.settings == nil {
		return WithdrawalSettings{}, ErrWithdrawalRateUnavailable
	}
	if err := s.settings.SetWithdrawalSettings(ctx, enabled, exchangeRate); err != nil {
		return WithdrawalSettings{}, err
	}
	return s.WithdrawalSettings(ctx)
}

func (s *Service) invalidateBalanceCache(ctx context.Context, userID int64) {
	if s != nil && s.billingCache != nil {
		_ = s.billingCache.InvalidateUserBalance(context.WithoutCancel(ctx), userID)
	}
}

// InvalidateBalanceCache lets sibling TokenHub extension domains invalidate
// the compatibility balance cache after posting wallet journals.
func (s *Service) InvalidateBalanceCache(ctx context.Context, userID int64) {
	s.invalidateBalanceCache(ctx, userID)
}

func defaultEvidenceDir() string {
	base, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "tokenhub", "private", "withdrawal-evidence")
}

func (s *Service) requireKey() error {
	if s == nil || s.db == nil || !s.keyReady || len(s.pepper) != sha256.Size || s.encryptor == nil {
		return ErrFinanceKeyRequired
	}
	return nil
}

func (s *Service) requireWithdrawalsReady() error {
	if err := s.requireKey(); err != nil {
		return err
	}
	if !s.withdrawalsReady || strings.TrimSpace(s.evidenceDir) == "" || !filepath.IsAbs(s.evidenceDir) {
		return ErrWithdrawalNotReady
	}
	return nil
}

func (s *Service) Status(ctx context.Context, userID int64) (PaymentPasswordStatus, error) {
	var status PaymentPasswordStatus
	var credentialStatus string
	var lockedUntil, resetAt sql.NullTime
	err := s.db.QueryRowContext(ctx, `
		SELECT status, locked_until, reset_at
		FROM tokenhub_payment_credentials WHERE user_id = $1
	`, userID).Scan(&credentialStatus, &lockedUntil, &resetAt)
	if errors.Is(err, sql.ErrNoRows) {
		return status, nil
	}
	if err != nil {
		return status, err
	}
	status.IsSet, status.Status = true, credentialStatus
	if credentialStatus == "locked" && lockedUntil.Valid && lockedUntil.Time.After(time.Now()) {
		status.IsLocked = true
		value := lockedUntil.Time
		status.LockedUntil = &value
	}
	if resetAt.Valid {
		allocation := resetAt.Time.Add(time.Hour)
		withdrawal := resetAt.Time.Add(24 * time.Hour)
		if allocation.After(time.Now()) {
			status.AllocationCooldownUntil = &allocation
		}
		if withdrawal.After(time.Now()) {
			status.WithdrawalCooldownUntil = &withdrawal
		}
	}
	return status, nil
}

func (s *Service) currentEmailAndVersion(ctx context.Context, userID int64) (string, int, bool, error) {
	var email string
	if err := s.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&email); err != nil {
		return "", 0, false, err
	}
	var version int
	err := s.db.QueryRowContext(ctx, `SELECT credential_version FROM tokenhub_payment_credentials WHERE user_id = $1`, userID).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return strings.ToLower(strings.TrimSpace(email)), 0, false, nil
	}
	return strings.ToLower(strings.TrimSpace(email)), version, err == nil, err
}

func purposeName(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "set":
		return "payment_password:set", true
	case "change":
		return "payment_password:change", true
	case "reset":
		return "payment_password:reset", true
	default:
		return "", false
	}
}

func (s *Service) SendPaymentCode(ctx context.Context, userID int64, requestedPurpose, ip string) error {
	if err := s.requireKey(); err != nil {
		return err
	}
	purpose, ok := purposeName(requestedPurpose)
	if !ok {
		return ErrPaymentPurposeInvalid
	}
	email, version, exists, err := s.currentEmailAndVersion(ctx, userID)
	if err != nil {
		return err
	}
	if email == "" {
		return coreservice.ErrEmailNotConfigured
	}
	if purpose == "payment_password:set" && exists {
		return ErrPaymentPasswordAlreadySet
	}
	if purpose != "payment_password:set" && !exists {
		return ErrPaymentPasswordNotSet
	}
	emailDigest := s.emailDigest(email)
	key := fmt.Sprintf("tokenhub:finance:otp:%d:%s:%s:%d", userID, emailDigest, purpose, version)
	cooldownKey := key + ":cooldown"
	set, err := s.redis.SetNX(ctx, cooldownKey, "1", paymentCodeCooldown).Result()
	if err != nil {
		return err
	}
	if !set {
		return ErrPaymentCodeTooFrequent
	}
	dailyKey := fmt.Sprintf("tokenhub:finance:otp:daily:%d:%s", userID, time.Now().UTC().Format("20060102"))
	daily, err := s.redis.Incr(ctx, dailyKey).Result()
	if err != nil {
		_ = s.redis.Del(ctx, cooldownKey).Err()
		return err
	}
	if daily == 1 {
		_ = s.redis.Expire(ctx, dailyKey, 25*time.Hour).Err()
	}
	if daily > 5 {
		return ErrPaymentCodeDailyLimit
	}
	ipKey := "tokenhub:finance:otp:ip:" + s.emailDigest(strings.TrimSpace(ip))
	ipCount, err := s.redis.Incr(ctx, ipKey).Result()
	if err != nil {
		return err
	}
	if ipCount == 1 {
		_ = s.redis.Expire(ctx, ipKey, time.Hour).Err()
	}
	if ipCount > 20 {
		return ErrPaymentCodeTooFrequent
	}
	code, err := secureSixDigits()
	if err != nil {
		return err
	}
	codeHash := s.codeHMAC(key, code)
	if err = s.redis.HSet(ctx, key, "hash", codeHash, "attempts", 0).Err(); err != nil {
		return err
	}
	if err = s.redis.Expire(ctx, key, paymentCodeTTL).Err(); err != nil {
		return err
	}
	subject := "TokenHub 支付密码验证码"
	body := "<p>您正在进行支付密码安全操作，验证码为：</p><p style=\"font-size:24px;font-weight:700;letter-spacing:4px\">" + html.EscapeString(code) + "</p><p>验证码 10 分钟内有效，请勿告知他人。</p>"
	if err = s.email.SendEmail(ctx, email, subject, body); err != nil {
		_ = s.redis.Del(ctx, key, cooldownKey).Err()
		return err
	}
	return nil
}

func secureSixDigits() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func (s *Service) emailDigest(value string) string {
	mac := hmac.New(sha256.New, s.pepper)
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil)[:12])
}

func (s *Service) codeHMAC(key, code string) string {
	mac := hmac.New(sha256.New, s.pepper)
	_, _ = mac.Write([]byte(key + ":" + code))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) consumePaymentCode(ctx context.Context, userID int64, requestedPurpose, code string, version int) error {
	purpose, ok := purposeName(requestedPurpose)
	if !ok {
		return ErrPaymentPurposeInvalid
	}
	email, currentVersion, _, err := s.currentEmailAndVersion(ctx, userID)
	if err != nil {
		return err
	}
	if currentVersion != version {
		return ErrPaymentCodeInvalid
	}
	key := fmt.Sprintf("tokenhub:finance:otp:%d:%s:%s:%d", userID, s.emailDigest(email), purpose, version)
	for retries := 0; retries < 5; retries++ {
		err = s.redis.Watch(ctx, func(tx *redis.Tx) error {
			values, readErr := tx.HMGet(ctx, key, "hash", "attempts").Result()
			if readErr != nil || len(values) != 2 || values[0] == nil {
				return ErrPaymentCodeInvalid
			}
			stored, _ := values[0].(string)
			attempts := 0
			if raw, ok := values[1].(string); ok {
				_, _ = fmt.Sscanf(raw, "%d", &attempts)
			}
			if attempts >= 5 {
				return ErrPaymentCodeAttempts
			}
			if !hmac.Equal([]byte(stored), []byte(s.codeHMAC(key, strings.TrimSpace(code)))) {
				_, pipeErr := tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
					pipe.HIncrBy(ctx, key, "attempts", 1)
					return nil
				})
				if pipeErr != nil {
					return pipeErr
				}
				if attempts+1 >= 5 {
					return ErrPaymentCodeAttempts
				}
				return ErrPaymentCodeInvalid
			}
			_, pipeErr := tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.Del(ctx, key)
				return nil
			})
			return pipeErr
		}, key)
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
	}
	return ErrPaymentCodeInvalid
}
