// Copyright 2025 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"

	system_model "forgejo.org/models/system"
	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/modules/translation"
	"forgejo.org/modules/updatechecker"
	"forgejo.org/services/cron"
	"forgejo.org/tests"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var commonEntries = []string{
	"delete_inactive_accounts",
	"delete_repo_archives",
	"delete_missing_repos",
	"git_gc_repos",
	"resync_all_hooks",
	"reinit_missing_repos",
	"sync_external_users",
	"repo_health_check",
	"delete_generated_repository_avatars",
	"sync_repo_branches",
	"sync_repo_tags",
}

var sshEntries = []string{
	"resync_all_sshkeys",
	"resync_all_sshprincipals",
}

// Check cron options on /admin, including those that are available conditionally
func testAssertAdminDashboardOptions(t *testing.T, page *HTMLDoc, locale translation.Locale, expectSSH bool) {
	for _, entry := range commonEntries {
		page.AssertSelection(t, page.FindByText("table tr td", locale.TrString(fmt.Sprintf("admin.dashboard.%s", entry))), true)
		page.AssertSelection(t, page.Find(fmt.Sprintf("table tr td button[value='%s']", entry)), true)
	}
	for _, entry := range sshEntries {
		page.AssertSelection(t, page.FindByText("table tr td", locale.TrString(fmt.Sprintf("admin.dashboard.%s", entry))), expectSSH)
		page.AssertSelection(t, page.Find(fmt.Sprintf("table tr td button[value='%s']", entry)), expectSSH)
	}
}

func TestAdminDashboard(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	session := loginUser(t, "user1")
	locale := translation.NewLocale("en-US")
	url := "/admin"

	t.Run("SSH disabled", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&setting.SSH.Disabled, true)()

		page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", url), http.StatusOK).Body)
		testAssertAdminDashboardOptions(t, page, locale, false)
	})

	t.Run("SSH enabled, but built-in", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&setting.SSH.Disabled, false)()
		defer test.MockVariableValue(&setting.SSH.StartBuiltinServer, true)()

		page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", url), http.StatusOK).Body)
		testAssertAdminDashboardOptions(t, page, locale, false)
	})

	t.Run("SSH enabled and external", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&setting.SSH.Disabled, false)()
		defer test.MockVariableValue(&setting.SSH.StartBuiltinServer, false)()

		page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", url), http.StatusOK).Body)
		testAssertAdminDashboardOptions(t, page, locale, true)
	})

	t.Run("System status", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		// Check data units translations in the System status table
		selector := ".table[hx-get='/admin/system_status'] > dl > dd"
		// ...in English
		page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", url), http.StatusOK).Body)
		assert.Contains(t, page.Find(selector).Text(), "MiB")

		// ...in another language
		lang := session.GetCookie("lang")
		lang.Value = "ru-RU"
		session.SetCookie(lang)

		page = NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", url), http.StatusOK).Body)
		assert.Contains(t, page.Find(selector).Text(), "МиБ")
	})
}

func TestAdminDashboardUpdateNotice(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValue(&setting.AppVer, "17.0.4-2")()

	session := loginUser(t, "user1")
	notice := func(t *testing.T) *goquery.Selection {
		t.Helper()
		page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", "/admin"), http.StatusOK).Body)
		return page.Find(".admin-setting-content > .flash-error")
	}

	t.Run("Stored result of Forgejo", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		require.NoError(t, system_model.SaveAppStateContent(t.Context(), "update-checker", `{"SupportedVersions":["15.0.14","17.0.4"]}`))
		assert.Zero(t, notice(t).Length())
	})

	t.Run("Current release", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		require.NoError(t, updatechecker.UpdateRemoteVersion(t.Context(), []string{"17.0.4-2"}, nil))
		assert.Zero(t, notice(t).Length())
	})

	for _, version := range []string{"17.0.4-10", "17.0.5-1"} {
		t.Run("New release "+version, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			require.NoError(t, updatechecker.UpdateRemoteVersion(t.Context(), []string{version}, nil))
			assert.Contains(t, notice(t).Text(), version)
			assert.Equal(t, "https://forkejo.org/forkejo/forkejo/releases", notice(t).Find("a").AttrOr("href", ""))
		})
	}

	// The last one, because it stores an error.
	t.Run("Feed", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&net.DefaultResolver, &net.Resolver{
			PreferGo: true,
			Dial: func(context.Context, string, string) (net.Conn, error) {
				return nil, errors.New("no network in tests")
			},
		})()

		cron.GetTask("update_checker").Run()
		assert.Contains(t, notice(t).Text(), "lookup release.forkejo.org")
	})
}
