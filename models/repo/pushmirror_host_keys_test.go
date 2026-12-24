// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package repo_test

import (
	"strings"
	"testing"

	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/git"
	"forgejo.org/modules/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	hostKeyEd25519     = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAboOZ3uyu7j1esMSHocyJ+BZKh+Z1XeqFoApaemw1Ly"
	hostKeyRSA         = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQDH+vh2P96Z/Bdmintn1LhBVSLrJtduCa+36DmDJVZibIuF2/cTN/LFuCZ0+vJfDPUmVjpc3DmTI+s3HWnlFQzBLgSSXID7SKIrYgfCVtwsAqNbgWZbxdOW1zrq6UeyBpaRzC98Wzg06RaPnzeAJTjkve8WDhPT4C+TIxtZPVCO6zcNuWqGnsTMkVjVJdCLnYcliybb4PIOcfBXU8c77lWsTb39j/bkzWaSD53RW3ajGmjq/rD2UaMJRLh7Df+yQpeMoI+JYxqKduSud7CNCUUKLz+g+sLvIEL7MWvt9NiZPfkwZwik1VnbY0BlIa7EIWlbKhCN+ZXgFoqrtFI2+oijdo4ToOr0be2faCE/fvRAzDQxmM8qngZ3w3XGEFK+PaZJ0uBAu+se/CTujUULi5aQFsBpU0Tr80VNeae5fum8uWifD/4KCXIYd8denin0FwG6rmzO4/8NH5PORaatxEb8JRUxbDMa0HwXpOE06ysLsOtBc9rKDW1eHUmBKf/sSHs="
	hostKeyCertificate = "ssh-ed25519-cert-v01@openssh.com AAAAIHNzaC1lZDI1NTE5LWNlcnQtdjAxQG9wZW5zc2guY29tAAAAIOoeNx3ky0e94FPPGN1hNfa1zusDam+tdwMJ0+oI9gbQAAAAIAboOZ3uyu7j1esMSHocyJ+BZKh+Z1XeqFoApaemw1LyAAAAAAAAAAAAAAACAAAABHRlc3QAAAAPAAAAC2V4YW1wbGUuY29tAAAAAAAAAAD//////////wAAAAAAAAAAAAAAAAAAADMAAAALc3NoLWVkMjU1MTkAAAAgf/6SVlgl5KCGzWuIWcdwzDxG55rFC6jjvauy4gec+lkAAABTAAAAC3NzaC1lZDI1NTE5AAAAQBhtgsjDu+BgDjYZzsi53ikSwphR0F11CfSdKlrhkiQJ6jMjPst3YzXqmQsVHabGhI7KFH/vHGPBs29Ae2gTGQQ="
)

func TestPushMirrorSetHostKeys(t *testing.T) {
	const entry = "* " + hostKeyEd25519 + "\n"

	for name, testCase := range map[string]struct{ address, text, expected string }{
		"Key":                    {"ssh://git@example.com/a.git", hostKeyEd25519, entry},
		"Comment":                {"ssh://git@example.com/a.git", hostKeyEd25519 + " root@example.com on the server", entry},
		"Lines":                  {"ssh://git@example.com/a.git", "# example.com\r\n\r\n" + hostKeyEd25519 + "\r\n  " + hostKeyRSA + "  \r\n", entry + "* " + hostKeyRSA + "\n"},
		"Host":                   {"ssh://git@example.com/a.git", "Example.com " + hostKeyEd25519, entry},
		"OneOfSeveralHosts":      {"ssh://git@example.com/a.git", "192.0.2.1,example.com " + hostKeyEd25519, entry},
		"HostWithPort":           {"ssh://git@example.com:2222/a.git", "[example.com]:2222 " + hostKeyEd25519, entry},
		"HostWithoutPort":        {"ssh://git@example.com:2222/a.git", "example.com " + hostKeyEd25519, entry},
		"IPv6":                   {"ssh://git@[2001:db8::1]/a.git", "2001:db8::1 " + hostKeyEd25519, entry},
		"IPv6WithPort":           {"ssh://git@[2001:db8::1]:2222/a.git", "[2001:db8::1]:2222 " + hostKeyEd25519, entry},
		"AddressWithoutProtocol": {"git@example.com:a.git", "example.com " + hostKeyEd25519, entry},
		"CertificateAuthority":   {"ssh://git@example.com/a.git", "@cert-authority * " + hostKeyEd25519, "@cert-authority " + entry},
		"OwnOutput":              {"ssh://git@example.com/a.git", "@cert-authority " + entry + entry, "@cert-authority " + entry + entry},
	} {
		t.Run(name, func(t *testing.T) {
			m := &repo_model.PushMirror{RemoteAddress: testCase.address, PublicKey: "key"}
			require.NoError(t, m.SetHostKeys(testCase.text))
			assert.Equal(t, testCase.expected, m.HostKeys)

			require.NoError(t, m.SetHostKeys(" \r\n"))
			assert.Equal(t, testCase.expected, m.HostKeys)
		})
	}

	for name, text := range map[string]string{
		"OtherHost":        "example.org " + hostKeyEd25519,
		"ExcludedHost":     "!example.com,* " + hostKeyEd25519,
		"OtherPort":        "[example.com]:2222 " + hostKeyEd25519,
		"OtherAuthority":   "@cert-authority *.example.org " + hostKeyEd25519,
		"HashedHost":       "|1|F1E1KeoE/eEWhi10WpGv4OdiO6Y=|3988QV0VE8wmZL7suNrYQLITLCg= " + hostKeyEd25519,
		"Revoked":          "@revoked * " + hostKeyEd25519,
		"Certificate":      hostKeyCertificate,
		"Fingerprint":      "SHA256:uNiVztksCsDhcc0u9e8BrMXVZYvR0iYQyDRtRWqXbyk",
		"KeyOfAnotherType": strings.Replace(hostKeyEd25519, "ssh-ed25519", "ssh-rsa", 1),
		"OneInvalidLine":   hostKeyEd25519 + "\nssh-ed25519 invalid",
		"OnlyComments":     "# no key",
		"TooLong":          strings.Repeat(hostKeyRSA+"\n", 20),
		"TooLongIfStored":  strings.Repeat(hostKeyEd25519+"\n", 100),
	} {
		t.Run(name, func(t *testing.T) {
			m := &repo_model.PushMirror{RemoteAddress: "ssh://git@example.com/a.git", PublicKey: "key", HostKeys: entry}
			require.ErrorIs(t, m.SetHostKeys(text), util.ErrInvalidArgument)
			assert.Equal(t, entry, m.HostKeys)
		})
	}

	t.Run("WithoutSSH", func(t *testing.T) {
		require.ErrorIs(t, (&repo_model.PushMirror{RemoteAddress: "https://example.com/a.git"}).SetHostKeys(hostKeyEd25519), util.ErrInvalidArgument)
		require.ErrorIs(t, (&repo_model.PushMirror{RemoteAddress: "ssh://git@example.com/a.git"}).SetHostKeys(hostKeyEd25519), util.ErrInvalidArgument)
	})
}

func TestPushMirrorStoredHostKeys(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())
	repo := &repo_model.Repository{OwnerName: "user2", Name: "host-keys"}
	require.NoError(t, git.InitRepository(t.Context(), repo.RepoPath(), true, git.Sha1ObjectFormat.Name()))
	mirror := func() *repo_model.PushMirror {
		return &repo_model.PushMirror{Repo: repo, RemoteName: "remote_mirror_test", RemoteAddress: "ssh://git@example.com/a.git", PublicKey: "key"}
	}

	m := mirror()
	require.NoError(t, m.LoadHostKeys(t.Context()))
	assert.Empty(t, m.HostKeys)
	require.NoError(t, m.DeleteHostKeys(t.Context()))

	for _, hostKeys := range []string{hostKeyEd25519 + "\n" + hostKeyRSA, "@cert-authority * " + hostKeyRSA} {
		require.NoError(t, m.SetHostKeys(hostKeys))
		require.NoError(t, m.SaveHostKeys(t.Context()))
		loaded := mirror()
		require.NoError(t, loaded.LoadHostKeys(t.Context()))
		assert.Equal(t, m.HostKeys, loaded.HostKeys)
	}

	for _, broken := range []string{"", "ssh-ed25519 invalid"} {
		m.HostKeys = broken
		require.NoError(t, m.SaveHostKeys(t.Context()))
		loaded := mirror()
		require.Error(t, loaded.LoadHostKeys(t.Context()))
		assert.Empty(t, loaded.HostKeys)
	}

	require.NoError(t, m.DeleteHostKeys(t.Context()))
	require.NoError(t, m.LoadHostKeys(t.Context()))
	assert.Empty(t, m.HostKeys)
}
