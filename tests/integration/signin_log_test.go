// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"
	"time"

	"forgejo.org/modules/log"
	"forgejo.org/modules/test"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestFailedSignInLog(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	lc, cleanup := test.NewLogChecker(log.DEFAULT, log.WARN)
	defer cleanup()

	for name, expected := range map[string]string{
		"user2":          `Failed authentication attempt for user2 from `,
		"nobody\nforged": `Failed authentication attempt for nobody\nforged from `,
	} {
		lc.StopMark(expected)
		MakeRequest(t, NewRequestWithValues(t, "POST", "/user/login", map[string]string{
			"user_name": name,
			"password":  "wrong-password",
		}), http.StatusOK)
		_, logged := lc.Check(5 * time.Second)
		assert.True(t, logged, expected)
	}
}
