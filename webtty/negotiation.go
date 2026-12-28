// See LICENSE file in the project root for license information.

package webtty

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"slices"
	"time"

	"github.com/rstreamlabs/rstream-go/webtty/pb"
	"google.golang.org/protobuf/proto"
)

// ClientKeyrings enables the authenticated v2 exchange for a new session.
// Server is the pinned public history. Include every additional recipient
// before the negotiation starts. An incompatible recipient blocks the open.
type ClientKeyrings struct {
	Identity      *Keyring
	Server        *Keyring
	IncludeClient bool
	Recipients    []*Keyring
	KeyContext    []byte
}

func (r *ClientKeyrings) clone() *ClientKeyrings {
	if r == nil {
		return nil
	}
	out := *r
	out.Recipients = slices.Clone(r.Recipients)
	out.KeyContext = cloneBytes(r.KeyContext)
	return &out
}

// PublicFor returns both keys for a particular suite, even when the keyring
// has a separate compatibility signer.
func (r *Keyring) PublicFor(id CryptoSuiteID, at time.Time) (*WebTTYEndpointIdentityPublic, error) {
	s, ok := lookupCryptoSuite(id)
	if !ok || !r.Active(at) {
		return nil, ErrNoCryptoSuite
	}
	public, err := r.PublicEndpoint(s.KeyEnvelope, at)
	if err != nil {
		return nil, err
	}
	for _, signing := range r.doc.History[len(r.doc.History)-1].Signing {
		if signing.Algorithm == uint32(s.Signature) {
			public.SigningKeyID = cloneBytes(signing.ID)
			public.SigningPublicKey = cloneBytes(signing.Public)
			return public, nil
		}
	}
	return nil, ErrNoCryptoSuite
}

func (p CryptoPolicy) clone() CryptoPolicy {
	p.Suites = slices.Clone(p.Suites)
	return p
}

func (p CryptoPolicy) configured() bool {
	return p.KeyExchange != "" || p.Authentication != "" || p.Suites != nil
}

func (p CryptoPolicy) checkIdentity(identity *WebTTYEndpointIdentityPublic) (CryptoSuite, error) {
	if err := p.Validate(); err != nil {
		return CryptoSuite{}, err
	}
	if identity == nil {
		return CryptoSuite{}, ErrNoCryptoSuite
	}
	signature, err := SigningSuite(identity.SigningPublicKey)
	if err != nil {
		return CryptoSuite{}, err
	}
	envelope, err := webTTYPublicIdentityKeyEnvelopeSuite(*identity)
	if err != nil {
		return CryptoSuite{}, err
	}
	for _, suite := range CryptoSuites() {
		if suite.KeyEnvelope == envelope && suite.Signature == signature && p.allows(suite) {
			return suite, nil
		}
	}
	return CryptoSuite{}, ErrNoCryptoSuite
}

func policyWireValue(p PostQuantumPolicy) string {
	if p == "" {
		return string(PostQuantumPreferred)
	}
	return string(p)
}

func cryptoOffer(ids []CryptoSuiteID, policy CryptoPolicy, client bool) (*pb.CryptoOffer, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	offer := &pb.CryptoOffer{
		Versions:       []uint32{uint32(ProtocolVersionWebTTY2)},
		KeyExchange:    policyWireValue(policy.KeyExchange),
		Authentication: policyWireValue(policy.Authentication),
	}
	for _, id := range ids {
		if _, err := SelectCryptoSuite([]CryptoSuiteID{id}, []CryptoSuiteID{id}, policy); err == nil {
			offer.Suites = append(offer.Suites, uint32(id))
		}
	}
	if len(offer.Suites) == 0 {
		return nil, ErrNoCryptoSuite
	}
	if client {
		offer.Challenge = make([]byte, 32)
		if _, err := rand.Read(offer.Challenge); err != nil {
			return nil, err
		}
	}
	return offer, nil
}

func parseOffer(offer *pb.CryptoOffer, challenge int) ([]CryptoSuiteID, error) {
	if offer == nil || len(offer.Challenge) != challenge || offer.KeyExchange == "" || offer.Authentication == "" || !slices.Equal(offer.Versions, []uint32{uint32(ProtocolVersionWebTTY2)}) || len(offer.Suites) > len(CryptoSuites()) || len(offer.ProtoReflect().GetUnknown()) != 0 {
		return nil, ErrInvalidCryptoPolicy
	}
	policy := CryptoPolicy{KeyExchange: PostQuantumPolicy(offer.KeyExchange), Authentication: PostQuantumPolicy(offer.Authentication)}
	var ids []CryptoSuiteID
	for _, id := range offer.Suites {
		s, ok := lookupCryptoSuite(CryptoSuiteID(id))
		if !ok || !policy.allows(s) {
			return nil, ErrInvalidCryptoPolicy
		}
		ids = append(ids, s.ID)
	}
	return ids, validateCryptoIDs(ids)
}

func selectOffers(server, client *pb.CryptoOffer) (CryptoSuite, error) {
	serverIDs, err := parseOffer(server, 0)
	if err != nil {
		return CryptoSuite{}, err
	}
	clientIDs, err := parseOffer(client, 32)
	if err != nil {
		return CryptoSuite{}, err
	}
	return SelectCryptoSuite(serverIDs, clientIDs)
}

func negotiationDigest(selection *pb.CryptoSelection) []byte {
	if selection == nil {
		return nil
	}
	out := appendLengthPrefixedString(nil, "rstream-webtty-negotiation-v2")
	for _, offer := range []*pb.CryptoOffer{selection.GetClient(), selection.GetServer()} {
		for _, ids := range [][]uint32{offer.GetVersions(), offer.GetSuites()} {
			out = appendUint32(out, uint32(len(ids)))
			for _, id := range ids {
				out = appendUint32(out, id)
			}
		}
		out = appendLengthPrefixedString(out, offer.GetKeyExchange())
		out = appendLengthPrefixedString(out, offer.GetAuthentication())
		out = appendLengthPrefixed(out, offer.GetChallenge())
	}
	out = appendUint32(out, selection.Suite)
	hash := sha256.Sum256(out)
	return hash[:]
}

func (s *session) protocolVersion() ProtocolVersion {
	if s.selection != nil {
		return ProtocolVersionWebTTY2
	}
	return ProtocolVersionWebTTY1
}

func (s *session) negotiate(hello *pb.ClientHello, now time.Time) error {
	if hello == nil || hello.ProtocolVersion != pb.ProtocolVersion_PROTOCOL_VERSION_WEBTTY_2 || len(hello.ProtoReflect().GetUnknown()) > 0 || s.selection != nil {
		return ErrInvalidCryptoPolicy
	}
	var ids []CryptoSuiteID
	if ring := s.cfg.EndpointKeyring; ring != nil {
		if ring.Usage() != IdentityEndpoint || !ring.private {
			return ErrNoCryptoSuite
		}
		ids = ring.Suites(now)
	} else {
		public := s.cfg.EndpointIdentity.Public()
		suite, err := s.cfg.CryptoPolicy.checkIdentity(&public)
		if err != nil {
			return err
		}
		ids = []CryptoSuiteID{suite.ID}
	}
	server, err := cryptoOffer(ids, s.cfg.CryptoPolicy, false)
	if err != nil {
		return err
	}
	suite, err := selectOffers(server, hello.Offer)
	if err != nil {
		return err
	}
	if ring := s.cfg.EndpointKeyring; ring != nil {
		identity, err := ring.Select(suite.ID, now)
		if err != nil {
			return err
		}
		s.cfg.EndpointIdentity = identity
		s.cfg.PayloadCryptoResolver = NewE2EServerPayloadCryptoResolver(identity.Encryption)
	}
	s.selection = &pb.CryptoSelection{Client: hello.Offer, Server: server, Suite: uint32(suite.ID)}
	return nil
}

func (r *ClientKeyrings) available(now time.Time) ([]CryptoSuiteID, error) {
	if r.Identity == nil || !r.Identity.private || r.Identity.Usage() != IdentityEndpoint || r.Server == nil || r.Server.Usage() != IdentityEndpoint {
		return nil, ErrNoCryptoSuite
	}
	var ids []CryptoSuiteID
	for _, id := range r.Server.Suites(now) {
		if !slices.Contains(r.Identity.Suites(now), id) {
			continue
		}
		s, _ := lookupCryptoSuite(id)
		if slices.ContainsFunc(r.Recipients, func(ring *Keyring) bool {
			if ring == nil {
				return true
			}
			_, err := ring.PublicEndpoint(s.KeyEnvelope, now)
			return err != nil
		}) {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (c *clientRuntime) clientHello(transport WebTTYTransport) (*pb.ClientHello, error) {
	cfg := c.cfg
	var ids []CryptoSuiteID
	if cfg.Keyrings != nil {
		if cfg.Attach != nil || cfg.EndpointIdentity != nil || cfg.ExpectedServerIdentity != nil || cfg.PayloadCrypto != nil {
			return nil, errors.New("WebTTY keyrings cannot be combined with fixed identities, prebuilt grants or attachment")
		}
		var err error
		ids, err = cfg.Keyrings.available(time.Now())
		if err != nil {
			return nil, err
		}
	} else {
		if cfg.ExpectedServerIdentity == nil && !cfg.CryptoPolicy.configured() {
			return nil, nil
		}
		suite, err := cfg.CryptoPolicy.checkIdentity(cfg.ExpectedServerIdentity)
		if err != nil {
			return nil, err
		}
		if (suite.ID != CryptoSuiteXWingComposite && suite.Signature != SignatureSuiteECDSAP384SHA384) || cfg.Attach != nil {
			if transport == WebTTYTransportWebTransport {
				return &pb.ClientHello{ProtocolVersion: pb.ProtocolVersion_PROTOCOL_VERSION_WEBTTY_1}, nil
			}
			return nil, nil
		}
		ids = []CryptoSuiteID{suite.ID}
	}
	offer, err := cryptoOffer(ids, cfg.CryptoPolicy, true)
	if err != nil {
		return nil, err
	}
	c.offer = offer
	return &pb.ClientHello{ProtocolVersion: pb.ProtocolVersion_PROTOCOL_VERSION_WEBTTY_2, Offer: offer}, nil
}

func (c *clientRuntime) acceptSelection(hello *pb.ServerHello, now time.Time) error {
	if c.cfg.CryptoPolicy.configured() && (hello.AuthRequirement != pb.AuthRequirement_AUTH_REQUIREMENT_CLIENT_PROOF || (c.cfg.PayloadCrypto == nil && c.cfg.Keyrings == nil)) {
		return ErrNoCryptoSuite
	}
	if c.offer == nil {
		if hello.Selection != nil || hello.ProtocolVersion != pb.ProtocolVersion_PROTOCOL_VERSION_WEBTTY_1 {
			return ErrInvalidCryptoPolicy
		}
		return nil
	}
	selection := hello.Selection
	if hello.ProtocolVersion != pb.ProtocolVersion_PROTOCOL_VERSION_WEBTTY_2 || hello.AuthRequirement != pb.AuthRequirement_AUTH_REQUIREMENT_CLIENT_PROOF || selection == nil || len(selection.ProtoReflect().GetUnknown()) != 0 || !proto.Equal(c.offer, selection.Client) {
		return ErrInvalidCryptoPolicy
	}
	suite, err := selectOffers(selection.Server, selection.Client)
	if err != nil || uint32(suite.ID) != selection.Suite {
		return ErrNoCryptoSuite
	}
	if rings := c.cfg.Keyrings; rings != nil {
		c.cfg.ExpectedServerIdentity, err = rings.Server.PublicFor(suite.ID, now)
		if err != nil {
			return err
		}
		c.cfg.EndpointIdentity, err = rings.Identity.Select(suite.ID, now)
		if err != nil {
			return err
		}
	}
	expected, err := c.cfg.CryptoPolicy.checkIdentity(c.cfg.ExpectedServerIdentity)
	if err != nil || expected.ID != suite.ID {
		return ErrNoCryptoSuite
	}
	return nil
}

func (c *clientRuntime) prepareGrant(hello *pb.ServerHello, now time.Time) error {
	if c.offer == nil && !c.cfg.CryptoPolicy.configured() {
		return nil
	}
	suite, err := c.cfg.CryptoPolicy.checkIdentity(c.cfg.ExpectedServerIdentity)
	if err != nil || c.cfg.EndpointIdentity == nil {
		return ErrNoCryptoSuite
	}
	if rings := c.cfg.Keyrings; rings != nil {
		grant := E2EPayloadCryptoConfig{KeyEnvelopeSuite: suite.KeyEnvelope, PayloadSuite: suite.Payload, KeyContext: cloneBytes(rings.KeyContext)}
		recipients := append([]*Keyring{rings.Server}, rings.Recipients...)
		if rings.IncludeClient {
			recipients = append(recipients, rings.Identity)
		}
		for _, ring := range recipients {
			recipient, err := ring.PublicEndpoint(suite.KeyEnvelope, now)
			if err != nil {
				return err
			}
			grant.Recipients = append(grant.Recipients, E2ERecipient{KeyEnvelopeSuite: suite.KeyEnvelope, KeyID: recipient.EncryptionKeyID, PublicKey: recipient.EncryptionPublicKey})
		}
		crypto, err := NewE2EClientPayloadCrypto(grant)
		if err != nil {
			return err
		}
		c.cfg.PayloadCrypto = crypto
	}
	if c.cfg.PayloadCrypto == nil || c.cfg.PayloadCrypto.SessionKeyGrant == nil {
		return errors.New("WebTTY session key grant required for negotiated sessions")
	}
	grant := c.cfg.PayloadCrypto.SessionKeyGrant
	if grant.KeyEnvelopeSuite != suite.KeyEnvelope || grant.PayloadSuite != suite.Payload || !slices.ContainsFunc(grant.KeyEnvelopes, func(e KeyEnvelope) bool {
		return bytes.Equal(e.RecipientKeyID, c.cfg.ExpectedServerIdentity.EncryptionKeyID)
	}) {
		return ErrNoCryptoSuite
	}
	return nil
}
