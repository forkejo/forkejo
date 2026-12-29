// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package migrations

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	base "forgejo.org/modules/migration"
	"forgejo.org/modules/structs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createForkForMigration(t *testing.T, repo *repo_model.Repository) (path, headSHA string) {
	t.Helper()

	path = filepath.Join(t.TempDir(), "fork")
	require.NoError(t, git.Clone(t.Context(), repo.RepoPath(), path, git.CloneRepoOptions{Branch: "master"}))
	require.NoError(t, git.NewCommand(t.Context(), "checkout", "-b").AddDynamicArguments("feature").Run(&git.RunOpts{Dir: path}))
	require.NoError(t, os.WriteFile(filepath.Join(path, "fork.txt"), []byte("written in the fork"), 0o644))
	require.NoError(t, git.AddChanges(path, true))
	signature := &git.Signature{Name: "fork-owner", Email: "fork-owner@example.com", When: time.Now()}
	require.NoError(t, git.CommitChanges(path, git.CommitChangesOptions{Author: signature, Committer: signature, Message: "fork"}))
	headSHA, err := git.GetFullCommitID(t.Context(), path, "HEAD")
	require.NoError(t, err)
	return path, headSHA
}

func TestMigrateForkPullRequests(t *testing.T) {
	unittest.PrepareTestEnv(t)

	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: repo.OwnerID})
	forkPath, forkSHA := createForkForMigration(t, repo)
	baseSHA, err := git.GetFullCommitID(t.Context(), repo.RepoPath(), "master")
	require.NoError(t, err)
	branchSHA, err := git.GetFullCommitID(t.Context(), repo.RepoPath(), "branch2")
	require.NoError(t, err)

	baseBranch := base.PullRequestBranch{Ref: "master", SHA: baseSHA, OwnerName: repo.OwnerName, RepoName: repo.Name}
	newPullRequest := func(number int64, state string, head base.PullRequestBranch) *base.PullRequest {
		return &base.PullRequest{
			Number: number, Title: "title", PosterID: 1234, PosterName: "fork-owner", State: state,
			Head: head, Base: baseBranch, EnsuredSafe: true,
		}
	}
	forkHead := base.PullRequestBranch{CloneURL: forkPath, Ref: "feature", SHA: forkSHA, OwnerName: "fork-owner", RepoName: "fork"}
	forkHeadWithoutSHA := forkHead
	forkHeadWithoutSHA.SHA = ""
	ownHead := base.PullRequestBranch{CloneURL: repo.RepoPath(), Ref: "branch2", SHA: branchSHA, OwnerName: repo.OwnerName, RepoName: repo.Name}

	t.Run("Upload", func(t *testing.T) {
		uploader := NewGiteaLocalUploader(t.Context(), owner, owner.Name, "migrated-fork-pull-requests")
		uploader.gitServiceType = structs.GithubService
		require.NoError(t, uploader.CreateRepo(&base.Repository{
			OriginalURL: repo.RepoPath(), CloneURL: repo.RepoPath(), DefaultBranch: "master",
		}, base.MigrateOptions{GitServiceType: structs.GithubService}))
		defer uploader.Close()

		branchesBefore, _, err := uploader.gitRepo.GetBranchNames(0, 0)
		require.NoError(t, err)

		for _, testCase := range []struct {
			pullRequest *base.PullRequest
			isFork      bool
			headBranch  string
			headSHA     string
		}{
			{pullRequest: newPullRequest(1001, "open", forkHead), isFork: true, headBranch: "fork-owner/feature", headSHA: forkSHA},
			{pullRequest: newPullRequest(1002, "open", forkHeadWithoutSHA), isFork: true, headBranch: "fork-owner/feature", headSHA: forkSHA},
			{pullRequest: newPullRequest(1003, "closed", forkHead), isFork: true, headBranch: "feature", headSHA: forkSHA},
			{pullRequest: newPullRequest(1004, "open", ownHead), isFork: false, headBranch: "branch2", headSHA: branchSHA},
		} {
			pr, err := uploader.newPullRequest(testCase.pullRequest)
			require.NoError(t, err)
			assert.Equal(t, testCase.isFork, pr.IsForkPullRequest(), "pull request %d", pr.Index)
			assert.Equal(t, testCase.headBranch, pr.HeadBranch, "pull request %d", pr.Index)
			headSHA, err := uploader.gitRepo.GetRefCommitID(pr.GetGitRefName())
			require.NoError(t, err)
			assert.Equal(t, testCase.headSHA, headSHA, "pull request %d", pr.Index)
		}

		branches, _, err := uploader.gitRepo.GetBranchNames(0, 0)
		require.NoError(t, err)
		assert.ElementsMatch(t, branchesBefore, branches)
	})

	t.Run("Dump", func(t *testing.T) {
		dumper, err := NewRepositoryDumper(t.Context(), t.TempDir(), owner.Name, "dumped-fork-pull-requests", base.MigrateOptions{})
		require.NoError(t, err)
		require.NoError(t, git.Clone(t.Context(), repo.RepoPath(), dumper.gitPath(), git.CloneRepoOptions{Mirror: true}))
		dumper.gitRepo, err = git.OpenRepository(t.Context(), dumper.gitPath())
		require.NoError(t, err)
		defer dumper.gitRepo.Close()

		branchesBefore, _, err := dumper.gitRepo.GetBranchNames(0, 0)
		require.NoError(t, err)

		for _, pr := range []*base.PullRequest{
			newPullRequest(1001, "open", forkHead),
			newPullRequest(1002, "open", forkHeadWithoutSHA),
			newPullRequest(1003, "closed", forkHead),
		} {
			require.NoError(t, dumper.handlePullRequest(pr))
			assert.EqualValues(t, issues_model.PullRequestFlowAGit, pr.Flow, "pull request %d", pr.Number)
			assert.Equal(t, forkSHA, pr.Head.SHA, "pull request %d", pr.Number)
		}
		for _, name := range []string{"refs/pull/1001/head", "refs/pull/1002/head"} {
			headSHA, err := dumper.gitRepo.GetRefCommitID(name)
			require.NoError(t, err)
			assert.Equal(t, forkSHA, headSHA, name)
		}

		ownPullRequest := newPullRequest(1004, "open", ownHead)
		require.NoError(t, dumper.handlePullRequest(ownPullRequest))
		assert.EqualValues(t, issues_model.PullRequestFlowGithub, ownPullRequest.Flow)

		branches, _, err := dumper.gitRepo.GetBranchNames(0, 0)
		require.NoError(t, err)
		assert.ElementsMatch(t, branchesBefore, branches)
	})
}
