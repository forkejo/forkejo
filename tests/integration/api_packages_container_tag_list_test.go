// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"forgejo.org/tests"

	oci "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
)

func TestPackageContainerTagListLimit(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const image = "/v2/user2/tag-list-limit"

	upload := func(content string) string {
		digest := "sha256:" + sha256Hash(content)
		MakeRequest(t, NewRequestWithBody(t, "POST", fmt.Sprintf("%s/blobs/uploads?digest=%s", image, digest), strings.NewReader(content)).
			AddBasicAuth("user2"), http.StatusCreated)
		return fmt.Sprintf(`"digest":"%s","size":%d`, digest, len(content))
	}
	manifest := fmt.Sprintf(`{"schemaVersion":2,"mediaType":"%s","config":{"mediaType":"%s",%s},"layers":[{"mediaType":"%s",%s}]}`,
		oci.MediaTypeImageManifest, oci.MediaTypeImageConfig, upload("{}"), oci.MediaTypeImageLayer, upload("layer"))
	for _, tag := range []string{"a", "b", "c"} {
		MakeRequest(t, NewRequestWithBody(t, "PUT", image+"/manifests/"+tag, strings.NewReader(manifest)).
			AddBasicAuth("user2").
			SetHeader("Content-Type", oci.MediaTypeImageManifest), http.StatusCreated)
	}

	var anonymous struct {
		Token string `json:"token"`
	}
	DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", "/v2/token"), http.StatusOK), &anonymous)

	for _, testCase := range []struct {
		query string
		tags  []string
		next  string
	}{
		{"", []string{"a", "b", "c"}, "last=c"},
		{"?n=9223372036854775807", []string{"a", "b", "c"}, "last=c&n=9223372036854775807"},
		{"?n=9223372036854775808", []string{"a", "b", "c"}, "last=c&n=9223372036854775807"},
		{"?n=9223372036854775807&last=a", []string{"b", "c"}, "last=c&n=9223372036854775807"},
		{"?n=9223372036854775807&last=c", []string{}, ""},
		{"?n=3", []string{"a", "b", "c"}, "last=c&n=3"},
		{"?n=2", []string{"a", "b"}, "last=b&n=2"},
		{"?n=2&last=b", []string{"c"}, "last=c&n=2"},
		{"?n=0", []string{}, ""},
		{"?n=-1", []string{"a", "b", "c"}, "last=c"},
		{"?n=invalid", []string{}, ""},
	} {
		t.Run(testCase.query, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			resp := MakeRequest(t, NewRequest(t, "GET", image+"/tags/list"+testCase.query).
				AddTokenAuth("Bearer "+anonymous.Token), http.StatusOK)

			var tagList struct {
				Tags []string `json:"tags"`
			}
			DecodeJSON(t, resp, &tagList)
			assert.Equal(t, testCase.tags, tagList.Tags)

			link := ""
			if testCase.next != "" {
				link = fmt.Sprintf(`<%s/tags/list?%s>; rel="next"`, image, testCase.next)
			}
			assert.Equal(t, link, resp.Header().Get("Link"))
		})
	}
}
