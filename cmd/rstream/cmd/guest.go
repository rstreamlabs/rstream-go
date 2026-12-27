// See LICENSE file in the project root for license information.

package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/tunnelconfig"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func addGuestFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringArray("guest-email", nil, "send an access code to this address (repeatable)")
	flags.StringArray("guest-email-domain", nil, "allow codes for this exact email domain (repeatable)")
	flags.String("guest-google-workspace", "", "require a managed Google Workspace domain")
	flags.String("guest-github-org", "", "require active membership in this GitHub organization")
	flags.String("guest-microsoft-tenant", "", "require a member account in this Microsoft Entra tenant (GUID)")
	flags.Bool("guest-password", false, "prompt for a shared guest password")
	flags.String("guest-password-file", "", "read the shared guest password from a file, or - for stdin")
	flags.String("guest-until", "", "end guest access at this RFC3339 timestamp")
	cmd.MarkFlagsMutuallyExclusive("guest-password", "guest-password-file")
}

func guestRequested(cmd *cobra.Command) bool {
	for _, name := range []string{"guest-email", "guest-email-domain", "guest-google-workspace", "guest-github-org", "guest-microsoft-tenant", "guest-password", "guest-password-file", "guest-policy-file", "guest-until"} {
		if cmd.Flags().Changed(name) {
			return true
		}
	}
	return false
}

func applyGuestFlags(cmd *cobra.Command, props *rstream.TunnelProperties, root string) error {
	if !guestRequested(cmd) {
		return nil
	}
	f := cmd.Flags()
	spec := tunnelconfig.GuestSpec{PolicyFile: getStringPtr(cmd, "guest-policy-file"), GoogleWorkspace: getStringPtr(cmd, "guest-google-workspace"), GitHubOrg: getStringPtr(cmd, "guest-github-org"), MicrosoftTenant: getStringPtr(cmd, "guest-microsoft-tenant"), Until: getStringPtr(cmd, "guest-until")}
	if f.Changed("guest-email") {
		spec.Emails, _ = f.GetStringArray("guest-email")
	}
	if f.Changed("guest-email-domain") {
		spec.EmailDomains, _ = f.GetStringArray("guest-email-domain")
	}
	if spec.PolicyFile != nil && (f.Changed("guest-password") || f.Changed("guest-password-file")) {
		return rstream.ErrGuestPolicy
	}
	var g *rstream.GuestAccess
	var err error
	if spec.PolicyFile != nil && *spec.PolicyFile == "-" {
		if spec.GoogleWorkspace != nil || spec.GitHubOrg != nil || spec.MicrosoftTenant != nil || spec.Emails != nil || spec.EmailDomains != nil || spec.Until != nil {
			return rstream.ErrGuestPolicy
		}
		g, err = tunnelconfig.ReadGuestPolicy(cmd.InOrStdin(), false)
	} else {
		g, err = spec.Resolve()
	}
	if err != nil {
		return err
	}
	if f.Changed("guest-password") || f.Changed("guest-password-file") {
		if spec.GoogleWorkspace != nil || spec.GitHubOrg != nil || spec.MicrosoftTenant != nil || spec.Emails != nil || spec.EmailDomains != nil || f.Changed("guest-password") && f.Changed("guest-password-file") {
			return rstream.ErrGuestPolicy
		}
		if f.Changed("guest-password") {
			enabled, _ := f.GetBool("guest-password")
			if !enabled {
				return rstream.ErrGuestPolicy
			}
			g.Password, err = promptPassword(cmd, "Shared guest password: ")
		} else {
			file, _ := f.GetString("guest-password-file")
			if file == "-" {
				g.Password, err = tunnelconfig.ReadPassword(cmd.InOrStdin())
			} else {
				g.Password, err = tunnelconfig.GuestPassword(file, root)
			}
		}
		if err != nil {
			return err
		}
	}
	props.Guest = g
	_, err = props.GuestMethod()
	return err
}

func promptPassword(cmd *cobra.Command, prompt string) (string, error) {
	input, ok := cmd.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(input.Fd())) {
		return "", errors.New("a password prompt requires a terminal. Use the password file option with - for stdin")
	}
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), prompt)
	raw, err := readPasswordContext(cmd.Context(), input)
	defer clear(raw)
	_, _ = fmt.Fprintln(cmd.ErrOrStderr())
	if err != nil {
		return "", err
	}
	return validateFilesPassword(raw)
}
