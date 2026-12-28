// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package install

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"forgejo.org/modules/setting"
	"forgejo.org/modules/test"
	"forgejo.org/modules/translation"

	"github.com/PuerkitoBio/goquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstallUpdateCheckerServer(t *testing.T) {
	// Not enabled by default. Their texts name the server themselves, because Forgejo's misspell it.
	defer test.MockVariableValue(&setting.Langs, append(slices.Clone(setting.Langs), "et", "ta"))()
	defer test.MockVariableValue(&setting.Names, append(slices.Clone(setting.Names), "Eesti", "Tamil"))()
	translation.InitLocales(t.Context())
	r := Routes()

	for _, lang := range setting.Langs {
		t.Run(lang, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/?lang="+lang, nil))
			require.Equal(t, http.StatusOK, w.Code)

			page, err := goquery.NewDocumentFromReader(w.Body)
			require.NoError(t, err)
			assert.Equal(t, lang, page.Find("html").AttrOr("lang", ""))
			help := page.Find(".inline.field:has(input[name=enable_update_checker]) .help").Text()
			assert.Contains(t, help, "release.forkejo.org")
			assert.NotContains(t, help, "forgejo.org")
		})
	}
}
