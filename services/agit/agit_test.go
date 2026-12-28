// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package agit

import (
	"testing"

	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m)
}

func TestUserNameChangedMigratedPullRequest(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
	require.NoError(t, pr.LoadIssue(t.Context()))
	poster := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: pr.Issue.PosterID})

	for headBranch, expected := range map[string]string{
		poster.LowerName + "/topic": "new-name/topic",
		"fork-owner/topic":          "fork-owner/topic",
	} {
		pr.Flow, pr.HeadBranch = issues_model.PullRequestFlowAGit, headBranch
		require.NoError(t, pr.UpdateCols(t.Context(), "flow", "head_branch"))
		require.NoError(t, UserNameChanged(t.Context(), poster, "New-Name"))
		assert.Equal(t, expected, unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID}).HeadBranch)
	}
}
