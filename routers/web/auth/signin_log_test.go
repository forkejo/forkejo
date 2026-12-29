// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package auth

import (
	"testing"
	"time"

	user_model "forgejo.org/models/user"
	"forgejo.org/modules/log"
	"forgejo.org/modules/test"
	"forgejo.org/services/auth/source/db"
	"forgejo.org/services/contexttest"

	"github.com/stretchr/testify/assert"
)

func TestLogFailedSignIn(t *testing.T) {
	lc, cleanup := test.NewLogChecker(log.DEFAULT, log.WARN)
	defer cleanup()

	for _, tc := range []struct {
		name     string
		err      error
		expected string
	}{
		{
			name:     " user2 ",
			err:      db.ErrUserPasswordInvalid{UID: 2, Name: "user2"},
			expected: `Failed authentication attempt for user2 from 192.0.2.5:12345: user's password is invalid [uid: 2, name: user2]`,
		},
		{
			name:     "nobody\nforged",
			err:      user_model.ErrUserNotExist{Name: "nobody\nforged"},
			expected: `Failed authentication attempt for nobody\nforged from 192.0.2.5:12345: user does not exist [uid: 0, name: "nobody\nforged"]`,
		},
		{
			name:     "a@example.com\nforged",
			err:      user_model.ErrEmailAddressNotExist{Email: "a@example.com\nforged"},
			expected: `Failed authentication attempt for a@example.com\nforged from 192.0.2.5:12345: Email address does not exist [email: "a@example.com\nforged"]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := contexttest.MockContext(t, "/user/login")
			ctx.Req.RemoteAddr = "192.0.2.5:12345"

			lc.StopMark(tc.expected)
			logFailedSignIn(ctx, tc.name, tc.err)
			_, logged := lc.Check(5 * time.Second)
			assert.True(t, logged)
		})
	}
}
