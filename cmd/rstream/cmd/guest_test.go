// See LICENSE file in the project root for license information.

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rstreamlabs/rstream-go"
	"github.com/spf13/cobra"
)

func TestGuestFlags(t *testing.T) {
	if rstream.FIPSProfileEnabled() {
		t.Skip("not available")
	}
	cases := []struct{ args, method string }{
		{"--http --guest-email alex@example.org --guest-email dev@example.org --guest-email-domain example.net --challenge-mode --token-auth", "email"},
		{"--http --guest-github-org atelier", "github_org"},
		{"--http --guest-google-workspace atelier.example", "google_workspace"},
		{"--http --guest-microsoft-tenant 11111111-2222-4333-8444-555555555555", "microsoft_tenant"},
		{"--http --guest-password-file -", "password"},
		{"--http --guest-email user@example.org --guest-password-file -", ""},
		{"--http --guest-email user@example.org --guest-until 2000-01-01T10:00:00Z", ""},
		{"--http --guest-email-domain *.example.org", ""},
		{"--http --guest-until 2090-10-10T00:00:00Z", ""},
		{"--http --guest-email user@example.org --guest-google-workspace=", ""},
		{"--http --guest-github-org atelier --rstream-auth", ""},
		{"--http --guest-password=false", ""},
		{"--http --guest-password-file=", ""},
		{"--http --guest-email a@example.com --no-publish", ""},
		{"--http --guest-email a@example.com --mtls", ""},
		{"--tcp --guest-email a@example.com", ""},
	}
	for _, tc := range cases {
		cmd := &cobra.Command{}
		addForwardFlags(cmd)
		cmd.SetIn(strings.NewReader("a-long-test-password-1234\n"))
		if err := cmd.ParseFlags(strings.Fields(tc.args)); err != nil {
			t.Fatal(err)
		}
		props, err := newTunnelPropertiesFromFlags(cmd)
		if tc.method == "" {
			if err == nil {
				t.Errorf("accepted %s", tc.args)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.args, err)
			continue
		}
		method, err := props.GuestMethod()
		if err != nil || method != tc.method {
			t.Error("wrong method", tc.args)
		}
		if method == "email" && len(props.Guest.Emails) != 2 {
			t.Fatal("addresses dropped")
		}
	}
}

func TestGuestFiles(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "private")
	if err := os.WriteFile(file, []byte("only-for-a-local-fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--guest-password-file", file}, {"--read-write", "--guest-email", "a@example.org"}, {"--guest-github-org", "atelier", "--password-file", file}} {
		cmd := newFilesCmd()
		if err := cmd.ParseFlags(args); err != nil {
			t.Fatal(err)
		}
		if err := runFiles(cmd, []string{root}); err == nil || !strings.Contains(err.Error(), "guest") {
			t.Errorf("expected guest error, got %v", err)
		}
	}
	mode, err := filesAccess(rstream.TunnelProperties{GuestAuth: rstream.StringPtr("email"), TokenAuth: rstream.BoolPtr(true)}, false)
	if err != nil || mode != "guest_or_token" {
		t.Fatal("incorrect mixed access")
	}
}

func TestGuestPolicyInput(t *testing.T) {
	if rstream.FIPSProfileEnabled() {
		t.Skip("unavailable")
	}
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{"emails: [alex@example.org]", true}, {"passwordFile: /etc/unknown", false}, {"policyFile: another", false}, {"githubOrg: atelier\n---\n", false}, {"unknown: private", false}, {"", false},
	} {
		cmd := &cobra.Command{}
		addForwardFlags(cmd)
		cmd.SetIn(strings.NewReader(tc.body))
		if err := cmd.ParseFlags([]string{"--http", "--guest-policy-file", "-"}); err != nil {
			t.Fatal(err)
		}
		props, err := newTunnelPropertiesFromFlags(cmd)
		if (err == nil) != tc.ok || err == nil && props.Guest == nil {
			t.Errorf("unexpected policy result %v", err)
		}
	}
}
