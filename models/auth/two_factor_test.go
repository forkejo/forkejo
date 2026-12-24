// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later
package auth

import (
	"testing"
	"time"

	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/timeutil"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHasTwoFactorByUID(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	t.Run("No twofactor", func(t *testing.T) {
		ok, err := HasTwoFactorByUID(t.Context(), 2)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("WebAuthn credential", func(t *testing.T) {
		ok, err := HasTwoFactorByUID(t.Context(), 32)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("TOTP", func(t *testing.T) {
		ok, err := HasTwoFactorByUID(t.Context(), 24)
		require.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestNewTwoFactor(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	otpKey, err := totp.Generate(totp.GenerateOpts{
		SecretSize:  40,
		Issuer:      "forgejo-test",
		AccountName: "user2",
	})
	require.NoError(t, err)

	t.Run("Transaction failed", func(t *testing.T) {
		reset := unittest.SetFaultInjector(2)
		require.ErrorIs(t, NewTwoFactor(t.Context(), &TwoFactor{UID: 44}, otpKey.Secret()), unittest.ErrFaultInjected)
		reset()

		unittest.AssertExistsIf(t, false, &TwoFactor{UID: 44})
	})

	t.Run("Normal", func(t *testing.T) {
		reset := unittest.SetFaultInjector(4)
		require.NoError(t, NewTwoFactor(t.Context(), &TwoFactor{UID: 44}, otpKey.Secret()))
		reset()

		unittest.AssertExistsIf(t, true, &TwoFactor{UID: 44})
	})
}

func TestValidateAndConsumeTOTP(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	now := time.Date(2026, 12, 24, 12, 0, 10, 0, time.UTC)
	timeutil.MockSet(now)
	defer timeutil.MockUnset()

	const uid = 44
	load := func(t *testing.T) *TwoFactor {
		t.Helper()
		return unittest.AssertExistsAndLoadBean(t, &TwoFactor{UID: uid})
	}
	enroll := func(t *testing.T) (codeAt func(time.Duration) string) {
		t.Helper()
		_, err := db.GetEngine(t.Context()).Where("uid = ?", uid).Delete(new(TwoFactor))
		require.NoError(t, err)
		key, err := totp.Generate(totp.GenerateOpts{SecretSize: 40, Issuer: "forgejo-test", AccountName: "user44"})
		require.NoError(t, err)
		require.NoError(t, NewTwoFactor(t.Context(), &TwoFactor{UID: uid}, key.Secret()))
		return func(offset time.Duration) string {
			code, err := totp.GenerateCode(key.Secret(), now.Add(offset))
			require.NoError(t, err)
			return code
		}
	}
	assertTOTP := func(t *testing.T, expected bool, twoFactor *TwoFactor, passcode string) {
		t.Helper()
		ok, err := twoFactor.ValidateAndConsumeTOTP(t.Context(), passcode)
		require.NoError(t, err)
		assert.Equal(t, expected, ok)
	}

	t.Run("Once", func(t *testing.T) {
		code := enroll(t)(0)
		assertTOTP(t, true, load(t), code)
		assertTOTP(t, false, load(t), code)
		assertTOTP(t, false, load(t), code+" ")
		assertTOTP(t, false, load(t), " "+code)
	})

	t.Run("OnceWithWhitespace", func(t *testing.T) {
		code := enroll(t)(0)
		assertTOTP(t, true, load(t), " "+code+" ")
		assert.Equal(t, code, load(t).LastUsedPasscode)
		assertTOTP(t, false, load(t), code)
	})

	t.Run("OlderCode", func(t *testing.T) {
		codeAt := enroll(t)
		assertTOTP(t, true, load(t), codeAt(0))
		assertTOTP(t, true, load(t), codeAt(30*time.Second))
		assertTOTP(t, false, load(t), codeAt(0))
		assertTOTP(t, false, load(t), codeAt(-30*time.Second))
	})

	t.Run("Concurrent", func(t *testing.T) {
		codeAt := enroll(t)
		first, second := load(t), load(t)
		assertTOTP(t, true, first, codeAt(0))
		assertTOTP(t, false, second, codeAt(0))
		assertTOTP(t, false, second, codeAt(30*time.Second))
		assertTOTP(t, true, load(t), codeAt(30*time.Second))
	})

	t.Run("Window", func(t *testing.T) {
		for _, offset := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
			codeAt := enroll(t)
			assertTOTP(t, true, load(t), codeAt(offset))
		}
		codeAt := enroll(t)
		for _, passcode := range []string{codeAt(-60 * time.Second), codeAt(60 * time.Second), "", " ", "0000000"} {
			assertTOTP(t, false, load(t), passcode)
		}
		assert.Empty(t, load(t).LastUsedPasscode)
	})

	t.Run("NullColumn", func(t *testing.T) {
		code := enroll(t)(0)
		_, err := db.GetEngine(t.Context()).Exec("UPDATE two_factor SET last_used_passcode = NULL WHERE uid = ?", uid)
		require.NoError(t, err)
		assertTOTP(t, true, load(t), code)
		assertTOTP(t, false, load(t), code)
	})

	t.Run("StaleScratchTokenUpdate", func(t *testing.T) {
		code := enroll(t)(0)
		stale := load(t)
		assertTOTP(t, true, load(t), code)
		token := stale.GenerateScratchToken()
		require.NoError(t, UpdateTwoFactorScratchToken(t.Context(), stale))
		assert.True(t, load(t).VerifyScratchToken(token))
		assertTOTP(t, false, load(t), code)
	})
}
