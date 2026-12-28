//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go/webtty"
)

func TestWebTTYKeyringClassicalSigners(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	run := func(fail bool, args ...string) string {
		t.Helper()
		cmd := newWebTTYKeyringCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(append(args, "--file", path))
		if err := cmd.Execute(); (err != nil) != fail {
			t.Fatalf("%s: unexpected result: %v", args[0], err)
		}
		return strings.TrimSpace(out.String())
	}
	check := func(fingerprint string, legacy bool) {
		t.Helper()
		keys, err := webtty.LoadKeyring(path)
		if err != nil {
			t.Fatal(err)
		}
		if keys.Fingerprint() != fingerprint {
			t.Fatal("unexpected fingerprint")
		}
		for _, suite := range []webtty.CryptoSuiteID{webtty.CryptoSuiteXWingComposite, webtty.CryptoSuiteXWingP384, webtty.CryptoSuiteXWingP256} {
			_, err := keys.PublicFor(suite, time.Now())
			if (err != nil) != (suite == webtty.CryptoSuiteXWingP256 && !legacy) {
				t.Fatalf("suite %d: unexpected result: %v", suite, err)
			}
		}
	}
	original := run(false, "create", "--valid-for", "1h")
	current := run(false, "add-signer", "--expect", original)
	run(true, "add-signer", "--expect", current, "--signature", "ecdsa-p384-sha384")
	check(current, false)
	next := run(false, "add-signer", "--expect", current, "--signature", "ecdsa-p256-sha256")
	check(next, true)
}
