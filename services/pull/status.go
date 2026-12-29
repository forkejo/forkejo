// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package pull

import (
	"context"
	"fmt"

	"forgejo.org/models/db"
	git_model "forgejo.org/models/git"
	issues_model "forgejo.org/models/issues"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/container"
	"forgejo.org/modules/git"
	"forgejo.org/modules/log"
	issue_service "forgejo.org/services/issue"
)

// ChangeStatus changes the status of an issue or pull request to open or closed. Reviews of a reopened pull request do
// not count for commits that were pushed while it was closed.
func ChangeStatus(ctx context.Context, issue *issues_model.Issue, doer *user_model.User, prInfo *issues_model.PRNotificationInfo, closed bool) error {
	if !issue.IsPull || closed {
		return issue_service.ChangeStatus(ctx, issue, doer, prInfo, closed)
	}

	// Once the pull request is open, its reviews have to be checked even if the client is gone.
	ctx = context.WithoutCancel(ctx)

	if err := syncReopenedHead(ctx, issue.ID, doer); err != nil {
		return err
	}
	if err := issue_service.ChangeStatus(ctx, issue, doer, prInfo, closed); err != nil {
		return err
	}
	// Check again, because TestPullRequest skipped the pushes that it processed before the pull request was open.
	if err := syncReopenedHead(ctx, issue.ID, doer); err != nil {
		return err
	}
	return syncReopenedBase(ctx, issue.ID)
}

// syncReopenedBase does what TestPullRequest does for a push to the target branch.
func syncReopenedBase(ctx context.Context, issueID int64) error {
	pr, err := issues_model.GetPullRequestByIssueID(ctx, issueID)
	if err != nil {
		return err
	}
	divergence, err := GetDiverging(ctx, pr)
	if err != nil {
		log.Warn("GetDiverging[%d]: %v", pr.ID, err) // the target branch can be deleted
	} else if err := pr.UpdateCommitDivergence(ctx, divergence.Ahead, divergence.Behind); err != nil {
		return err
	}
	AddToTaskQueue(ctx, pr)
	return nil
}

// syncReopenedHead does what TestPullRequest does for a push, for commits that it did not process.
func syncReopenedHead(ctx context.Context, issueID int64, doer *user_model.User) error {
	pr, err := issues_model.GetPullRequestByIssueID(ctx, issueID)
	if err != nil {
		return err
	}
	if pr.Flow != issues_model.PullRequestFlowGithub {
		return nil
	}

	if err := pr.LoadBaseRepo(ctx); err != nil {
		return err
	}
	if err := pr.LoadHeadRepo(ctx); err != nil {
		return err
	}
	if pr.HeadRepo == nil || !git.IsBranchExist(ctx, pr.HeadRepo.RepoPath(), pr.HeadBranch) {
		return git_model.ErrBranchNotExist{RepoID: pr.HeadRepoID, BranchName: pr.HeadBranch}
	}

	headCommitID, err := git.GetFullCommitID(ctx, pr.HeadRepo.RepoPath(), pr.GetGitHeadBranchRefName())
	if err != nil {
		return err
	}
	pullCommitID, err := git.GetFullCommitID(ctx, pr.BaseRepo.RepoPath(), pr.GetGitRefName())
	if err != nil && !git.IsErrNotExist(err) {
		return err
	}

	approvals, err := issues_model.FindReviews(ctx, issues_model.FindReviewOptions{
		ListOptions: db.ListOptionsAll,
		IssueID:     pr.IssueID,
		Types:       []issues_model.ReviewType{issues_model.ReviewTypeApprove},
	})
	if err != nil {
		return err
	}

	// The pull request reference can already be at a commit for which the reviews were never checked, if the pull request
	// was closed before a push was processed. Therefore also compare with the commits that were approved.
	oldCommitIDs := make(container.Set[string])
	if pullCommitID != "" {
		oldCommitIDs.Add(pullCommitID)
	}
	for _, approval := range approvals {
		if !approval.Stale {
			oldCommitIDs.Add(approval.CommitID)
		}
	}
	oldCommitIDs.Remove(headCommitID)
	for oldCommitID := range oldCommitIDs {
		if err := ValidatePullRequest(ctx, pr, headCommitID, oldCommitID, doer); err != nil {
			return fmt.Errorf("ValidatePullRequest: %w", err)
		}
	}

	if pullCommitID == headCommitID {
		return nil
	}
	if err := PushToBaseRepo(ctx, pr); err != nil {
		return err
	}
	AddToTaskQueue(ctx, pr)
	return nil
}
