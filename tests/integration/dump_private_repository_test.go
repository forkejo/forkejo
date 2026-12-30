// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/url"
	"path/filepath"
	"testing"

	auth_model "forgejo.org/models/auth"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/structs"
	"forgejo.org/modules/test"
	"forgejo.org/services/migrations"
	migrations_allowlist "forgejo.org/services/migrations/allowlist"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDumpRestoreKeepsVisibility(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, _ *url.URL) {
		defer test.MockVariableValueWithReset(&setting.Migrations.AllowLocalNetworks, true, func() { require.NoError(t, migrations_allowlist.Init()) })()
		defer test.MockVariableValue(&setting.Migrations.AllowUnencrypted, true)()
		defer test.MockVariableValue(&setting.AppVer, "1.16.0")() // the SDK can't parse the version of a test build

		token := getUserToken(t, "user1", auth_model.AccessTokenScopeReadRepository, auth_model.AccessTokenScopeReadMisc)
		for _, testCase := range []struct {
			owner, name string
			isPrivate   bool
		}{
			{"user2", "repo1", false},
			{"user2", "repo2", true},
			{"limited_org", "public_repo_on_limited_org", true},
			{"privated_org", "public_repo_on_private_org", true},
		} {
			t.Run(testCase.name, func(t *testing.T) {
				repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{OwnerName: testCase.owner, Name: testCase.name})

				dumpPath := t.TempDir()
				require.NoError(t, migrations.DumpRepository(t.Context(), dumpPath, repo.OwnerName, migrations.MigrateOptions{
					GitServiceType: structs.GiteaService,
					CloneAddr:      repo.CloneLink().HTTPS,
					AuthToken:      token,
					RepoName:       repo.Name,
				}))
				require.NoError(t, migrations.RestoreRepository(t.Context(), filepath.Join(dumpPath, repo.OwnerName, repo.Name), "user2", "restored-"+testCase.name, nil, false))

				restored := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{OwnerName: "user2", Name: "restored-" + testCase.name})
				assert.Equal(t, testCase.isPrivate, restored.IsPrivate)
			})
		}
	})
}
