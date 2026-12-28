//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package webtty

import "github.com/rstreamlabs/rstream-go/internal/compositesig"

const compositeAvailable = true
const compositeContext = "rstream-webtty-v1"

func validateComposite(public []byte) error { return compositesig.ValidatePublic(public) }

func generateComposite() (*WebTTYSigningIdentity, error) {
	private, err := compositesig.Generate()
	if err != nil {
		return nil, err
	}
	defer clear(private)
	return compositeIdentity(private)
}

func compositeIdentity(private []byte) (*WebTTYSigningIdentity, error) {
	public, err := compositesig.Public(private)
	if err != nil {
		return nil, err
	}
	return &WebTTYSigningIdentity{KeyID: WebTTYSigningKeyID(public), PublicKey: public, PrivateKey: cloneBytes(private)}, nil
}

func signComposite(private, message []byte) ([]byte, error) {
	return compositesig.Sign(private, message, compositeContext)
}

func verifyComposite(public, message, signature []byte) error {
	return compositesig.Verify(public, message, signature, compositeContext)
}

func verifyWorkspaceApproval(public, message, signature []byte) error {
	return compositesig.Verify(public, message, signature, "rstream-workspace-v2")
}
