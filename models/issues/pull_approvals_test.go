// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package issues_test

import (
	"testing"

	"forgejo.org/models/db"
	git_model "forgejo.org/models/git"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetGrantedApprovalsCountStale(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
	unittest.AssertSuccessfulInsert(t,
		&issues_model.Review{IssueID: pr.IssueID, ReviewerID: 2, Type: issues_model.ReviewTypeApprove, Official: true},
		&issues_model.Review{IssueID: pr.IssueID, ReviewerID: 4, Type: issues_model.ReviewTypeApprove, Official: true, Stale: true},
	)

	for _, testCase := range []struct {
		name            string
		dismiss, ignore bool
		expected        int64
	}{
		{name: "Neither option", expected: 2},
		{name: "Dismiss stale approvals", dismiss: true, expected: 1},
		{name: "Ignore stale approvals", ignore: true, expected: 1},
		{name: "Both options", dismiss: true, ignore: true, expected: 1},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			rule := &git_model.ProtectedBranch{DismissStaleApprovals: testCase.dismiss, IgnoreStaleApprovals: testCase.ignore}
			assert.Equal(t, testCase.expected, issues_model.GetGrantedApprovalsCount(db.DefaultContext, rule, pr))
		})
	}
}
