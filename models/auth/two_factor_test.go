// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later
package auth

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/test"
	"forgejo.org/modules/timeutil"
	"forgejo.org/modules/util"

	mc "code.forgejo.org/go-chi/cache"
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

type totpAttemptsCache struct {
	mc.Cache
	mu     sync.Mutex
	values map[string]any
	ttl    int64
	putErr error
}

func (c *totpAttemptsCache) Get(key string) any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.values[key]
}

func (c *totpAttemptsCache) Put(key string, value any, ttl int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.putErr != nil {
		return c.putErr
	}
	c.values[key], c.ttl = value, ttl
	return nil
}

func mockTOTPAttempts(t *testing.T) *totpAttemptsCache {
	t.Helper()
	c := &totpAttemptsCache{values: map[string]any{}}
	t.Cleanup(test.MockVariableValue(&getTOTPAttemptsCache, func() mc.Cache { return c }))
	return c
}

func TestValidateAndConsumeTOTP(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	mockTOTPAttempts(t)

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
		mockTOTPAttempts(t)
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
		ok, err := twoFactor.ValidateAndConsumeTOTP(t.Context(), passcode, TOTPUseSignIn)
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

func TestTOTPAttemptLimit(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	const uid = 44
	key, err := totp.Generate(totp.GenerateOpts{SecretSize: 40, Issuer: "forgejo-test", AccountName: "user44"})
	require.NoError(t, err)
	now := time.Date(2026, 12, 24, 12, 0, 10, 0, time.UTC)
	timeutil.MockSet(now)
	defer timeutil.MockUnset()
	code, err := totp.GenerateCode(key.Secret(), now)
	require.NoError(t, err)
	nextCode, err := totp.GenerateCode(key.Secret(), now.Add(30*time.Second))
	require.NoError(t, err)

	setup := func(t *testing.T) (*totpAttemptsCache, func(passcode string, use TOTPUse) (bool, error)) {
		_, err := db.GetEngine(t.Context()).Where("uid = ?", uid).Delete(new(TwoFactor))
		require.NoError(t, err)
		require.NoError(t, NewTwoFactor(t.Context(), &TwoFactor{UID: uid}, key.Secret()))
		return mockTOTPAttempts(t), func(passcode string, use TOTPUse) (bool, error) {
			return unittest.AssertExistsAndLoadBean(t, &TwoFactor{UID: uid}).ValidateAndConsumeTOTP(t.Context(), passcode, use)
		}
	}
	const wrong = "0000000"
	assertResult := func(t *testing.T, expected bool) func(bool, error) {
		t.Helper()
		return func(ok bool, err error) {
			t.Helper()
			require.NoError(t, err)
			assert.Equal(t, expected, ok)
		}
	}
	assertLimited := func(t *testing.T) func(bool, error) {
		t.Helper()
		return func(ok bool, err error) {
			t.Helper()
			require.ErrorIs(t, err, ErrTooManyTOTPAttempts)
			require.ErrorIs(t, err, util.ErrInvalidArgument)
			assert.False(t, ok)
		}
	}

	t.Run("Concurrent", func(t *testing.T) {
		attempts, validate := setup(t)
		twoFactor := unittest.AssertExistsAndLoadBean(t, &TwoFactor{UID: uid})
		var refused, limited atomic.Int32
		var wg sync.WaitGroup
		for range 20 {
			wg.Go(func() {
				ok, err := twoFactor.ValidateAndConsumeTOTP(t.Context(), wrong, TOTPUseSignIn)
				assert.False(t, ok)
				if errors.Is(err, ErrTooManyTOTPAttempts) {
					limited.Add(1)
				} else if assert.NoError(t, err) {
					refused.Add(1)
				}
			})
		}
		wg.Wait()
		assert.EqualValues(t, 5, refused.Load())
		assert.EqualValues(t, 15, limited.Load())
		assert.EqualValues(t, 15*60, attempts.ttl)

		assertLimited(t)(validate(code, TOTPUseSignIn))
		clear(attempts.values)
		assertResult(t, true)(validate(code, TOTPUseSignIn))
	})

	t.Run("CorrectCodeDoesNotReset", func(t *testing.T) {
		_, validate := setup(t)
		for range 4 {
			assertResult(t, false)(validate(wrong, TOTPUseSignIn))
		}
		assertResult(t, true)(validate(code, TOTPUseSignIn))
		assertResult(t, false)(validate(wrong, TOTPUseSignIn))
		assertLimited(t)(validate(nextCode, TOTPUseSignIn))
	})

	t.Run("CorrectCodeKeepsExpiry", func(t *testing.T) {
		attempts, validate := setup(t)
		defer timeutil.MockSet(now)
		assertResult(t, false)(validate(wrong, TOTPUseSignIn))
		assert.EqualValues(t, 900, attempts.ttl)

		later := now.Add(10 * time.Minute)
		timeutil.MockSet(later)
		code, err := totp.GenerateCode(key.Secret(), later)
		require.NoError(t, err)
		assertResult(t, true)(validate(code, TOTPUseSignIn))
		assert.EqualValues(t, 300, attempts.ttl)
		assertResult(t, false)(validate(code, TOTPUseSignIn))
		assert.EqualValues(t, 300, attempts.ttl)
		assertResult(t, false)(validate(wrong, TOTPUseSignIn))
		assert.EqualValues(t, 900, attempts.ttl)
	})

	t.Run("NotCounted", func(t *testing.T) {
		_, validate := setup(t)
		assertResult(t, true)(validate(code, TOTPUseSignIn))
		for range 10 {
			assertResult(t, false)(validate(code, TOTPUseSignIn))
			assertResult(t, false)(validate("", TOTPUseSignIn))
		}
		assertResult(t, true)(validate(nextCode, TOTPUseSignIn))
	})

	t.Run("SeparateRecovery", func(t *testing.T) {
		for limited, other := range map[TOTPUse]TOTPUse{TOTPUseSignIn: TOTPUseRecovery, TOTPUseRecovery: TOTPUseSignIn} {
			_, validate := setup(t)
			for range 5 {
				assertResult(t, false)(validate(wrong, limited))
			}
			assertLimited(t)(validate(code, limited))
			assertResult(t, true)(validate(code, other))
		}
	})

	t.Run("CacheUnavailable", func(t *testing.T) {
		attempts, validate := setup(t)
		attempts.putErr = errors.New("cache unavailable")
		for _, passcode := range []string{wrong, code} {
			ok, err := validate(passcode, TOTPUseSignIn)
			require.ErrorContains(t, err, "cache unavailable")
			require.NotErrorIs(t, err, util.ErrInvalidArgument)
			assert.False(t, ok)
		}
		assert.Empty(t, unittest.AssertExistsAndLoadBean(t, &TwoFactor{UID: uid}).LastUsedPasscode)
	})
}
