// See LICENSE file in the project root for license information.

package cmd

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/rstreamlabs/rstream-go"
)

func guestToolProperties() map[string]any {
	list := func(description string) map[string]any {
		return map[string]any{"type": "array", "minItems": 1, "maxItems": 128, "items": map[string]any{"type": "string", "minLength": 1}, "description": description}
	}
	return map[string]any{
		"guest_emails":           list("Allowed visitor mailboxes for one-time email codes. No rstream account required."),
		"guest_email_domains":    list("Exact domains for visitor email codes. Combines with guest_emails."),
		"guest_google_workspace": mcpStringSchema("Require a managed Google Workspace domain."),
		"guest_github_org":       mcpStringSchema("Require active membership in this GitHub organization."),
		"guest_microsoft_tenant": mcpStringSchema("Require Microsoft Entra membership in this tenant GUID."),
		"guest_until":            mcpStringSchema("Optional RFC3339 deadline for guest access. Requires one guest method."),
	}
}

func applyGuestToolOptions(args map[string]json.RawMessage, props *rstream.TunnelProperties) error {
	g := &rstream.GuestAccess{}
	supplied := false
	for name, raw := range args {
		if !strings.HasPrefix(strings.ToLower(name), "guest") {
			continue
		}
		supplied = true
		var target any
		switch name {
		case "guest_emails":
			target = &g.Emails
		case "guest_email_domains":
			target = &g.EmailDomains
		case "guest_google_workspace":
			target = &g.GoogleWorkspace
		case "guest_github_org":
			target = &g.GitHubOrg
		case "guest_microsoft_tenant":
			target = &g.MicrosoftTenant
		case "guest_until":
			target = &g.Until
		default:
			return errors.New("unsupported guest option. Use the CLI for password prompts. Never supply a password to MCP")
		}
		if json.Unmarshal(raw, target) != nil || strings.TrimSpace(string(raw)) == "null" {
			return rstream.ErrGuestPolicy
		}
		if v, ok := target.(*string); ok && strings.TrimSpace(*v) == "" {
			return rstream.ErrGuestPolicy
		}
	}
	if !supplied {
		return nil
	}
	props.Guest = g
	_, err := props.GuestMethod()
	return err
}
