package finance

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidatePINRejectsWeakValues(t *testing.T) {
	for _, pin := range []string{"", "12345", "1234567", "abcdef", "000000", "111111", "123456", "654321", "012345", "112233"} {
		t.Run(pin, func(t *testing.T) {
			require.ErrorIs(t, validatePIN(pin), ErrPaymentPasswordWeak)
		})
	}
	require.NoError(t, validatePIN("284739"))
}

func TestArgon2IDPINHashUsesRandomSaltAndPepper(t *testing.T) {
	pepper := []byte("01234567890123456789012345678901")
	first, err := hashPIN("284739", pepper)
	require.NoError(t, err)
	second, err := hashPIN("284739", pepper)
	require.NoError(t, err)

	require.NotEqual(t, first, second)
	require.Contains(t, first, "$argon2id$v=19$")
	require.True(t, verifyPIN("284739", first, pepper))
	require.False(t, verifyPIN("927461", first, pepper))
	require.False(t, verifyPIN("284739", first, []byte("different-pepper-different-value!")))
	require.False(t, verifyPIN("284739", "$argon2id$invalid", pepper))
}
