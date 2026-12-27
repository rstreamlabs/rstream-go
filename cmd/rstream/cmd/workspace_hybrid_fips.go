//go:build rstream_fips

// See LICENSE file in the project root for license information.

package cmd

import (
	"errors"

	"github.com/rstreamlabs/rstream-go/controlplane"
	"github.com/rstreamlabs/rstream-go/webtty"
)

var errWorkspaceHybridUnavailable = errors.New("hybrid workspace devices are unavailable in the restricted profile")

func generateHybridWorkspaceDevice(string, string, string) (*workspaceDeviceMaterial, error) {
	return nil, errWorkspaceHybridUnavailable
}

func hybridWorkspaceSigner(string, string) (workspaceSigner, error) {
	return nil, errWorkspaceHybridUnavailable
}

func hybridEndpoint(workspaceDeviceFile, webtty.E2EIdentity) (*webtty.WebTTYEndpointIdentity, error) {
	return nil, errWorkspaceHybridUnavailable
}

func verifyHybridWorkspaceSignature(string, []byte, string) bool {
	return false
}

func validateHybridWorkspaceBundle(*workspacePrivateBundle) error {
	return errWorkspaceHybridUnavailable
}

func openHybridWorkspaceEnvelope(workspaceDeviceFile, controlplane.WorkspaceKeyEnvelope) (*workspacePrivateBundle, error) {
	return nil, errWorkspaceHybridUnavailable
}
