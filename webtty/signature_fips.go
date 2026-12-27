//go:build rstream_fips

// See LICENSE file in the project root for license information.

package webtty

const compositeAvailable = false

func validateComposite([]byte) error                           { return errSigningSuite }
func generateComposite() (*WebTTYSigningIdentity, error)       { return nil, errSigningSuite }
func compositeIdentity([]byte) (*WebTTYSigningIdentity, error) { return nil, errSigningSuite }
func signComposite([]byte, []byte) ([]byte, error)             { return nil, errSigningSuite }
func verifyComposite([]byte, []byte, []byte) error             { return errSigningSuite }

func verifyWorkspaceApproval([]byte, []byte, []byte) error { return errSigningSuite }
