//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package cmd

import (
	"crypto/hpke"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"

	"github.com/rstreamlabs/rstream-go/controlplane"
	"github.com/rstreamlabs/rstream-go/internal/compositesig"
	"github.com/rstreamlabs/rstream-go/webtty"
)

const workspaceSigningContext = "rstream-workspace-v2"
const workspaceEnvelopeContext = "rstream.workspace_key_envelope.v2"

var errWorkspaceKeyMismatch = errors.New("workspace private key does not match the public identity")

func workspaceHybridBytes(value string) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(value)
	if err != nil || len(decoded) == 0 || workspaceBase64URL(decoded) != value {
		return nil, errors.New("invalid hybrid workspace key encoding")
	}
	return decoded, nil
}

func generateHybridWorkspaceDevice(workspaceID, kind, label string) (*workspaceDeviceMaterial, error) {
	wrapping, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		return nil, err
	}
	seed, err := wrapping.Bytes()
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	endpoint, err := webtty.GenerateEndpoint(webtty.CryptoSuiteXWingComposite)
	if err != nil {
		return nil, err
	}
	device := workspaceDeviceFile{
		Version: workspaceHybridDeviceVersion, CryptoSuite: workspaceHybridSuite, Kind: kind, WorkspaceID: workspaceID, Label: label,
		PrivateEncryptionKey: workspaceBase64URL(seed), PublicEncryptionKey: workspaceBase64URL(wrapping.PublicKey().Bytes()),
		PrivateSigningKey: workspaceBase64URL(endpoint.Signing.PrivateKey), PublicSigningKey: workspaceBase64URL(endpoint.Signing.PublicKey),
		WebTTYPublicKey: workspaceBase64URL(endpoint.Encryption.PublicKey), WebTTYKeyID: workspaceBase64URL(endpoint.Encryption.KeyID),
		WebTTYKeyAlgorithm: webtty.WebTTYKeyAlgorithmXWing,
	}
	device.Fingerprint, err = workspacePublicKeyFingerprint(device.PublicEncryptionKey, device.PublicSigningKey)
	if err != nil {
		return nil, err
	}
	signer, err := parseWorkspaceDeviceSigningKey(device)
	if err != nil {
		return nil, err
	}
	payload := workspaceDeviceProofPayload(workspaceID, kind, label, device.PublicEncryptionKey, device.PublicSigningKey, device.WebTTYPublicKey, device.WebTTYKeyID, device.WebTTYKeyAlgorithm, device.Fingerprint)
	proof, err := signWorkspacePayload(signer, payload)
	if err != nil {
		return nil, err
	}
	return &workspaceDeviceMaterial{file: device, webttyIdentity: &endpoint.Encryption, signingPrivate: signer, proofSignature: proof}, nil
}

func hybridWorkspaceSigner(secret, expected string) (workspaceSigner, error) {
	private, err := workspaceHybridBytes(secret)
	if err != nil {
		return nil, err
	}
	public, err := compositesig.Public(private)
	if err != nil || workspaceBase64URL(public) != expected {
		clear(private)
		return nil, errWorkspaceKeyMismatch
	}
	return func(message []byte) ([]byte, error) {
		return compositesig.Sign(private, message, workspaceSigningContext)
	}, nil
}

func hybridEndpoint(device workspaceDeviceFile, encryption webtty.E2EIdentity) (*webtty.WebTTYEndpointIdentity, error) {
	private, err := workspaceHybridBytes(device.PrivateSigningKey)
	if err != nil {
		return nil, err
	}
	public, err := compositesig.Public(private)
	if err != nil || workspaceBase64URL(public) != device.PublicSigningKey {
		return nil, errWorkspaceKeyMismatch
	}
	return &webtty.WebTTYEndpointIdentity{Encryption: encryption, Signing: webtty.WebTTYSigningIdentity{
		KeyID: webtty.WebTTYSigningKeyID(public), PublicKey: public, PrivateKey: private,
	}}, nil
}

func verifyHybridWorkspaceSignature(key string, message []byte, proof string) bool {
	public, err := workspaceHybridBytes(key)
	if err != nil {
		return false
	}
	signature, err := workspaceHybridBytes(proof)
	return err == nil && compositesig.Verify(public, message, signature, workspaceSigningContext) == nil
}

func workspaceRecipient(secret, expected string) (hpke.PrivateKey, error) {
	seed, err := workspaceHybridBytes(secret)
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	private, err := hpke.MLKEM768X25519().NewPrivateKey(seed)
	if err != nil || workspaceBase64URL(private.PublicKey().Bytes()) != expected {
		return nil, errWorkspaceKeyMismatch
	}
	return private, nil
}

func validateHybridWorkspaceBundle(bundle *workspacePrivateBundle) error {
	if _, err := workspaceRecipient(bundle.EncryptionSeed, bundle.PublicEncryptionKey); err != nil {
		return err
	}
	_, err := hybridWorkspaceSigner(bundle.SigningKey, bundle.PublicSigningKey)
	return err
}

func openHybridWorkspaceEnvelope(device workspaceDeviceFile, envelope controlplane.WorkspaceKeyEnvelope) (*workspacePrivateBundle, error) {
	if device.CryptoSuite != workspaceHybridSuite || envelope.Crypto.Suite != workspaceHybridEnvelope {
		return nil, errors.New("hybrid workspace device requires an X-Wing envelope")
	}
	private, err := workspaceRecipient(device.PrivateEncryptionKey, device.PublicEncryptionKey)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(private.PublicKey().Bytes())
	id := workspaceBase64URL(digest[:])
	fingerprint, ok := envelope.Crypto.Context["keyset_fingerprint"].(string)
	if !ok || fingerprint == "" || envelope.Crypto.KeyID != id || len(envelope.Crypto.Context) != 5 || !workspaceTrustVersion(envelope.Crypto.Context, 2) ||
		envelope.Crypto.Context["workspace_id"] != device.WorkspaceID || envelope.Crypto.Context["recipient_kind"] != "device" || envelope.Crypto.Context["recipient_key_id"] != id {
		return nil, errors.New("workspace envelope is bound to another workspace, keyset or recipient")
	}
	binding, err := workspaceCanonicalJSON(map[string]any{"v": 2, "workspace_id": device.WorkspaceID, "recipient_kind": "device", "recipient_key_id": id, "keyset_fingerprint": fingerprint})
	if err != nil {
		return nil, err
	}
	enc, err := workspaceHybridBytes(envelope.Crypto.EncapsulatedKey)
	if err != nil {
		return nil, err
	}
	ciphertext, err := workspaceHybridBytes(envelope.Ciphertext)
	if err != nil {
		return nil, err
	}
	recipient, err := hpke.NewRecipient(enc, private, hpke.HKDFSHA256(), hpke.AES256GCM(), []byte(workspaceEnvelopeContext))
	if err != nil {
		return nil, err
	}
	plaintext, err := recipient.Open([]byte(binding), ciphertext)
	if err != nil {
		return nil, err
	}
	defer clear(plaintext)
	var bundle struct {
		Version             int    `json:"v"`
		Suite               string `json:"cryptoSuite"`
		EncryptionSeed      string `json:"encryptionSeed"`
		SigningKey          string `json:"signingKey"`
		PublicEncryptionKey string `json:"publicEncryptionKey"`
		PublicSigningKey    string `json:"publicSigningKey"`
		Fingerprint         string `json:"fingerprint"`
	}
	if err := json.Unmarshal(plaintext, &bundle, json.RejectUnknownMembers(true)); err != nil || bundle.Version != 2 || bundle.Suite != workspaceHybridSuite || bundle.Fingerprint != fingerprint {
		return nil, errors.New("invalid hybrid workspace key bundle")
	}
	result := &workspacePrivateBundle{Version: bundle.Version, CryptoSuite: bundle.Suite, EncryptionSeed: bundle.EncryptionSeed, SigningKey: bundle.SigningKey, PublicEncryptionKey: bundle.PublicEncryptionKey, PublicSigningKey: bundle.PublicSigningKey, Fingerprint: fingerprint}
	if err := validateWorkspacePrivateBundle(result, envelope.KeysetID); err != nil {
		return nil, err
	}
	return result, nil
}
