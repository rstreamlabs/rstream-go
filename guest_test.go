// See LICENSE file in the project root for license information.

package rstream

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestGuestCreation(t *testing.T) {
	if FIPSProfileEnabled() {
		t.Skip("guest methods are disabled")
	}
	secret := "example-only-guest-value"
	for method, g := range map[string]*GuestAccess{
		"email":            {Emails: []string{"alex@example.org"}, EmailDomains: []string{"example.com"}},
		"github_org":       {GitHubOrg: "atelier"},
		"google_workspace": {GoogleWorkspace: "example.org"},
		"microsoft_tenant": {MicrosoftTenant: "11111111-2222-4333-8444-555555555555"},
		"password":         {Password: secret},
	} {
		props := TunnelProperties{Protocol: ProtocolPtr(ProtocolHTTP), Guest: g, ChallengeMode: BoolPtr(true), TokenAuth: BoolPtr(true)}
		if _, err := props.guestRequest(&ServerDetails{}); err == nil {
			t.Fatal("missing capability")
		}
		req, err := props.guestRequest(&ServerDetails{GuestMethods: []string{method}})
		if err != nil || req == nil || req.Password != g.Password {
			t.Fatalf("missing guest input for %s", method)
		}
		body, _ := json.Marshal(props)
		if strings.Contains(string(body), "guest") || strings.Contains(string(body), "example.org") {
			t.Fatal("private inputs in public JSON")
		}
		if method == "email" {
			clone := cloneTunnelProperties(props)
			clone.Guest.Emails[0] = "different"
			if g.Emails[0] == "different" {
				t.Fatal("aliased policy")
			}
		}
	}
}

func TestGuestGrantClaims(t *testing.T) {
	g := EngineTokenGrant{ProjectID: "project", Guests: &GuestGrant{Password: true, TokenAuth: true}}
	if _, _, err := g.claims(time.Minute); err == nil {
		t.Fatal("missing create action")
	}
	g.CreateTunnels = true
	_, raw, err := g.claims(time.Minute)
	if err != nil || !strings.Contains(string(raw), `"guests":{"password":true}`) || !strings.Contains(string(raw), `"token_auth":true`) {
		t.Fatal("missing guest bound")
	}
	g.Guests.GitHubOrg = "atelier"
	if _, _, err := g.claims(time.Minute); err == nil {
		t.Fatal("mixed grant")
	}
}
