// See LICENSE file in the project root for license information.

package cmd

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed mcp_controlplane_contracts.json
var mcpControlPlaneContractsJSON []byte

type mcpControlPlaneContracts struct {
	TURNTTL struct {
		Type    string `json:"type"`
		Minimum int    `json:"minimum"`
		Maximum int    `json:"maximum"`
	} `json:"turnTTL"`
	TURNCredentials map[string]any `json:"turnCredentials"`
	ProjectDomain   map[string]any `json:"projectDomain"`
}

var mcpSharedControlPlane = loadMCPControlPlaneContracts()

func loadMCPControlPlaneContracts() mcpControlPlaneContracts {
	var contracts mcpControlPlaneContracts
	if err := json.Unmarshal(mcpControlPlaneContractsJSON, &contracts); err != nil {
		panic(fmt.Sprintf("invalid embedded MCP Control plane contracts: %v", err))
	}
	return contracts
}

func mcpTURNTTLSchema() map[string]any {
	ttl := mcpSharedControlPlane.TURNTTL
	return map[string]any{"type": ttl.Type, "minimum": ttl.Minimum, "maximum": ttl.Maximum}
}
