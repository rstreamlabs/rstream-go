//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package cmd

import (
	"crypto/hpke"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rstreamlabs/rstream-go/controlplane"
	"github.com/rstreamlabs/rstream-go/webtty"
	"github.com/rstreamlabs/rstream-go/webtty/pb"
)

func TestWorkspaceHybridBrowserCredential(t *testing.T) {
	data, err := os.ReadFile("testdata/workspace-hybrid-browser.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Enrollment webTTYServerEnrollmentFile
		Credential json.RawMessage
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	envelope, err := decodeWebTTYWorkspaceClientCredential(fixture.Credential)
	if err != nil {
		t.Fatal(err)
	}
	public, err := workspaceHybridBytes(workspaceTrustString(envelope.Payload, "client_signing_public_key"))
	if err != nil {
		t.Fatal(err)
	}
	check := webtty.ClientProofVerification{Credential: fixture.Credential, Proof: &pb.ClientProof{SigningPublicKey: public, SigningKeyId: webtty.WebTTYSigningKeyID(public)}}
	if _, err := verifyWebTTYWorkspaceClientCredential(&fixture.Enrollment, check); err != nil {
		t.Fatal(err)
	}
	fixture.Enrollment.WorkspaceTrustPublicSigningKey = workspaceBase64URL(public)
	if _, err := verifyWebTTYWorkspaceClientCredential(&fixture.Enrollment, check); err == nil {
		t.Fatal("accepted another trust authority")
	}
}

func TestWorkspaceHybridDeviceEnvelope(t *testing.T) {
	keys, err := generateHybridWorkspaceDevice("workspace", "cli", "laptop")
	if err != nil {
		t.Fatal(err)
	}
	device := keys.file
	device.DeviceKeyID, device.Status = "device", workspaceDeviceStatusActive
	root, err := generateHybridWorkspaceDevice("workspace", "cli", "keyset")
	if err != nil {
		t.Fatal(err)
	}
	bundle := root.file
	payload, err := json.Marshal(map[string]any{
		"v": 2, "cryptoSuite": workspaceHybridSuite, "encryptionSeed": bundle.PrivateEncryptionKey, "signingKey": bundle.PrivateSigningKey,
		"publicEncryptionKey": bundle.PublicEncryptionKey, "publicSigningKey": bundle.PublicSigningKey, "fingerprint": bundle.Fingerprint,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := workspaceHybridBytes(device.PublicEncryptionKey)
	if err != nil {
		t.Fatal(err)
	}
	public, err := hpke.MLKEM768X25519().NewPublicKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	enc, sender, err := hpke.NewSender(public, hpke.HKDFSHA256(), hpke.AES256GCM(), []byte(workspaceEnvelopeContext))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	id := workspaceBase64URL(digest[:])
	context := map[string]any{"v": 2, "workspace_id": device.WorkspaceID, "recipient_kind": "device", "recipient_key_id": id, "keyset_fingerprint": bundle.Fingerprint}
	aad, err := workspaceCanonicalJSON(context)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := sender.Seal([]byte(aad), payload)
	if err != nil {
		t.Fatal(err)
	}
	envelope := controlplane.WorkspaceKeyEnvelope{KeysetID: "root", RecipientKind: "device", RecipientID: device.DeviceKeyID, Ciphertext: workspaceBase64URL(sealed),
		Crypto: controlplane.WorkspaceKeyEnvelopeCrypto{Suite: workspaceHybridEnvelope, KeyID: id, Context: context, EncapsulatedKey: workspaceBase64URL(enc)}}
	result, err := decryptWorkspaceKeyEnvelope(device, envelope)
	if err != nil || result.Fingerprint != bundle.Fingerprint {
		t.Fatalf("decrypt: %v", err)
	}
	path := filepath.Join(t.TempDir(), "identity.json")
	trust := &workspaceServerTrustMaterial{device: device, bundle: result}
	identity, err := workspaceServerIdentity(path, trust)
	if err != nil || !hybridWorkspaceKey(workspaceBase64URL(identity.Signing.PublicKey)) {
		t.Fatalf("server identity: %v", err)
	}
	for _, change := range []func(*workspaceDeviceFile, *controlplane.WorkspaceKeyEnvelope){
		func(d *workspaceDeviceFile, _ *controlplane.WorkspaceKeyEnvelope) {
			d.Status = workspaceDeviceStatusRevoked
		},
		func(d *workspaceDeviceFile, _ *controlplane.WorkspaceKeyEnvelope) {
			d.Kind, d.CredentialID = "service", "credential"
		},
		func(d *workspaceDeviceFile, _ *controlplane.WorkspaceKeyEnvelope) { d.WorkspaceID = "other" },
		func(d *workspaceDeviceFile, _ *controlplane.WorkspaceKeyEnvelope) {
			d.PrivateEncryptionKey = bundle.PrivateEncryptionKey
		},
		func(_ *workspaceDeviceFile, e *controlplane.WorkspaceKeyEnvelope) { e.RevokedAt = &id },
		func(_ *workspaceDeviceFile, e *controlplane.WorkspaceKeyEnvelope) { e.RecipientID = "another" },
		func(_ *workspaceDeviceFile, e *controlplane.WorkspaceKeyEnvelope) {
			e.Crypto.Suite = workspaceDeviceCryptoSuite
		},
		func(_ *workspaceDeviceFile, e *controlplane.WorkspaceKeyEnvelope) { e.Ciphertext = e.Ciphertext[1:] },
		func(_ *workspaceDeviceFile, e *controlplane.WorkspaceKeyEnvelope) {
			e.Crypto.Context["keyset_fingerprint"] = device.Fingerprint
		},
	} {
		d, e := device, envelope
		change(&d, &e)
		if _, err := decryptWorkspaceKeyEnvelope(d, e); err == nil {
			t.Error("accepted invalid device or envelope")
		}
	}
}

func TestHybridWorkspaceDeviceRotation(t *testing.T) {
	t.Run("pending", func(t *testing.T) {
		testWorkspaceDeviceRotationRequest(t, webtty.KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM)
	})
	t.Run("approved", func(t *testing.T) {
		testWorkspaceDeviceRotationApproval(t, webtty.KeyEnvelopeSuiteHPKEXWingHKDFSHA256AES256GCM)
	})
}
