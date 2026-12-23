// Copyright 2019 The Gitea Authors. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	asymkey_model "forgejo.org/models/asymkey"
	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	git_model "forgejo.org/models/git"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/setting"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func doCheckRepositoryEmptyStatus(ctx APITestContext, isEmpty bool) func(*testing.T) {
	return doAPIGetRepository(ctx, func(t *testing.T, repository api.Repository) {
		assert.Equal(t, isEmpty, repository.Empty)
	})
}

func doAddChangesToCheckout(dstPath, filename string) func(*testing.T) {
	return func(t *testing.T) {
		require.NoError(t, os.WriteFile(filepath.Join(dstPath, filename), fmt.Appendf(nil, "# Testing Repository\n\nOriginally created in: %s at time: %v", dstPath, time.Now()), 0o644))
		require.NoError(t, git.AddChanges(dstPath, true))
		signature := git.Signature{
			Email: "test@example.com",
			Name:  "test",
			When:  time.Now(),
		}
		require.NoError(t, git.CommitChanges(dstPath, git.CommitChangesOptions{
			Committer: &signature,
			Author:    &signature,
			Message:   "Initial Commit",
		}))
	}
}

func TestPushDeployKeyOnEmptyRepo(t *testing.T) {
	onApplicationRun(t, testPushDeployKeyOnEmptyRepo)
}

func testPushDeployKeyOnEmptyRepo(t *testing.T, u *url.URL) {
	forEachObjectFormat(t, func(t *testing.T, objectFormat git.ObjectFormat) {
		// OK login
		ctx := NewAPITestContext(t, "user2", "deploy-key-empty-repo-"+objectFormat.Name(), auth_model.AccessTokenScopeWriteRepository, auth_model.AccessTokenScopeWriteUser)

		keyname := fmt.Sprintf("%s-push", ctx.Reponame)
		u.Path = ctx.GitPath()

		opts := &api.CreateRepoOption{
			Description: "Temporary repo",
			Name:        ctx.Reponame,
			Private:     true,
			Template:    true,
		}
		t.Run("CreateEmptyRepository", doAPICreateRepository(ctx, opts, objectFormat))

		t.Run("CheckIsEmpty", doCheckRepositoryEmptyStatus(ctx, true))

		withKeyFile(t, keyname, func(keyFile string) {
			t.Run("CreatePushDeployKey", doAPICreateDeployKey(ctx, keyname, keyFile, false))

			// Setup the testing repository
			dstPath := t.TempDir()

			t.Run("InitTestRepository", doGitInitTestRepository(dstPath, objectFormat))

			// Setup remote link
			sshURL := createSSHUrl(ctx.GitPath(), u)

			t.Run("AddRemote", doGitAddRemote(dstPath, "origin", sshURL))

			t.Run("SSHPushTestRepository", doGitPushTestRepository(dstPath, "origin", "master"))

			t.Run("CheckIsNotEmpty", doCheckRepositoryEmptyStatus(ctx, false))

			t.Run("DeleteRepository", doAPIDeleteRepository(ctx))
		})
	})
}

func TestPushDeployKeyIsNotOwner(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		user := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		org := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 3})

		for _, owner := range []*user_model.User{user, org} {
			t.Run(owner.Name, func(t *testing.T) {
				repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{Files: forgery.FilesInit{}, IsPrivate: true})
				require.NoError(t, git_model.InsertProtectedTag(t.Context(), &git_model.ProtectedTag{
					RepoID:           repo.ID,
					NamePattern:      "v*",
					AllowlistUserIDs: []int64{owner.ID},
				}))
				require.NoError(t, db.Insert(t.Context(), &git_model.ProtectedBranch{
					RepoID:           repo.ID,
					RuleName:         repo.DefaultBranch,
					CanPush:          true,
					EnableWhitelist:  true,
					WhitelistUserIDs: []int64{owner.ID},
				}))

				ctx := NewAPITestContext(t, user.Name, repo.Name, auth_model.AccessTokenScopeWriteRepository)
				ctx.Username = owner.Name

				withKeyFile(t, "deploy-key", func(keyFile string) {
					doAPICreateDeployKey(ctx, "deploy-key", keyFile, false)(t)

					dstPath := t.TempDir()
					doGitClone(dstPath, createSSHUrl(ctx.GitPath(), u))(t)
					doAddChangesToCheckout(dstPath, "CHANGES.md")(t)

					t.Run("ProtectedBranch", func(t *testing.T) {
						stderr := doGitPushTestRepositoryFail(t, dstPath, "origin", repo.DefaultBranch)
						assert.Contains(t, stderr, "Not allowed to push to protected branch "+repo.DefaultBranch)

						doGitPushTestRepository(dstPath, "origin", "HEAD:refs/heads/unprotected")(t)
					})

					t.Run("ProtectedTag", func(t *testing.T) {
						for _, tag := range []string{"v1.0", "unprotected"} {
							_, _, err := git.NewCommand(t.Context(), "tag").AddDynamicArguments(tag).RunStdString(&git.RunOpts{Dir: dstPath})
							require.NoError(t, err)
						}

						stderr := doGitPushTestRepositoryFail(t, dstPath, "origin", "v1.0")
						assert.Contains(t, stderr, "Tag v1.0 is protected")

						doGitPushTestRepository(dstPath, "origin", "unprotected")(t)
					})

					t.Run("PushOptions", func(t *testing.T) {
						stderr := doGitPushTestRepositoryFail(t, dstPath, "origin", "HEAD:refs/heads/push-options", "-o", "repo.private=false", "-o", "repo.template=true")
						assert.Contains(t, stderr, "permission denied for changing repo settings")
					})

					t.Run("AGitCreate", func(t *testing.T) {
						stderr := doGitPushTestRepositoryFail(t, dstPath, "origin", "HEAD:refs/for/"+repo.DefaultBranch+"/deploy-key")
						assert.Contains(t, stderr, "User permission denied for creating pull-request.")
						unittest.AssertNotExistsBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID})
					})

					t.Run("AGitPush", func(t *testing.T) {
						userURL := *u
						userURL.Path = ctx.GitPath()
						userURL.User = url.UserPassword(user.Name, userPassword)
						doGitAddRemote(dstPath, "user", &userURL)(t)
						doGitPushTestRepository(dstPath, "user", "HEAD:refs/for/"+repo.DefaultBranch+"/user")(t)
						pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, HeadBranch: user.LowerName + "/user"})

						doAddChangesToCheckout(dstPath, "AGIT.md")(t)
						stderr := doGitPushTestRepositoryFail(t, dstPath, "origin", fmt.Sprintf("HEAD:refs/pull/%d/head", pr.Index))
						assert.Contains(t, stderr, "Deploy keys are not allowed to push to pull requests.")
					})

					t.Run("Mirror", func(t *testing.T) {
						pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID})
						mirrorPath := t.TempDir()
						require.NoError(t, git.Clone(t.Context(), createSSHUrl(ctx.GitPath(), u).String(), mirrorPath, git.CloneRepoOptions{Mirror: true}))
						for _, args := range [][]string{{"-d", pr.GetGitRefName()}, {"refs/heads/mirrored", "HEAD"}} {
							_, _, err := git.NewCommand(t.Context(), "update-ref").AddArguments(git.ToTrustedCmdArgs(args)...).RunStdString(&git.RunOpts{Dir: mirrorPath})
							require.NoError(t, err)
						}

						_, stderr, err := git.NewCommand(t.Context(), "push", "--mirror", "origin").RunStdString(&git.RunOpts{Dir: mirrorPath})
						require.NoError(t, err)
						assert.Contains(t, stderr, "ignored PR deletion attempt")
						assert.True(t, git.IsBranchExist(t.Context(), repo.RepoPath(), "mirrored"))
						commitID, refErr := git.GetFullCommitID(t.Context(), repo.RepoPath(), pr.GetGitRefName())
						require.NoError(t, refErr)
						assert.NotEmpty(t, commitID)
					})
				})

				repo = unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: repo.ID})
				assert.True(t, repo.IsPrivate)
				assert.False(t, repo.IsTemplate)
			})
		}
	})
}

func TestKeyOnlyOneType(t *testing.T) {
	onApplicationRun(t, testKeyOnlyOneType)
}

func testKeyOnlyOneType(t *testing.T, u *url.URL) {
	// Once a key is a user key we cannot use it as a deploy key
	// If we delete it from the user we should be able to use it as a deploy key
	reponame := "ssh-key-test-repo"
	username := "user2"
	u.Path = fmt.Sprintf("%s/%s.git", username, reponame)
	keyname := fmt.Sprintf("%s-push", reponame)

	// OK login
	ctx := NewAPITestContext(t, username, reponame, auth_model.AccessTokenScopeWriteRepository, auth_model.AccessTokenScopeWriteUser)
	ctxWithDeleteRepo := NewAPITestContext(t, username, reponame, auth_model.AccessTokenScopeWriteRepository, auth_model.AccessTokenScopeWriteUser)

	otherCtx := ctx
	otherCtx.Reponame = "ssh-key-test-repo-2"
	otherCtxWithDeleteRepo := ctxWithDeleteRepo
	otherCtxWithDeleteRepo.Reponame = otherCtx.Reponame

	failCtx := ctx
	failCtx.ExpectedCode = http.StatusUnprocessableEntity

	t.Run("CreateRepository", doAPICreateRepository(ctx, nil, git.Sha1ObjectFormat))           // FIXME: use forEachObjectFormat
	t.Run("CreateOtherRepository", doAPICreateRepository(otherCtx, nil, git.Sha1ObjectFormat)) // FIXME: use forEachObjectFormat

	withKeyFile(t, keyname, func(keyFile string) {
		var userKeyPublicKeyID int64
		t.Run("KeyCanOnlyBeUser", func(t *testing.T) {
			dstPath := t.TempDir()

			sshURL := createSSHUrl(ctx.GitPath(), u)

			t.Run("FailToClone", doGitCloneFail(sshURL))

			t.Run("CreateUserKey", doAPICreateUserKey(ctx, keyname, keyFile, func(t *testing.T, publicKey api.PublicKey) {
				userKeyPublicKeyID = publicKey.ID
			}))

			t.Run("FailToAddReadOnlyDeployKey", doAPICreateDeployKey(failCtx, keyname, keyFile, true))

			t.Run("FailToAddDeployKey", doAPICreateDeployKey(failCtx, keyname, keyFile, false))

			t.Run("Clone", doGitClone(dstPath, sshURL))

			t.Run("AddChanges", doAddChangesToCheckout(dstPath, "CHANGES1.md"))

			t.Run("Push", doGitPushTestRepository(dstPath, "origin", "master"))

			t.Run("DeleteUserKey", doAPIDeleteUserKey(ctx, userKeyPublicKeyID))
		})

		t.Run("KeyCanBeAnyDeployButNotUserAswell", func(t *testing.T) {
			dstPath := t.TempDir()

			sshURL := createSSHUrl(ctx.GitPath(), u)

			t.Run("FailToClone", doGitCloneFail(sshURL))

			// Should now be able to add...
			t.Run("AddReadOnlyDeployKey", doAPICreateDeployKey(ctx, keyname, keyFile, true))

			t.Run("Clone", doGitClone(dstPath, sshURL))

			t.Run("AddChanges", doAddChangesToCheckout(dstPath, "CHANGES2.md"))

			t.Run("FailToPush", func(t *testing.T) {
				doGitPushTestRepositoryFail(t, dstPath, "origin", "master")
			})

			otherSSHURL := createSSHUrl(otherCtx.GitPath(), u)
			dstOtherPath := t.TempDir()

			t.Run("AddWriterDeployKeyToOther", doAPICreateDeployKey(otherCtx, keyname, keyFile, false))

			t.Run("CloneOther", doGitClone(dstOtherPath, otherSSHURL))

			t.Run("AddChangesToOther", doAddChangesToCheckout(dstOtherPath, "CHANGES3.md"))

			t.Run("PushToOther", doGitPushTestRepository(dstOtherPath, "origin", "master"))

			t.Run("FailToCreateUserKey", doAPICreateUserKey(failCtx, keyname, keyFile))
		})

		t.Run("DeleteRepositoryShouldReleaseKey", func(t *testing.T) {
			otherSSHURL := createSSHUrl(otherCtx.GitPath(), u)
			dstOtherPath := t.TempDir()

			t.Run("DeleteRepository", doAPIDeleteRepository(ctxWithDeleteRepo))

			t.Run("FailToCreateUserKeyAsStillDeploy", doAPICreateUserKey(failCtx, keyname, keyFile))

			t.Run("MakeSureCloneOtherStillWorks", doGitClone(dstOtherPath, otherSSHURL))

			t.Run("AddChangesToOther", doAddChangesToCheckout(dstOtherPath, "CHANGES3.md"))

			t.Run("PushToOther", doGitPushTestRepository(dstOtherPath, "origin", "master"))

			t.Run("DeleteOtherRepository", doAPIDeleteRepository(otherCtxWithDeleteRepo))

			t.Run("RecreateRepository", doAPICreateRepository(ctxWithDeleteRepo, nil, git.Sha1ObjectFormat)) // FIXME: use forEachObjectFormat

			t.Run("CreateUserKey", doAPICreateUserKey(ctx, keyname, keyFile, func(t *testing.T, publicKey api.PublicKey) {
				userKeyPublicKeyID = publicKey.ID
			}))

			dstPath := t.TempDir()

			sshURL := createSSHUrl(ctx.GitPath(), u)

			t.Run("Clone", doGitClone(dstPath, sshURL))

			t.Run("AddChanges", doAddChangesToCheckout(dstPath, "CHANGES1.md"))

			t.Run("Push", doGitPushTestRepository(dstPath, "origin", "master"))
		})

		t.Run("DeleteUserKeyShouldRemoveAbilityToClone", func(t *testing.T) {
			sshURL := createSSHUrl(ctx.GitPath(), u)

			t.Run("DeleteUserKey", doAPIDeleteUserKey(ctx, userKeyPublicKeyID))

			t.Run("FailToClone", doGitCloneFail(sshURL))
		})
	})
}

func TestSSHPrincipal(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, _ *url.URL) {
		// httpsigPrivateKey & httpsigCertificate are reused here because the CA that signed httpsigCertificate is
		// already registered in SSH_TRUSTED_USER_CA_KEYS in the integration tests.
		keyFile := filepath.Join(t.TempDir(), "id_rsa")
		require.NoError(t, os.WriteFile(keyFile, []byte(httpsigPrivateKey+"\n"), 0o600))
		require.NoError(t, os.WriteFile(keyFile+"-cert.pub", []byte(httpsigCertificate+"\n"), 0o600))

		login := func() ([]byte, error) {
			return exec.CommandContext(t.Context(), "ssh", "-T", "-F", "/dev/null",
				"-o", "BatchMode=yes", "-o", "IdentitiesOnly=yes",
				"-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null",
				"-i", keyFile, "-p", strconv.Itoa(setting.SSH.ListenPort), "git@"+setting.SSH.ListenHost).CombinedOutput()
		}

		// The certificate's user1 principal is not registered yet:
		output, err := login()
		require.Error(t, err)
		assert.Contains(t, string(output), "Permission denied")

		// After registering user1 as a principal, should be able to login:
		_, err = asymkey_model.AddPrincipalKey(t.Context(), 1, "user1", 0)
		require.NoError(t, err)
		output, err = login()
		require.NoError(t, err, string(output))
		assert.Contains(t, string(output), "Hi there! You've successfully authenticated with the principal user1,")
	})
}
