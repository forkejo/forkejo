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

func TestRecalculateReviewsOfficial(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	issue := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 3})
	addReview := func(review *issues_model.Review) int64 {
		review.IssueID = issue.ID
		unittest.AssertSuccessfulInsert(t, review)
		return review.ID
	}
	approval := addReview(&issues_model.Review{ReviewerID: 2, Type: issues_model.ReviewTypeApprove, Official: true})
	previous := addReview(&issues_model.Review{ReviewerID: 4, Type: issues_model.ReviewTypeApprove})
	rejection := addReview(&issues_model.Review{ReviewerID: 4, Type: issues_model.ReviewTypeReject})
	request := addReview(&issues_model.Review{ReviewerID: 5, Type: issues_model.ReviewTypeRequest})
	migrated := addReview(&issues_model.Review{ReviewerID: 2, OriginalAuthorID: 1000, OriginalAuthor: "migrated", Type: issues_model.ReviewTypeApprove, Official: true})
	deletedUserApproval := addReview(&issues_model.Review{ReviewerID: 100, Type: issues_model.ReviewTypeApprove, Official: true})
	deletedUserRejection := unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: issue.ID, ReviewerID: 100, Type: issues_model.ReviewTypeReject}).ID

	assertOfficial := func(t *testing.T, reviewID int64, official bool) {
		t.Helper()
		assert.Equal(t, official, unittest.AssertExistsAndLoadBean(t, &issues_model.Review{ID: reviewID}).Official)
	}

	rule := &git_model.ProtectedBranch{
		RepoID:                    issue.RepoID,
		RuleName:                  "master",
		EnableApprovalsWhitelist:  true,
		ApprovalsWhitelistUserIDs: []int64{4, 5},
	}
	unittest.AssertSuccessfulInsert(t, rule)
	require.NoError(t, issues_model.RecalculateReviewsOfficial(db.DefaultContext, issue))
	assertOfficial(t, approval, false)
	assertOfficial(t, previous, false)
	assertOfficial(t, rejection, true)
	assertOfficial(t, request, true)
	assertOfficial(t, migrated, false)
	assertOfficial(t, deletedUserApproval, false)
	assertOfficial(t, deletedUserRejection, true)

	_, err := db.DeleteByID[git_model.ProtectedBranch](db.DefaultContext, rule.ID)
	require.NoError(t, err)
	require.NoError(t, issues_model.RecalculateReviewsOfficial(db.DefaultContext, issue))
	assertOfficial(t, approval, true)
	assertOfficial(t, rejection, false)
	assertOfficial(t, request, false)
	assertOfficial(t, migrated, false)
}
