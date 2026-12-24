// Copyright 2017 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"strings"

	"forgejo.org/models/db"
	"forgejo.org/modules/cache"
	"forgejo.org/modules/keying"
	"forgejo.org/modules/log"
	"forgejo.org/modules/sync"
	"forgejo.org/modules/timeutil"
	"forgejo.org/modules/util"

	"github.com/pquerna/otp/hotp"
	"golang.org/x/crypto/pbkdf2"
	"xorm.io/builder"
)

//
// Two-factor authentication
//

// ErrTwoFactorNotEnrolled indicates that a user is not enrolled in two-factor authentication.
type ErrTwoFactorNotEnrolled struct {
	UID int64
}

// IsErrTwoFactorNotEnrolled checks if an error is a ErrTwoFactorNotEnrolled.
func IsErrTwoFactorNotEnrolled(err error) bool {
	_, ok := err.(ErrTwoFactorNotEnrolled)
	return ok
}

func (err ErrTwoFactorNotEnrolled) Error() string {
	return fmt.Sprintf("user not enrolled in 2FA [uid: %d]", err.UID)
}

// Unwrap unwraps this as a ErrNotExist err
func (err ErrTwoFactorNotEnrolled) Unwrap() error {
	return util.ErrNotExist
}

// ErrTooManyTOTPAttempts is returned for every passcode after too many wrong ones.
var ErrTooManyTOTPAttempts = util.NewInvalidArgumentErrorf("too many failed OTP attempts, try again later")

const (
	totpMaxAttempts = 5
	totpAttemptsTTL = 15 * 60 // seconds
)

// TOTPUse separates the attempts, so that someone who knows the password can't block the account recovery.
type TOTPUse string

const (
	TOTPUseSignIn   TOTPUse = "sign_in"
	TOTPUseRecovery TOTPUse = "recovery"
)

var (
	totpAttemptsMutexMap sync.MutexMap
	getTOTPAttemptsCache = cache.GetCache
)

// TwoFactor represents a two-factor authentication token.
type TwoFactor struct {
	ID               int64  `xorm:"pk autoincr"`
	UID              int64  `xorm:"UNIQUE"`
	Secret           []byte `xorm:"BLOB"`
	ScratchSalt      string
	ScratchHash      string
	LastUsedPasscode string             `xorm:"VARCHAR(10)"`
	CreatedUnix      timeutil.TimeStamp `xorm:"INDEX created"`
	UpdatedUnix      timeutil.TimeStamp `xorm:"INDEX updated"`
}

func init() {
	db.RegisterModel(new(TwoFactor))
}

// GenerateScratchToken recreates the scratch token the user is using.
func (t *TwoFactor) GenerateScratchToken() string {
	// these chars are specially chosen, avoid ambiguous chars like `0`, `O`, `1`, `I`.
	const base32Chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	token := base32.NewEncoding(base32Chars).WithPadding(base32.NoPadding).EncodeToString(util.CryptoRandomBytes(6))
	t.ScratchSalt = util.CryptoRandomString(util.RandomStringMedium)
	t.ScratchHash = HashToken(token, t.ScratchSalt)
	return token
}

// HashToken return the hashable salt
func HashToken(token, salt string) string {
	tempHash := pbkdf2.Key([]byte(token), []byte(salt), 10000, 50, sha256.New)
	return hex.EncodeToString(tempHash)
}

// VerifyScratchToken verifies if the specified scratch token is valid.
func (t *TwoFactor) VerifyScratchToken(token string) bool {
	if len(token) == 0 {
		return false
	}
	tempHash := HashToken(token, t.ScratchSalt)
	return subtle.ConstantTimeCompare([]byte(t.ScratchHash), []byte(tempHash)) == 1
}

// SetSecret sets the 2FA secret.
func (t *TwoFactor) SetSecret(secretString string) {
	t.Secret = keying.TOTP.Encrypt([]byte(secretString), keying.ColumnAndID("secret", t.ID))
}

// totpTimeStep returns the latest time step in the validity window that passcode belongs to.
func totpTimeStep(passcode, secret string, now timeutil.TimeStamp) (uint64, bool) {
	current := uint64(now) / 30
	for _, step := range []uint64{current + 1, current, current - 1} {
		if hotp.Validate(passcode, step, secret) {
			return step, true
		}
	}
	return 0, false
}

func storeTOTPAttempts(key string, attempts int, expires timeutil.TimeStamp) error {
	ttl := max(1, int64(expires-timeutil.TimeStampNow())) // 0 never expires
	if err := getTOTPAttemptsCache().Put(key, fmt.Sprintf("%d %d", attempts, expires), ttl); err != nil {
		// Not wrapped, because ServerError doesn't respond to network errors.
		return fmt.Errorf("unable to store the TOTP attempts: %v", err)
	}
	return nil
}

// ValidateAndConsumeTOTP returns whether passcode is valid and marks it as used.
// It refuses the last used passcode and all older ones (RFC 6238, section 5.2).
// After too many wrong passcodes it returns ErrTooManyTOTPAttempts for a while.
func (t *TwoFactor) ValidateAndConsumeTOTP(ctx context.Context, passcode string, use TOTPUse) (bool, error) {
	secret, err := keying.TOTP.Decrypt(t.Secret, keying.ColumnAndID("secret", t.ID))
	if err != nil {
		return false, err
	}
	passcode = strings.TrimSpace(passcode)
	if passcode == "" {
		// Clients that only send a password must not use up the attempts.
		return false, nil
	}

	attemptsKey := fmt.Sprintf("twofa_attempts_%s_%d", use, t.UID)
	defer totpAttemptsMutexMap.Lock(attemptsKey)()

	var attempts int
	var expires timeutil.TimeStamp
	cached, _ := getTOTPAttemptsCache().Get(attemptsKey).(string)
	_, _ = fmt.Sscanf(cached, "%d %d", &attempts, &expires)
	if attempts >= totpMaxAttempts {
		return false, ErrTooManyTOTPAttempts
	}
	// Counted before the check, so that nobody can guess while the cache is unavailable.
	now := timeutil.TimeStampNow()
	if err := storeTOTPAttempts(attemptsKey, attempts+1, now.Add(totpAttemptsTTL)); err != nil {
		return false, err
	}

	step, ok := totpTimeStep(passcode, string(secret), now)
	if !ok {
		if attempts+1 == totpMaxAttempts {
			log.Warn("Too many wrong TOTP passcodes for user %d (%s)", t.UID, use)
		}
		return false, nil
	}
	if attempts == 0 {
		expires = now.Add(totpAttemptsTTL)
	}
	if err := storeTOTPAttempts(attemptsKey, attempts, expires); err != nil {
		return false, err
	}
	if lastStep, ok := totpTimeStep(t.LastUsedPasscode, string(secret), now); ok && step <= lastStep {
		return false, nil
	}

	// Only succeeds if no other request used a passcode since t was loaded.
	count, err := db.GetEngine(ctx).ID(t.ID).
		Where(builder.Or(builder.IsNull{"last_used_passcode"}, builder.Eq{"last_used_passcode": t.LastUsedPasscode})).
		Cols("last_used_passcode").
		Update(&TwoFactor{LastUsedPasscode: passcode})
	if err != nil || count == 0 {
		return false, err
	}
	t.LastUsedPasscode = passcode
	return true, nil
}

// NewTwoFactor creates a new two-factor authentication token.
func NewTwoFactor(ctx context.Context, t *TwoFactor, secret string) error {
	return db.WithTx(ctx, func(ctx context.Context) error {
		sess := db.GetEngine(ctx)
		_, err := sess.Insert(t)
		if err != nil {
			return err
		}

		t.SetSecret(secret)
		_, err = sess.Cols("secret").ID(t.ID).Update(t)
		return err
	})
}

// UpdateTwoFactorScratchToken saves the scratch token of a two-factor authentication token.
func UpdateTwoFactorScratchToken(ctx context.Context, t *TwoFactor) error {
	_, err := db.GetEngine(ctx).ID(t.ID).Cols("scratch_salt", "scratch_hash").Update(t)
	return err
}

// GetTwoFactorByUID returns the two-factor authentication token associated with
// the user, if any.
func GetTwoFactorByUID(ctx context.Context, uid int64) (*TwoFactor, error) {
	twofa := &TwoFactor{}
	has, err := db.GetEngine(ctx).Where("uid=?", uid).Get(twofa)
	if err != nil {
		return nil, err
	} else if !has {
		return nil, ErrTwoFactorNotEnrolled{uid}
	}
	return twofa, nil
}

// HasTOTPByUID returns the TOTP authentication token associated with
// the user, if the user has TOTP enabled for their account.
func HasTOTPByUID(ctx context.Context, uid int64) (bool, error) {
	return db.GetEngine(ctx).Where("uid=?", uid).Exist(&TwoFactor{})
}

// DeleteTwoFactorByID deletes two-factor authentication token by given ID.
func DeleteTwoFactorByID(ctx context.Context, id, userID int64) error {
	cnt, err := db.GetEngine(ctx).ID(id).Delete(&TwoFactor{
		UID: userID,
	})
	if err != nil {
		return err
	} else if cnt != 1 {
		return ErrTwoFactorNotEnrolled{userID}
	}
	return nil
}
