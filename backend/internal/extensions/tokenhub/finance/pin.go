package finance

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	argonTime    = uint32(3)
	argonMemory  = uint32(64 * 1024)
	argonThreads = uint8(2)
	argonKeyLen  = uint32(32)
)

var commonPINs = map[string]struct{}{
	"123456": {}, "654321": {}, "012345": {}, "543210": {}, "112233": {},
	"121212": {}, "123123": {}, "000123": {}, "520520": {}, "131452": {},
	"666666": {}, "888888": {}, "999999": {}, "258000": {}, "159753": {},
}

func validatePIN(pin string) error {
	if len(pin) != 6 {
		return ErrPaymentPasswordWeak
	}
	for i := range pin {
		if pin[i] < '0' || pin[i] > '9' {
			return ErrPaymentPasswordWeak
		}
	}
	allSame := true
	for i := 1; i < len(pin); i++ {
		if pin[i] != pin[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return ErrPaymentPasswordWeak
	}
	if _, blocked := commonPINs[pin]; blocked {
		return ErrPaymentPasswordWeak
	}
	ascending, descending := true, true
	for i := 1; i < len(pin); i++ {
		ascending = ascending && pin[i]-pin[i-1] == 1
		descending = descending && pin[i-1]-pin[i] == 1
	}
	if ascending || descending {
		return ErrPaymentPasswordWeak
	}
	return nil
}

func derivePepperedPIN(pepper []byte, pin string) []byte {
	mac := hmac.New(sha256.New, pepper)
	_, _ = mac.Write([]byte("tokenhub-payment-pin-v1:" + pin))
	return mac.Sum(nil)
}

func hashPIN(pin string, pepper []byte) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate payment pin salt: %w", err)
	}
	secret := derivePepperedPIN(pepper, pin)
	defer clear(secret)
	hash := argon2.IDKey(secret, salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	defer clear(hash)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash)), nil
}

func verifyPIN(pin, encoded string, pepper []byte) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false
	}
	var memory, timeCost uint64
	var threads uint64
	for _, item := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(item, "=", 2)
		if len(pair) != 2 {
			return false
		}
		value, err := strconv.ParseUint(pair[1], 10, 32)
		if err != nil {
			return false
		}
		switch pair[0] {
		case "m":
			memory = value
		case "t":
			timeCost = value
		case "p":
			threads = value
		default:
			return false
		}
	}
	if memory < 8*1024 || memory > 256*1024 || timeCost < 1 || timeCost > 10 || threads < 1 || threads > 8 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 64 {
		return false
	}
	secret := derivePepperedPIN(pepper, pin)
	defer clear(secret)
	got := argon2.IDKey(secret, salt, uint32(timeCost), uint32(memory), uint8(threads), uint32(len(want)))
	defer clear(got)
	return subtle.ConstantTimeCompare(got, want) == 1
}

func clear(value []byte) {
	for i := range value {
		value[i] = 0
	}
}
