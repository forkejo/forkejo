// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/test"
	"forgejo.org/modules/timeutil"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func labelIDsOfIssue(t *testing.T, issueID int64) []int64 {
	t.Helper()
	var ids []int64
	require.NoError(t, db.GetEngine(db.DefaultContext).Table("issue_label").Where("issue_id = ?", issueID).Asc("label_id").Cols("label_id").Find(&ids))
	return ids
}

func assigneeIDsOfIssue(t *testing.T, issueID int64) []int64 {
	t.Helper()
	var ids []int64
	require.NoError(t, db.GetEngine(db.DefaultContext).Table("issue_assignees").Where("issue_id = ?", issueID).Asc("assignee_id").Cols("assignee_id").Find(&ids))
	return ids
}

func submitNewIssue(t *testing.T, session *TestSession, url string, repoID int64, values map[string]string) *issues_model.Issue {
	t.Helper()
	resp := session.MakeRequest(t, NewRequestWithValues(t, "POST", url, values), http.StatusOK)
	require.NotEmpty(t, test.RedirectURL(resp))
	return unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{RepoID: repoID, Title: values["title"]})
}

func TestCreateIssueMetadataNeedsWriteAccess(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	reader, writer := loginUser(t, "user5"), loginUser(t, "user2")
	metadata := func(title string) map[string]string {
		return map[string]string{"title": title, "label_ids": "1,2", "milestone_id": "1", "assignee_ids": "2"}
	}

	for name, url := range map[string]string{
		"issue":        "/user2/repo1/issues/new",
		"pull request": "/user2/repo1/compare/master...home-md-img-check",
	} {
		t.Run(name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			issue := submitNewIssue(t, reader, url, 1, metadata(name+" by reader"))
			assert.Zero(t, issue.MilestoneID)
			assert.Empty(t, labelIDsOfIssue(t, issue.ID))
			assert.Empty(t, assigneeIDsOfIssue(t, issue.ID))
			if issue.IsPull {
				MakeRequest(t, NewRequestWithJSON(t, "PATCH", fmt.Sprintf("/api/v1/repos/user2/repo1/pulls/%d", issue.Index), map[string]string{"state": "closed"}).
					AddTokenAuth(getTokenForLoggedInUser(t, writer, auth_model.AccessTokenScopeWriteRepository)), http.StatusCreated)
			}

			issue = submitNewIssue(t, writer, url, 1, metadata(name+" by writer"))
			assert.EqualValues(t, 1, issue.MilestoneID)
			assert.Equal(t, []int64{1, 2}, labelIDsOfIssue(t, issue.ID))
			assert.Equal(t, []int64{2}, assigneeIDsOfIssue(t, issue.ID))
		})
	}

	t.Run("Single assignee", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		issue := submitNewIssue(t, reader, "/user2/repo1/issues/new", 1, map[string]string{"title": "single assignee", "assignee_id": "2"})
		assert.Empty(t, assigneeIDsOfIssue(t, issue.ID))
	})

	t.Run("Milestone and project in the URL", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		preset := func(session *TestSession) (milestone, project string) {
			page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo1/issues/new?milestone=1&project=1"), http.StatusOK).Body)
			return page.GetInputValueByID("milestone_id"), page.GetInputValueByID("project_id")
		}
		milestone, project := preset(reader)
		assert.Empty(t, milestone)
		assert.Empty(t, project)
		milestone, project = preset(writer)
		assert.Equal(t, "1", milestone)
		assert.Equal(t, "1", project)
	})

	t.Run("Project", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		reader.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/issues/new", map[string]string{"title": "project", "project_id": "1"}), http.StatusForbidden)
		unittest.AssertNotExistsBean(t, &issues_model.Issue{RepoID: 1, Title: "project"})
	})
}

func TestCreateIssueTemplateLabels(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		const markdownTemplate = ".forgejo/issue_template/question.md"
		const yamlTemplate = ".forgejo/issue_template/bug.yaml"
		const plainTemplate = ".forgejo/issue_template/plain.md"
		const pullTemplate = ".forgejo/PULL_REQUEST_TEMPLATE.md"

		files := forgery.MapFS{
			"README.md": forgery.MapFile("readme"),
			markdownTemplate: forgery.MapFile(`---
name: Question
about: Ask something
labels: question
---
Your question
`),
			yamlTemplate: forgery.MapFile(`name: Bug
about: Report a bug
labels: [bug, orglabel3]
body:
  - type: input
    id: version
    attributes:
      label: Version
`),
			plainTemplate: forgery.MapFile(`---
name: Plain
about: Presets no labels
---
Your text
`),
			pullTemplate: forgery.MapFile(`---
name: Change
about: Change something
labels: question
---
Your change
`),
		}
		writer, reader := loginUser(t, "user2"), loginUser(t, "user5")

		for _, ownerID := range []int64{2, 3} {
			owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: ownerID})
			t.Run(owner.Name, func(t *testing.T) {
				repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{Files: files})
				newLabel := func(name string) int64 {
					label := &issues_model.Label{RepoID: repo.ID, Name: name, Color: "#abcdef"}
					require.NoError(t, issues_model.NewLabel(db.DefaultContext, label))
					return label.ID
				}
				bug, question, secret := newLabel("bug"), newLabel("question"), newLabel("secret")
				yamlLabels := []int64{bug}
				if owner.IsOrganization() {
					yamlLabels = []int64{3, bug}
				}
				newIssue := repo.Link() + "/issues/new"
				all := fmt.Sprintf("%d,%d,%d", bug, question, secret)

				form := func(t *testing.T, session *TestSession, url string) (template, fieldsTemplate, labels, content string) {
					t.Helper()
					page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", url), http.StatusOK).Body)
					return page.GetInputValueByName("template"), page.GetInputValueByName("template-file"), page.GetInputValueByID("label_ids"), page.doc.Find("textarea[name=content]").Text()
				}

				t.Run("Markdown template", func(t *testing.T) {
					defer tests.PrintCurrentTest(t)()

					template, fieldsTemplate, labels, content := form(t, reader, newIssue+"?template="+url.QueryEscape(markdownTemplate))
					assert.Equal(t, markdownTemplate, template)
					assert.Empty(t, fieldsTemplate)
					assert.Equal(t, fmt.Sprint(question), labels)
					assert.Contains(t, content, "Your question")

					issue := submitNewIssue(t, reader, newIssue, repo.ID, map[string]string{"title": "markdown", "template": template, "label_ids": all, "content": "My question"})
					assert.Equal(t, []int64{question}, labelIDsOfIssue(t, issue.ID))
					assert.Equal(t, "My question", issue.Content)
				})

				t.Run("YAML template", func(t *testing.T) {
					defer tests.PrintCurrentTest(t)()

					template, fieldsTemplate, _, _ := form(t, reader, newIssue+"?template="+url.QueryEscape(yamlTemplate))
					assert.Equal(t, yamlTemplate, template)
					assert.Equal(t, yamlTemplate, fieldsTemplate)

					issue := submitNewIssue(t, reader, newIssue, repo.ID, map[string]string{"title": "yaml", "template": template, "template-file": fieldsTemplate, "label_ids": all, "form-field-version": "17.0"})
					assert.Equal(t, yamlLabels, labelIDsOfIssue(t, issue.ID))
					assert.Contains(t, issue.Content, "17.0")
				})

				t.Run("Template without labels", func(t *testing.T) {
					defer tests.PrintCurrentTest(t)()

					template, _, labels, _ := form(t, reader, newIssue+"?template="+url.QueryEscape(plainTemplate))
					assert.Equal(t, plainTemplate, template)
					assert.Empty(t, labels)

					issue := submitNewIssue(t, reader, newIssue, repo.ID, map[string]string{"title": "plain", "template": template, "label_ids": all, "content": "text"})
					assert.Empty(t, labelIDsOfIssue(t, issue.ID))
				})

				t.Run("No template", func(t *testing.T) {
					defer tests.PrintCurrentTest(t)()

					for i, template := range []string{"", "README.md", "missing.md", "../" + yamlTemplate} {
						issue := submitNewIssue(t, reader, newIssue, repo.ID, map[string]string{"title": fmt.Sprint("none ", i), "template": template, "label_ids": all, "content": "text"})
						assert.Empty(t, labelIDsOfIssue(t, issue.ID), template)
						assert.Equal(t, "text", issue.Content)
					}
				})

				t.Run("Writer", func(t *testing.T) {
					defer tests.PrintCurrentTest(t)()

					template, _, labels, _ := form(t, writer, newIssue+"?template="+url.QueryEscape(markdownTemplate))
					assert.Equal(t, markdownTemplate, template)
					assert.Equal(t, fmt.Sprint(question), labels)

					issue := submitNewIssue(t, writer, newIssue, repo.ID, map[string]string{"title": "without", "template": template, "label_ids": "", "content": "text"})
					assert.Empty(t, labelIDsOfIssue(t, issue.ID))
					assert.Equal(t, "text", issue.Content)
					issue = submitNewIssue(t, writer, newIssue, repo.ID, map[string]string{"title": "other", "template": template, "label_ids": fmt.Sprint(secret), "content": "text"})
					assert.Equal(t, []int64{secret}, labelIDsOfIssue(t, issue.ID))
				})

				t.Run("Pull request template", func(t *testing.T) {
					defer tests.PrintCurrentTest(t)()

					token := getTokenForLoggedInUser(t, writer, auth_model.AccessTokenScopeWriteRepository)
					MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/"+repo.FullName()+"/contents/new.txt", &api.CreateFileOptions{
						FileOptions:   api.FileOptions{NewBranchName: "change", Message: "change"},
						ContentBase64: "bmV3",
					}).AddTokenAuth(token), http.StatusCreated)

					compare := repo.Link() + "/compare/main...change"
					template, _, labels, content := form(t, reader, compare+"?expand=1")
					assert.Equal(t, pullTemplate, template)
					assert.Equal(t, fmt.Sprint(question), labels)
					assert.Contains(t, content, "Your change")

					writerTemplate, _, writerLabels, _ := form(t, writer, compare+"?expand=1")
					assert.Equal(t, template, writerTemplate)
					assert.Equal(t, labels, writerLabels)

					issue := submitNewIssue(t, reader, compare, repo.ID, map[string]string{"title": "pull", "template": template, "label_ids": all, "content": "My change"})
					assert.True(t, issue.IsPull)
					assert.Equal(t, []int64{question}, labelIDsOfIssue(t, issue.ID))
					assert.Equal(t, "My change", issue.Content)
				})
			})
		}
	})
}

func TestAPICreatePullMetadataNeedsWriteAccess(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 10})
	url := "/api/v1/repos/" + repo.FullName() + "/pulls"
	poster := getUserToken(t, "user13", auth_model.AccessTokenScopeWriteRepository)
	owner := getUserToken(t, "user12", auth_model.AccessTokenScopeWriteRepository)
	deadline := time.Date(2030, time.January, 2, 0, 0, 0, 0, time.UTC)

	pull := new(api.PullRequest)
	DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", url, &api.CreatePullRequestOption{
		Head: "user13:master", Base: "master", Title: "pull", Assignee: "missing", Assignees: []string{"user12"}, Labels: []int64{5}, Milestone: 5, Deadline: &deadline,
	}).AddTokenAuth(poster), http.StatusCreated), pull)
	assert.Nil(t, pull.Milestone)
	assert.Empty(t, pull.Labels)
	assert.Empty(t, pull.Assignees)
	assert.Nil(t, pull.Deadline)

	issue := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{RepoID: repo.ID, Index: pull.Index})
	edit := func(t *testing.T, token string, option *api.EditPullRequestOption) timeutil.TimeStamp {
		t.Helper()
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", fmt.Sprintf("%s/%d", url, pull.Index), option).AddTokenAuth(token), http.StatusCreated)
		return unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: issue.ID}).DeadlineUnix
	}
	unset := true
	assert.Zero(t, edit(t, poster, &api.EditPullRequestOption{Title: "new title", Deadline: &deadline}))
	assert.Equal(t, "new title", unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: issue.ID}).Title)
	assert.NotZero(t, edit(t, owner, &api.EditPullRequestOption{Deadline: &deadline}))
	assert.NotZero(t, edit(t, poster, &api.EditPullRequestOption{RemoveDeadline: &unset}))
	assert.Zero(t, edit(t, owner, &api.EditPullRequestOption{RemoveDeadline: &unset}))
}
