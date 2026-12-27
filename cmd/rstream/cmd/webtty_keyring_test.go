// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rstreamlabs/rstream-go/webtty"
)

func TestWebTTYKeyringLifecycleFIPSCompatible(t *testing.T) {
	dir := t.TempDir()
	source, path := filepath.Join(dir, "identity.json"), filepath.Join(dir, "keys.json")
	legacy, err := webtty.LoadOrCreateWebTTYEndpointIdentityFile(source)
	if err != nil {
		t.Fatal(err)
	}
	initial, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	run := func(wantError bool, args ...string) string {
		t.Helper()
		cmd := newWebTTYKeyringCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(append(args, "--file", path))
		err := cmd.Execute()
		if (err != nil) != wantError {
			t.Fatalf("%s: unexpected result: %v", args[0], err)
		}
		if strings.Contains(out.String(), webtty.EncodeE2EKeyMaterial(legacy.Signing.PrivateKey)) {
			t.Fatal("printed a private key")
		}
		return strings.TrimSpace(out.String())
	}
	run(true, "import", "--source", source)
	first := run(false, "import", "--source", source, "--valid-for", "24h")
	run(true, "import", "--source", source, "--valid-for", "24h")
	if first == "" || first != run(false, "fingerprint") {
		t.Fatal("missing or inconsistent fingerprint")
	}
	pub, err := webtty.ParsePublicKeyring([]byte(run(false, "public")))
	if err != nil || pub.ID() != webtty.EncodeE2EKeyMaterial(legacy.Signing.KeyID) {
		t.Fatalf("wrong import: %v", err)
	}
	run(true, "rotate", "--expect", first, "--valid-for", "24h", "--encryption", "unknown")
	second := run(false, "rotate", "--expect", first, "--valid-for", "24h", "--encryption", webtty.CurrentWebTTYKeyAlgorithm())
	if second == first {
		t.Fatal("fingerprint unchanged")
	}
	run(true, "revoke", "--expect", first)
	run(false, "revoke", "--expect", second)
	pub, err = pub.AcceptUpdate([]byte(run(false, "public")), time.Now())
	if err != nil || pub.Active(time.Now()) {
		t.Fatalf("invalid revocation: %v", err)
	}
	after, err := os.ReadFile(source)
	if err != nil || !bytes.Equal(initial, after) {
		t.Fatal("import modified the existing identity")
	}
}

func TestWebTTYKeyringInstallUpdateFIPSCompatible(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keys")
	pin := path + ".pub"
	candidate := path + ".next"
	run := func(fail bool, args ...string) string {
		t.Helper()
		cmd := newWebTTYKeyringCommand()
		var output bytes.Buffer
		cmd.SetOut(&output)
		cmd.SetErr(&output)
		cmd.SetArgs(args)
		if err := cmd.Execute(); (err != nil) != fail {
			t.Fatalf("%s: unexpected result: %v", args[0], err)
		}
		return strings.TrimSpace(output.String())
	}
	first := run(false, "create", "--file", path, "--valid-for", "1h")
	export := func(name string) {
		t.Helper()
		data := run(false, "public", "--file", path)
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	export(pin)
	trusted, err := webtty.LoadPublicKeyring(pin)
	if err != nil {
		t.Fatal(err)
	}
	run(true, "rotate-key", "--file", path, "--expect", first)
	second := run(false, "rotate-key", "--file", path, "--expect", first, "--key-id", trusted.ID())
	export(candidate)
	if got := run(false, "accept", "--file", pin, "--source", candidate, "--expect", first); got != second {
		t.Fatal("unexpected public fingerprint")
	}
	run(true, "accept", "--file", pin, "--source", candidate, "--expect", first)
	run(true, "revoke-key", "--file", path, "--expect", second, "--key-id", trusted.ID())
}
