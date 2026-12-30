// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package migrations

import (
	"testing"

	base "forgejo.org/modules/migration"
	"forgejo.org/modules/structs"

	"github.com/stretchr/testify/assert"
)

func TestDumpHasUnknownVisibility(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		opts     base.MigrateOptions
		expected bool
	}{
		{"Service that tells it", base.MigrateOptions{GitServiceType: structs.ForgejoService, CloneAddr: "https://example.com/a/b", AuthToken: "token"}, false},
		{"Without credentials", base.MigrateOptions{GitServiceType: structs.PagureService, CloneAddr: "https://example.com/a/b"}, false},
		{"Token", base.MigrateOptions{GitServiceType: structs.PagureService, CloneAddr: "https://example.com/a/b", AuthToken: "token"}, true},
		{"Password", base.MigrateOptions{GitServiceType: structs.OneDevService, CloneAddr: "https://example.com/a/b", AuthUsername: "user", AuthPassword: "password"}, true},
		{"Credentials in the address", base.MigrateOptions{GitServiceType: structs.PlainGitService, CloneAddr: "https://user:password@example.com/a/b"}, true},
		{"Local path", base.MigrateOptions{GitServiceType: structs.PlainGitService, CloneAddr: "/srv/git/b.git"}, true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.expected, hasUnknownVisibility(testCase.opts))
		})
	}
}
