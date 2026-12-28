//go:build !rstream_fips

// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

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

func hybridDeviceEnvelopeFixture(t *testing.T) (workspaceDeviceFile, workspaceDeviceFile, controlplane.WorkspaceKeyEnvelope) {
	t.Helper()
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
	return device, bundle, envelope
}

func TestWorkspaceHybridDeviceEnvelope(t *testing.T) {
	device, bundle, envelope := hybridDeviceEnvelopeFixture(t)
	id := envelope.Crypto.KeyID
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

func TestWebTTYSessionApprovalUsesCurrentWorkspaceAuthority(t *testing.T) {
	clearRstreamTestEnv(t)
	dir := t.TempDir()
	setWorkspaceDeviceTestHome(t, dir)
	config := writeTestGlobalProjectConfig(t)
	t.Setenv("RSTREAM_CONFIG", config)
	t.Setenv("RSTREAM_AUTHENTICATION_TOKEN", "token")
	device, bundle, envelope := hybridDeviceEnvelopeFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	device.CreatedAt, device.UpdatedAt = now, now
	device.DeviceEnvelope = &envelope
	if _, err := writeWorkspaceDeviceFile(device); err != nil {
		t.Fatal(err)
	}
	endpoint := func(name string, signing ...webtty.SignatureSuite) *webtty.Keyring {
		t.Helper()
		ring, err := webtty.GenerateKeyring(webtty.KeyringOptions{
			Usage:     webtty.IdentityEndpoint,
			Signing:   signing,
			NotBefore: now,
			NotAfter:  now.Add(time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
		public, err := ring.PublicJSON()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), public, 0600); err != nil {
			t.Fatal(err)
		}
		return ring
	}
	server := endpoint("server.json", webtty.SignatureSuiteMLDSA65ECDSAP384SHA512, webtty.SignatureSuiteECDSAP256SHA256)
	client := endpoint("client.json", webtty.SignatureSuiteECDSAP256SHA256)
	approve := func(status string, envelopes []controlplane.WorkspaceKeyEnvelope) ([]byte, error) {
		t.Helper()
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/api/workspaces/workspace/enterprise/devices/lookup" {
				http.Error(w, "unexpected request", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(controlplane.LookupWorkspaceDeviceKeysResponse{
				Devices: []controlplane.WorkspaceDeviceKey{{
					ID:                  device.DeviceKeyID,
					Kind:                device.Kind,
					Status:              status,
					PublicEncryptionKey: device.PublicEncryptionKey,
					PublicSigningKey:    &device.PublicSigningKey,
					Fingerprint:         device.Fingerprint,
					CreatedAt:           now.Format(time.RFC3339),
				}},
				DeviceEnvelopes: envelopes,
			})
		}))
		defer api.Close()
		cmd, _, err := newWebTTYKeyringCommand().Find([]string{"approve-session"})
		if err != nil {
			t.Fatal(err)
		}
		addTestControlPlaneOverrideFlags(t, cmd, api.URL, config)
		mustSetFlag(t, cmd, "workspace-id", device.WorkspaceID)
		mustSetFlag(t, cmd, "server", filepath.Join(dir, "server.json"))
		mustSetFlag(t, cmd, "client", filepath.Join(dir, "client.json"))
		mustSetFlag(t, cmd, "server-fingerprint", server.Fingerprint())
		mustSetFlag(t, cmd, "client-fingerprint", client.Fingerprint())
		var out, diagnostics bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&diagnostics)
		cmd.SetContext(t.Context())
		err = cmd.RunE(cmd, nil)
		return out.Bytes(), err
	}
	current := []controlplane.WorkspaceKeyEnvelope{envelope}
	approval, err := approve(workspaceDeviceStatusActive, current)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.json")
	if err := os.WriteFile(path, approval, 0600); err != nil {
		t.Fatal(err)
	}
	authority, err := workspaceHybridBytes(bundle.PublicSigningKey)
	if err != nil {
		t.Fatal(err)
	}
	policy := webtty.CryptoPolicy{KeyExchange: webtty.PostQuantumRequired}
	if _, err := webtty.LoadAuthorizedClientKeyrings(path, server, policy, webtty.EncodeE2EKeyMaterial(webtty.WebTTYSigningKeyID(authority))); err != nil {
		t.Fatal(err)
	}
	if data, err := approve(workspaceDeviceStatusActive, nil); err == nil || len(data) > 0 {
		t.Fatal("approved without a current device envelope")
	}
	if data, err := approve(workspaceDeviceStatusRevoked, current); err == nil || len(data) > 0 {
		t.Fatal("approved with a revoked device")
	}
}
