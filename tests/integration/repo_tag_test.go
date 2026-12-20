// Copyright 2021 The Gitea Authors. All rights reserved.
// Copyright 2024 The Forgejo Authors c/o Codeberg e.V.. All rights reserved.
// SPDX-License-Identifier: MIT

package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"forgejo.org/models"
	activities_model "forgejo.org/models/activities"
	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	git_model "forgejo.org/models/git"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/gitrepo"
	repo_module "forgejo.org/modules/repository"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/test"
	"forgejo.org/modules/translation"
	"forgejo.org/services/release"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTagViewWithoutRelease(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: repo.OwnerID})

	session := loginUser(t, owner.Name)

	err := release.CreateNewTag(git.DefaultContext, owner, repo, "master", "no-release", "release-less tag")
	require.NoError(t, err)

	// Test that the page loads
	req := NewRequestf(t, "GET", "/%s/releases/tag/no-release", repo.FullName())
	resp := session.MakeRequest(t, req, http.StatusOK)

	// Test that the tags sub-menu is active and has a counter
	htmlDoc := NewHTMLParser(t, resp.Body)
	tagsTab := htmlDoc.Find(".switch .active.item[href$='/tags']")
	assert.Contains(t, tagsTab.Text(), "4 tags")

	// Test that the release sub-menu isn't active
	releaseLink := htmlDoc.Find(".switch .item[href$='/releases']")
	assert.False(t, releaseLink.HasClass("active"))

	// Test that the title is displayed
	releaseTitle := strings.TrimSpace(htmlDoc.Find(".release-title-wrap h4 > a").Text())
	assert.Equal(t, "no-release", releaseTitle)

	// Test that there is no "Stable" link
	htmlDoc.AssertElement(t, ".release-title-wrap h4 > span.ui.green.label", false)

	// Ensure that there is no "Edit" button
	htmlDoc.AssertElement(t, ".detail a.muted > svg.octicon-pencil", false)

	// Test that the correct user is linked
	ownerLinkHref, _ := htmlDoc.Find("a.author").Attr("href")
	assert.Equal(t, "/user2", ownerLinkHref)

	t.Run("Ghost owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		ghost := user_model.NewGhostUser()
		err = release.CreateNewTag(git.DefaultContext, ghost, repo, "master", "ghost-tag", "a spooky tag")
		require.NoError(t, err)

		req := NewRequestf(t, "GET", "/%s/releases/tag/ghost-tag", repo.FullName())
		resp := session.MakeRequest(t, req, http.StatusOK)

		htmlDoc := NewHTMLParser(t, resp.Body)

		// Test that the Ghost user does not link anywhere
		ownerLink := htmlDoc.Find("a.author")
		_, ok := ownerLink.Attr("href")
		assert.Equal(t, 1, ownerLink.Length())
		assert.False(t, ok)
		assert.Equal(t, "Ghost", ownerLink.Text())
	})
}

func TestCreateNewTagProtected(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: repo.OwnerID})

		t.Run("Code", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			err := release.CreateNewTag(git.DefaultContext, owner, repo, "master", "t-first", "first tag")
			require.NoError(t, err)

			err = release.CreateNewTag(git.DefaultContext, owner, repo, "master", "v-2", "second tag")
			require.Error(t, err)
			assert.True(t, models.IsErrProtectedTagName(err))

			err = release.CreateNewTag(git.DefaultContext, owner, repo, "master", "v-1.1", "third tag")
			require.NoError(t, err)
		})

		t.Run("Git", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			httpContext := NewAPITestContext(t, owner.Name, repo.Name, auth_model.AccessTokenScopeReadRepository)

			dstPath := t.TempDir()

			u.Path = httpContext.GitPath()
			u.User = url.UserPassword(owner.Name, userPassword)

			doGitClone(dstPath, u)(t)

			_, _, err := git.NewCommand(git.DefaultContext, "tag", "v-2").RunStdString(&git.RunOpts{Dir: dstPath})
			require.NoError(t, err)

			_, _, err = git.NewCommand(git.DefaultContext, "push", "--tags").RunStdString(&git.RunOpts{Dir: dstPath})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Tag v-2 is protected")
		})

		t.Run("GitTagForce", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			httpContext := NewAPITestContext(t, owner.Name, repo.Name, auth_model.AccessTokenScopeReadRepository)

			dstPath := t.TempDir()

			u.Path = httpContext.GitPath()
			u.User = url.UserPassword(owner.Name, userPassword)

			doGitClone(dstPath, u)(t)

			_, _, err := git.NewCommand(git.DefaultContext, "tag", "v-1.1", "-m", "force update v2", "--force").RunStdString(&git.RunOpts{Dir: dstPath})
			require.NoError(t, err)

			_, _, err = git.NewCommand(git.DefaultContext, "push", "--tags").RunStdString(&git.RunOpts{Dir: dstPath})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "the tag already exists in the remote")

			_, _, err = git.NewCommand(git.DefaultContext, "push", "--tags", "--force").RunStdString(&git.RunOpts{Dir: dstPath})
			require.NoError(t, err)
			req := NewRequestf(t, "GET", "/%s/releases/tag/v-1.1", repo.FullName())
			resp := MakeRequest(t, req, http.StatusOK)
			htmlDoc := NewHTMLParser(t, resp.Body)
			tagsTab := htmlDoc.Find(".release-title-wrap h4")
			assert.Contains(t, tagsTab.Text(), "force update v2")
		})
	})
}

func TestEditReleaseProtectedTag(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 4})
	owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: repo.OwnerID})
	writer := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})

	ownerSession := loginUser(t, owner.Name)
	writerSession := loginUser(t, writer.Name)
	ownerToken := getTokenForLoggedInUser(t, ownerSession, auth_model.AccessTokenScopeWriteRepository)
	writerToken := getTokenForLoggedInUser(t, writerSession, auth_model.AccessTokenScopeWriteRepository)

	gitRepo, err := gitrepo.OpenRepository(git.DefaultContext, repo)
	require.NoError(t, err)
	defer gitRepo.Close()

	// The fixture protects every tag that matches /v.+/.
	allowOnly := func(t *testing.T, user *user_model.User) {
		t.Helper()
		protectedTag := unittest.AssertExistsAndLoadBean(t, &git_model.ProtectedTag{RepoID: repo.ID})
		protectedTag.AllowlistUserIDs = []int64{user.ID}
		require.NoError(t, git_model.UpdateProtectedTag(db.DefaultContext, protectedTag))
	}

	createRelease := func(t *testing.T, token, tagName string, isDraft bool) *repo_model.Release {
		t.Helper()
		req := NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/releases", repo.FullName()), &api.CreateReleaseOption{
			TagName: tagName,
			Title:   tagName,
			IsDraft: isDraft,
		}).AddTokenAuth(token)
		MakeRequest(t, req, http.StatusCreated)
		return unittest.AssertExistsAndLoadBean(t, &repo_model.Release{RepoID: repo.ID, TagName: tagName})
	}

	editAPI := func(t *testing.T, token string, rel *repo_model.Release, opts *api.EditReleaseOption, expectedStatus int) {
		t.Helper()
		req := NewRequestWithJSON(t, "PATCH", fmt.Sprintf("/api/v1/repos/%s/releases/%d", repo.FullName(), rel.ID), opts).AddTokenAuth(token)
		MakeRequest(t, req, expectedStatus)
	}

	publishWeb := func(t *testing.T, session *TestSession, rel *repo_model.Release) *httptest.ResponseRecorder {
		t.Helper()
		req := NewRequestWithValues(t, "POST", fmt.Sprintf("%s/releases/edit/%s", repo.Link(), rel.TagName), map[string]string{
			"title": rel.Title,
		})
		return session.MakeRequest(t, req, NoExpectedStatus)
	}

	assertNotCreated := func(t *testing.T, rel *repo_model.Release, tagName string) {
		t.Helper()
		assert.False(t, gitRepo.IsTagExist(tagName))
		after := unittest.AssertExistsAndLoadBean(t, &repo_model.Release{ID: rel.ID})
		assert.Equal(t, rel.TagName, after.TagName)
		assert.Equal(t, rel.IsDraft, after.IsDraft)
		unittest.AssertNotExistsBean(t, &activities_model.Action{RepoID: repo.ID, RefName: "refs/tags/" + tagName})
	}

	assertCreatedBy := func(t *testing.T, doer *user_model.User, rel *repo_model.Release, tagName string) {
		t.Helper()
		assert.True(t, gitRepo.IsTagExist(tagName))
		after := unittest.AssertExistsAndLoadBean(t, &repo_model.Release{ID: rel.ID})
		assert.Equal(t, tagName, after.TagName)
		assert.False(t, after.IsDraft)
		assert.Equal(t, rel.PublisherID, after.PublisherID)
		action := unittest.AssertExistsAndLoadBean(t, &activities_model.Action{
			UserID:  doer.ID,
			RepoID:  repo.ID,
			OpType:  activities_model.ActionPushTag,
			RefName: "refs/tags/" + tagName,
		})
		assert.Equal(t, doer.ID, action.ActUserID)
	}

	published := false

	t.Run("API rename", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		allowOnly(t, owner)
		rel := createRelease(t, ownerToken, "1.0", false)
		target, err := gitRepo.GetBranchCommitID(repo.DefaultBranch)
		require.NoError(t, err)
		opts := &api.EditReleaseOption{TagName: "v1.0", Target: target}

		editAPI(t, writerToken, rel, opts, http.StatusUnprocessableEntity)
		assertNotCreated(t, rel, "v1.0")

		editAPI(t, ownerToken, rel, opts, http.StatusOK)
		assertCreatedBy(t, owner, rel, "v1.0")
	})

	t.Run("API publish draft", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		allowOnly(t, owner)
		rel := createRelease(t, ownerToken, "v2.0", true)
		opts := &api.EditReleaseOption{IsDraft: &published}

		editAPI(t, writerToken, rel, opts, http.StatusUnprocessableEntity)
		assertNotCreated(t, rel, "v2.0")

		editAPI(t, ownerToken, rel, opts, http.StatusOK)
		assertCreatedBy(t, owner, rel, "v2.0")
	})

	t.Run("API publisher no longer allowed", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		allowOnly(t, owner)
		rel := createRelease(t, ownerToken, "v3.0", true)
		opts := &api.EditReleaseOption{IsDraft: &published}
		allowOnly(t, writer)

		editAPI(t, ownerToken, rel, opts, http.StatusUnprocessableEntity)
		assertNotCreated(t, rel, "v3.0")

		editAPI(t, writerToken, rel, opts, http.StatusOK)
		assertCreatedBy(t, writer, rel, "v3.0")
	})

	t.Run("Web publish draft", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		allowOnly(t, owner)
		rel := createRelease(t, ownerToken, "v4.0", true)

		resp := publishWeb(t, writerSession, rel)
		assert.Equal(t, http.StatusBadRequest, resp.Code)
		assert.Contains(t, resp.Body.String(), translation.NewLocale("en-US").TrString("repo.release.tag_name_protected"))
		assertNotCreated(t, rel, "v4.0")

		resp = publishWeb(t, ownerSession, rel)
		assert.Equal(t, repo.Link()+"/releases", test.RedirectURL(resp))
		assertCreatedBy(t, owner, rel, "v4.0")
	})

	t.Run("Web publisher no longer allowed", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		allowOnly(t, owner)
		rel := createRelease(t, ownerToken, "v5.0", true)
		allowOnly(t, writer)

		resp := publishWeb(t, ownerSession, rel)
		assert.Equal(t, http.StatusBadRequest, resp.Code)
		assertNotCreated(t, rel, "v5.0")

		resp = publishWeb(t, writerSession, rel)
		assert.Equal(t, repo.Link()+"/releases", test.RedirectURL(resp))
		assertCreatedBy(t, writer, rel, "v5.0")
	})

	t.Run("Create after deleting draft", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		// Deleting a draft keeps its tag in the database, although the tag doesn't exist in Git.
		allowOnly(t, owner)
		rel := createRelease(t, writerToken, "v6.0", true)
		req := NewRequestf(t, "DELETE", "/api/v1/repos/%s/releases/%d", repo.FullName(), rel.ID).AddTokenAuth(writerToken)
		MakeRequest(t, req, http.StatusNoContent)

		createURL := fmt.Sprintf("/api/v1/repos/%s/releases", repo.FullName())
		opts := &api.CreateReleaseOption{TagName: rel.TagName, Target: repo.DefaultBranch}
		MakeRequest(t, NewRequestWithJSON(t, "POST", createURL, opts).AddTokenAuth(writerToken), http.StatusUnprocessableEntity)

		req = NewRequestWithValues(t, "POST", repo.Link()+"/releases/new", map[string]string{
			"tag_name":   rel.TagName,
			"tag_target": repo.DefaultBranch,
			"title":      rel.Title,
		})
		resp := writerSession.MakeRequest(t, req, http.StatusBadRequest)
		assert.Contains(t, resp.Body.String(), translation.NewLocale("en-US").TrString("repo.release.tag_name_protected"))

		assert.False(t, gitRepo.IsTagExist(rel.TagName))
		unittest.AssertExistsAndLoadBean(t, &repo_model.Release{ID: rel.ID, IsTag: true})

		MakeRequest(t, NewRequestWithJSON(t, "POST", createURL, opts).AddTokenAuth(ownerToken), http.StatusCreated)
		assert.True(t, gitRepo.IsTagExist(rel.TagName))
	})
}

func TestSyncRepoTags(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: repo.OwnerID})

		t.Run("Git", func(t *testing.T) {
			httpContext := NewAPITestContext(t, owner.Name, repo.Name, auth_model.AccessTokenScopeReadRepository)

			dstPath := t.TempDir()

			u.Path = httpContext.GitPath()
			u.User = url.UserPassword(owner.Name, userPassword)

			doGitClone(dstPath, u)(t)

			_, _, err := git.NewCommand(git.DefaultContext, "tag", "v2", "-m", "this is an annotated tag").RunStdString(&git.RunOpts{Dir: dstPath})
			require.NoError(t, err)

			_, _, err = git.NewCommand(git.DefaultContext, "push", "--tags").RunStdString(&git.RunOpts{Dir: dstPath})
			require.NoError(t, err)

			testTag := func(t *testing.T) {
				t.Helper()
				req := NewRequestf(t, "GET", "/%s/releases/tag/v2", repo.FullName())
				resp := MakeRequest(t, req, http.StatusOK)
				htmlDoc := NewHTMLParser(t, resp.Body)
				tagsTab := htmlDoc.Find(".release-title-wrap h4")
				assert.Contains(t, tagsTab.Text(), "this is an annotated tag")
			}

			// Make sure `SyncRepoTags` doesn't modify annotated tags.
			testTag(t)
			require.NoError(t, repo_module.SyncRepoTags(git.DefaultContext, repo.ID))
			testTag(t)
		})
	})
}

func TestRepushTag(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: repo.OwnerID})
		session := loginUser(t, owner.LowerName)
		token := getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteRepository)

		httpContext := NewAPITestContext(t, owner.Name, repo.Name, auth_model.AccessTokenScopeReadRepository)

		dstPath := t.TempDir()

		u.Path = httpContext.GitPath()
		u.User = url.UserPassword(owner.Name, userPassword)

		doGitClone(dstPath, u)(t)

		// create and push a tag
		_, _, err := git.NewCommand(git.DefaultContext, "tag", "v2.0").RunStdString(&git.RunOpts{Dir: dstPath})
		require.NoError(t, err)
		_, _, err = git.NewCommand(git.DefaultContext, "push", "origin", "--tags", "v2.0").RunStdString(&git.RunOpts{Dir: dstPath})
		require.NoError(t, err)
		// create a release for the tag
		createdRelease := createNewReleaseUsingAPI(t, token, owner, repo, "v2.0", "", "Release of v2.0", "desc")
		assert.False(t, createdRelease.IsDraft)
		// delete the tag
		_, _, err = git.NewCommand(git.DefaultContext, "push", "origin", "--delete", "v2.0").RunStdString(&git.RunOpts{Dir: dstPath})
		require.NoError(t, err)
		// query the release by API and it should be a draft
		req := NewRequest(t, "GET", fmt.Sprintf("/api/v1/repos/%s/%s/releases/tags/%s", owner.Name, repo.Name, "v2.0")).AddTokenAuth(token)
		resp := MakeRequest(t, req, http.StatusOK)
		var respRelease *api.Release
		DecodeJSON(t, resp, &respRelease)
		assert.True(t, respRelease.IsDraft)
		// re-push the tag
		_, _, err = git.NewCommand(git.DefaultContext, "push", "origin", "--tags", "v2.0").RunStdString(&git.RunOpts{Dir: dstPath})
		require.NoError(t, err)
		// query the release by API and it should not be a draft
		req = NewRequest(t, "GET", fmt.Sprintf("/api/v1/repos/%s/%s/releases/tags/%s", owner.Name, repo.Name, "v2.0"))
		resp = MakeRequest(t, req, http.StatusOK)
		DecodeJSON(t, resp, &respRelease)
		assert.False(t, respRelease.IsDraft)
	})
}
