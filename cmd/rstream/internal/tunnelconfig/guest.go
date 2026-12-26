// See LICENSE file in the project root for license information.

package tunnelconfig

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/configdecode"
)

type GuestSpec struct {
	Emails          []string `yaml:"emails,omitempty"`
	EmailDomains    []string `yaml:"emailDomains,omitempty"`
	GoogleWorkspace *string  `yaml:"googleWorkspace,omitempty"`
	GitHubOrg       *string  `yaml:"githubOrg,omitempty"`
	MicrosoftTenant *string  `yaml:"microsoftTenant,omitempty"`
	PasswordFile    *string  `yaml:"passwordFile,omitempty"`
	PolicyFile      *string  `yaml:"policyFile,omitempty"`
	Until           *string  `yaml:"until,omitempty"`
}

// ReadPassword reads one bounded line, stripping only a final line ending.
func ReadPassword(reader io.Reader) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, 4099))
	defer clear(raw)
	if err != nil {
		return "", errors.New("cannot read password")
	}
	value := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if len(value) == 0 || len(value) > 4096 || strings.ContainsAny(value, "\x00\n\r") {
		return "", errors.New("password must contain 1–4096 bytes and no newline or NUL")
	}
	return value, nil
}

func openSecret(path, root string) (*os.File, error) {
	invalid := errors.New("guest file must be a readable regular file outside the shared path")
	abs, err := filepath.Abs(path)
	if err != nil || path == "" {
		return nil, invalid
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, invalid
	}
	if root != "" {
		base, e := filepath.EvalSymlinks(root)
		if e != nil {
			return nil, invalid
		}
		for _, candidate := range []string{abs, resolved} {
			rel, e := filepath.Rel(base, candidate)
			if e != nil || filepath.IsLocal(rel) {
				return nil, invalid
			}
		}
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return nil, invalid
	}
	f, err := os.Open(resolved)
	if err != nil {
		return nil, invalid
	}
	return f, nil
}

func GuestPassword(path, root string) (string, error) {
	file, err := openSecret(path, root)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return ReadPassword(file)
}

func (spec GuestSpec) Resolve() (*rstream.GuestAccess, error) {
	for _, value := range []*string{spec.GoogleWorkspace, spec.GitHubOrg, spec.MicrosoftTenant, spec.PasswordFile, spec.PolicyFile, spec.Until} {
		if value != nil && strings.TrimSpace(*value) == "" {
			return nil, rstream.ErrGuestPolicy
		}
	}
	if spec.PolicyFile != nil {
		if spec.Emails != nil || spec.EmailDomains != nil || spec.GoogleWorkspace != nil || spec.GitHubOrg != nil || spec.MicrosoftTenant != nil || spec.PasswordFile != nil || spec.Until != nil {
			return nil, rstream.ErrGuestPolicy
		}
		file, err := openSecret(*spec.PolicyFile, "")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return ReadGuestPolicy(file, true)
	}
	g := &rstream.GuestAccess{Emails: spec.Emails, EmailDomains: spec.EmailDomains}
	if spec.GoogleWorkspace != nil {
		g.GoogleWorkspace = *spec.GoogleWorkspace
	}
	if spec.GitHubOrg != nil {
		g.GitHubOrg = *spec.GitHubOrg
	}
	if spec.MicrosoftTenant != nil {
		g.MicrosoftTenant = *spec.MicrosoftTenant
	}
	if spec.Until != nil {
		g.Until = *spec.Until
	}
	if spec.PasswordFile != nil {
		password, err := GuestPassword(*spec.PasswordFile, "")
		if err != nil {
			return nil, err
		}
		g.Password = password
	}
	return g, nil
}

// ReadGuestPolicy accepts only a single mapping. Piped policies cannot name files.
func ReadGuestPolicy(reader io.Reader, allowPasswordFile bool) (*rstream.GuestAccess, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, 65537))
	defer clear(raw)
	var nested GuestSpec
	if err != nil || len(raw) > 65536 || configdecode.YAML(raw, &nested) != nil || nested.PolicyFile != nil || (!allowPasswordFile && nested.PasswordFile != nil) {
		return nil, rstream.ErrGuestPolicy
	}
	return nested.Resolve()
}
