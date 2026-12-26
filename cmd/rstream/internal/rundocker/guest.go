// See LICENSE file in the project root for license information.

package rundocker

import (
	"errors"
	"os"
	"regexp"
	"strings"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/tunnelconfig"
)

var policyName = regexp.MustCompile("^[A-Z][A-Z0-9_]{0,62}$")

func (l *labelSpec) applyGuest(key, value string) error {
	if strings.TrimSpace(value) == "" {
		return rstream.ErrGuestPolicy
	}
	if l.guest == nil {
		l.guest = &tunnelconfig.GuestSpec{}
	}
	switch key {
	case "email-domains":
		for _, d := range strings.Split(value, ",") {
			d = strings.TrimSpace(d)
			if d == "" {
				return rstream.ErrGuestPolicy
			}
			l.guest.EmailDomains = append(l.guest.EmailDomains, d)
		}
	case "google-workspace":
		l.guest.GoogleWorkspace = &value
	case "github-org":
		l.guest.GitHubOrg = &value
	case "microsoft-tenant":
		l.guest.MicrosoftTenant = &value
	case "until":
		l.guest.Until = &value
	case "policy-ref":
		if !policyName.MatchString(value) {
			return errors.New("invalid guest policy reference")
		}
		path := os.Getenv("RSTREAM_GUEST_POLICY_" + value)
		if path == "" {
			return errors.New("guest policy reference is not enabled on this runner")
		}
		l.guest.PolicyFile = &path
	default:
		return errors.New("unsupported guest label. Use a runner policy reference for private inputs")
	}
	return nil
}
