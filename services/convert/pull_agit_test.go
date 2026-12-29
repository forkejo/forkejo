// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package convert

import (
	"testing"

	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullRequest_APIFormatAGitWithoutHead(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
	pr.Flow, pr.Index = issues_model.PullRequestFlowAGit, 100000

	apiPullRequest := ToAPIPullRequest(t.Context(), pr, nil)
	require.NotNil(t, apiPullRequest)
	assert.Equal(t, "refs/pull/100000/head", apiPullRequest.Head.Ref)
	assert.Empty(t, apiPullRequest.Head.Sha)
}
