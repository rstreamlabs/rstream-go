// See LICENSE file in the project root for license information.

package rstream

import (
	"errors"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rstreamlabs/rstream-go/pb"
)

// GuestAccess is private creation data. Only the method is suitable for inventory.
type GuestAccess struct {
	Password        string   `json:"-" yaml:"-"`
	Emails          []string `json:"emails,omitempty" yaml:"emails,omitempty"`
	EmailDomains    []string `json:"emailDomains,omitempty" yaml:"emailDomains,omitempty"`
	GoogleWorkspace string   `json:"googleWorkspace,omitempty" yaml:"googleWorkspace,omitempty"`
	GitHubOrg       string   `json:"githubOrg,omitempty" yaml:"githubOrg,omitempty"`
	MicrosoftTenant string   `json:"microsoftTenant,omitempty" yaml:"microsoftTenant,omitempty"`
	Until           string   `json:"until,omitempty" yaml:"until,omitempty"`
}

var guestDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
var guestOrg = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,37}[a-z0-9])?$")
var guestTenant = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
var ErrGuestPolicy = errors.New("choose one guest method with valid recipients and an optional future RFC3339 deadline")

func validGuestEmail(address string) bool {
	if len(address) > 254 {
		return false
	}
	parts, err := mail.ParseAddress(address)
	if err != nil || parts.Address != address || parts.Name != "" {
		return false
	}
	local, host, ok := strings.Cut(address, "@")
	return ok && len(local) > 0 && len(local) <= 64 && guestDomain.MatchString(strings.ToLower(host))
}

func (p GuestAccess) validate(password bool, now time.Time) (string, error) {
	count := 0
	method := ""
	for _, choice := range []struct {
		name string
		set  bool
	}{
		{"email", len(p.Emails)+len(p.EmailDomains) > 0},
		{"google_workspace", p.GoogleWorkspace != ""},
		{"github_org", p.GitHubOrg != ""},
		{"microsoft_tenant", p.MicrosoftTenant != ""},
		{"password", password},
	} {
		if choice.set {
			method = choice.name
			count++
		}
	}
	if p.Emails != nil && len(p.Emails) == 0 || p.EmailDomains != nil && len(p.EmailDomains) == 0 || count != 1 || len(p.Emails)+len(p.EmailDomains) > 128 {
		return "", ErrGuestPolicy
	}
	if p.Until != "" {
		end, err := time.Parse(time.RFC3339, p.Until)
		if err != nil || !end.After(now) {
			return "", ErrGuestPolicy
		}
	}
	for _, address := range p.Emails {
		if !validGuestEmail(address) {
			return "", ErrGuestPolicy
		}
	}
	for _, d := range p.EmailDomains {
		if !validGuestDomain(d) {
			return "", ErrGuestPolicy
		}
	}
	if p.GoogleWorkspace != "" && !validGuestDomain(p.GoogleWorkspace) {
		return "", ErrGuestPolicy
	}
	if p.GitHubOrg != "" && (!guestOrg.MatchString(strings.ToLower(p.GitHubOrg)) || strings.Contains(p.GitHubOrg, "--")) {
		return "", ErrGuestPolicy
	}
	if p.MicrosoftTenant != "" && !guestTenant.MatchString(strings.ToLower(p.MicrosoftTenant)) {
		return "", ErrGuestPolicy
	}
	return method, nil
}

func validGuestDomain(d string) bool {
	return len(d) <= 253 && guestDomain.MatchString(strings.ToLower(d))
}

// GuestGrant restricts guest creation in a token. Password grants the method only.
type GuestGrant struct {
	Emails          []string `json:"emails,omitempty" yaml:"emails,omitempty"`
	EmailDomains    []string `json:"emailDomains,omitempty" yaml:"emailDomains,omitempty"`
	GoogleWorkspace string   `json:"googleWorkspace,omitempty" yaml:"googleWorkspace,omitempty"`
	GitHubOrg       string   `json:"githubOrg,omitempty" yaml:"githubOrg,omitempty"`
	MicrosoftTenant string   `json:"microsoftTenant,omitempty" yaml:"microsoftTenant,omitempty"`
	Until           string   `json:"until,omitempty" yaml:"until,omitempty"`

	Password  bool `json:"password,omitempty"`
	TokenAuth bool `json:"-"`
}

func (g *GuestGrant) scope() (map[string]any, error) {
	policy := GuestAccess{Emails: g.Emails, EmailDomains: g.EmailDomains, GoogleWorkspace: g.GoogleWorkspace, GitHubOrg: g.GitHubOrg, MicrosoftTenant: g.MicrosoftTenant, Until: g.Until}
	kind, err := policy.validate(g.Password, time.Now())
	if err != nil {
		return nil, err
	}
	return map[string]any{"guests": g, "filters": map[string]any{"guest_auth": kind, "token_auth": g.TokenAuth}}, nil
}

func (g GuestAccess) String() string   { return "[guest policy]" }
func (g GuestAccess) GoString() string { return g.String() }

// Clone returns an independent policy for reconnection.
func (g *GuestAccess) Clone() *GuestAccess {
	if g == nil {
		return nil
	}
	out := *g
	out.Emails = slices.Clone(g.Emails)
	out.EmailDomains = slices.Clone(g.EmailDomains)
	return &out
}

// GuestMethod validates the requested guest configuration before publication.
func (props TunnelProperties) GuestMethod() (string, error) {
	if props.GuestAuth != nil {
		return "", errors.New("guest_auth is read-only")
	}
	g := props.Guest
	if g == nil {
		return "", nil
	}
	if FIPSProfileEnabled() || props.Protocol == nil || *props.Protocol != ProtocolHTTP || props.Publish != nil && !*props.Publish || props.MTLSAuth != nil && *props.MTLSAuth || props.RstreamAuth != nil && *props.RstreamAuth || props.TLSMode != nil && *props.TLSMode == TLSModePassthrough {
		return "", errors.New("guest access requires published HTTP without rstream Auth or mTLS")
	}
	if g.Password != "" && !strongGuestPassword(g.Password) {
		return "", errors.New("use a guest password of 16 or more characters with at least six distinct characters and at most 256 bytes")
	}
	return g.validate(g.Password != "", time.Now())
}

func strongGuestPassword(password string) bool {
	if !utf8.ValidString(password) || len(password) > 256 || utf8.RuneCountInString(strings.TrimSpace(password)) < 16 || strings.ContainsAny(password, "\x00\r\n") {
		return false
	}
	seen := make(map[rune]bool)
	for _, r := range strings.ToLower(password) {
		seen[r] = true
	}
	return len(seen) >= 6
}

func (props TunnelProperties) guestRequest(details *ServerDetails) (*pb.GuestAccess, error) {
	method, err := props.GuestMethod()
	if err != nil || method == "" {
		return nil, err
	}
	if details == nil || !slices.Contains(details.GuestMethods, method) {
		return nil, errors.New("the Engine does not advertise this guest method for the current plan")
	}
	g := props.Guest
	return &pb.GuestAccess{Emails: slices.Clone(g.Emails), EmailDomains: slices.Clone(g.EmailDomains), GoogleWorkspace: g.GoogleWorkspace, GithubOrg: g.GitHubOrg, MicrosoftTenant: g.MicrosoftTenant, Until: g.Until, Password: g.Password}, nil
}
