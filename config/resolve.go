// See LICENSE file in the project root for license information.

package config

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/controlplane"
)

const defaultAPIURL = "https://rstream.io"

// ErrEngineRequired indicates that no Engine target was selected.
var ErrEngineRequired = errors.New("engine is required but not configured")

func DefaultAPIURL() string {
	return defaultAPIURL
}

const (
	TokenStorageInline      = "inline"
	TokenStorageKeychain    = "keychain"
	CredentialProviderMacOS = "macos"
	MTLSStorageKeychain     = "keychain"
	MTLSStoragePKCS11       = "pkcs11"
	MTLSStorageExec         = "exec"
)

type ResolveInput struct {
	Config                 Config
	FlagAPIURL             string
	FlagContext            string
	FlagEngine             string
	FlagToken              string
	FlagMTLSCert           string
	FlagMTLSKey            string
	FlagRegion             string
	EnvAPIURL              string
	EnvContext             string
	EnvEngine              string
	EnvToken               string
	EnvMTLSCert            string
	EnvMTLSKey             string
	EnvRegion              string
	FlagTunnelTransport    string
	EnvTunnelTransport     string
	EnvUseQUIC             *bool
	EnvControlPlaneHeaders string
	IgnoreDefaultContext   bool
	RequireToken           bool
	RequireEngine          bool
	ResolveToken           bool
	// TokenOnly resolves administrative API credentials without loading mTLS.
	TokenOnly bool
}

type Resolved struct {
	APIURL              string
	ContextName         string
	Environment         *Environment
	Context             *Context
	Engine              string
	StableDomainEngine  string
	Region              string
	Token               string
	Transport           rstream.Dialer
	TransportConfig     *TransportConfig
	TLSClientConfig     *tls.Config
	ControlPlaneHeaders map[string]string
	// CredentialID identifies the selected source for reconciliation. It never
	// includes plaintext credentials and is not an authentication credential.
	CredentialID string
	mtlsSource   *MTLS
	// managedToken binds the resolved bearer to this Control plane for automatic issuance.
	managedToken bool
}

func Resolve(input ResolveInput) (Resolved, error) {
	cfg := input.Config
	apiURLExplicit := NormalizeAPIURL(firstNonEmpty(input.FlagAPIURL, input.EnvAPIURL))
	explicitTarget := apiURLExplicit != ""
	contextName := firstNonEmpty(input.FlagContext, input.EnvContext)
	if !input.IgnoreDefaultContext && contextName == "" && cfg.Defaults.Context != nil {
		contextName = cfg.Defaults.Context.Name
	}
	var ctx *Context
	if contextName != "" {
		var err error
		switch {
		case apiURLExplicit != "":
			ctx, _, err = cfg.FindContextByNameAndAPIURL(contextName, apiURLExplicit)
			if err != nil {
				return Resolved{}, err
			}
			if ctx == nil {
				ctx, _, err = cfg.FindContextUnlinked(contextName)
				if err != nil {
					return Resolved{}, err
				}
			}
		default:
			ctx, _, err = cfg.FindContextByName(contextName)
		}
		if err != nil {
			return Resolved{}, err
		}
		if ctx == nil {
			if apiURLExplicit != "" {
				return Resolved{}, fmt.Errorf("context %q not found for API URL %q", contextName, apiURLExplicit)
			}
			return Resolved{}, fmt.Errorf("context %q not found", contextName)
		}
		ctxAPIURL := NormalizeAPIURL(ctx.APIURL)
		if apiURLExplicit != "" && ctxAPIURL != "" && ctxAPIURL != apiURLExplicit {
			return Resolved{}, fmt.Errorf("context %q belongs to API URL %q (selected API URL %q)", contextName, ctx.APIURL, apiURLExplicit)
		}
		if apiURLExplicit == "" && ctxAPIURL != "" {
			apiURLExplicit = ctxAPIURL
		}
	}
	apiURL := apiURLExplicit
	if apiURL == "" {
		apiURL = defaultAPIURL
	}
	env, _ := cfg.FindEnvironment(apiURL)
	if ctx != nil && NormalizeAPIURL(ctx.APIURL) == "" {
		env = nil
	}
	controlPlaneHeaders, err := ResolveControlPlaneHeaders(env, input.EnvControlPlaneHeaders)
	if err != nil {
		return Resolved{}, err
	}
	engineOverride := firstNonEmpty(input.FlagEngine, input.EnvEngine)
	engine := engineOverride
	if engine == "" && ctx != nil {
		engine = ctx.Engine
	}
	contextRegion := ""
	if ctx != nil {
		contextRegion = ctx.Region
	}
	region, err := controlplane.NormalizeRegion(firstNonEmpty(input.FlagRegion, input.EnvRegion, contextRegion))
	if err != nil {
		return Resolved{}, err
	}
	if region != "" && engineOverride != "" {
		return Resolved{}, errors.New("region selection cannot be combined with an explicit engine override")
	}
	if region != "" && (ctx == nil || strings.TrimSpace(ctx.ProjectEndpoint) == "") {
		return Resolved{}, errors.New("managed project endpoint is required for region selection")
	}
	token, mtlsConfig, credentialID, err := resolveAuthentication(input, ctx, env, engineOverride)
	if err != nil {
		return Resolved{}, err
	}
	if token != "" {
		expired, err := isTokenExpired(token, time.Now())
		if err != nil {
			return Resolved{}, err
		}
		if expired {
			return Resolved{}, errors.New("token has expired (run rstream login or set RSTREAM_AUTHENTICATION_TOKEN)")
		}
	}
	if input.RequireEngine && engine == "" && region == "" {
		switch {
		case ctx != nil:
			return Resolved{}, fmt.Errorf("%w for context %q; set its Engine address with rstream context update", ErrEngineRequired, ctx.Name)
		case len(cfg.Contexts) > 0:
			return Resolved{}, fmt.Errorf("%w; select a saved connection with rstream context use <name>, or run rstream ui", ErrEngineRequired)
		case token != "" && env != nil && env.Auth != nil && env.Auth.Token != nil && firstNonEmpty(input.FlagToken, input.EnvToken) == "":
			return Resolved{}, fmt.Errorf("%w; no project is selected. Run rstream ui or rstream project use <endpoint>", ErrEngineRequired)
		case token != "" || mtlsConfig != nil:
			return Resolved{}, fmt.Errorf("%w; set RSTREAM_ENGINE or create an Engine context with rstream context create", ErrEngineRequired)
		default:
			return Resolved{}, fmt.Errorf("%w; for a hosted project, run rstream login, then rstream project use <endpoint>. For a self-hosted Engine, configure its address and credentials with rstream context create", ErrEngineRequired)
		}
	}
	if input.RequireToken && token == "" && mtlsConfig == nil {
		return Resolved{}, errors.New("authentication is required but not configured (run rstream login, set RSTREAM_AUTHENTICATION_TOKEN, or set RSTREAM_MTLS_CERT_FILE and RSTREAM_MTLS_KEY_FILE)")
	}
	var transport rstream.Dialer
	var transportConfig *TransportConfig
	if ctx != nil {
		if env != nil && NormalizeAPIURL(ctx.APIURL) != "" && NormalizeAPIURL(ctx.APIURL) == NormalizeAPIURL(env.APIURL) {
			transportConfig = MergeTransport(envTransport(env), ctxTransport(ctx))
		} else {
			transportConfig = MergeTransport(nil, ctxTransport(ctx))
		}
	}
	transportOverride := firstNonEmpty(input.FlagTunnelTransport, input.EnvTunnelTransport)
	if transportOverride != "" {
		mode, err := rstream.ParseTunnelTransportMode(transportOverride)
		if err != nil {
			return Resolved{}, err
		}
		if transportConfig == nil {
			transportConfig = &TransportConfig{}
		}
		transportConfig.Mode = string(mode)
		transportConfig.UseQUIC = nil
	} else if input.EnvUseQUIC != nil {
		if transportConfig == nil {
			transportConfig = &TransportConfig{}
		}
		transportConfig.Mode = ""
		transportConfig.UseQUIC = input.EnvUseQUIC
	}
	transport, err = FlattenTransportWithError(transportConfig)
	if err != nil {
		return Resolved{}, err
	}
	tlsClientConfig, err := mergeTLSClientConfig(mtlsConfig, transportConfig)
	if err != nil {
		return Resolved{}, err
	}
	resolvedTransportConfig := MergeTransport(nil, transportConfig)
	if resolvedTransportConfig == nil {
		resolvedTransportConfig = &TransportConfig{Mode: string(rstream.TunnelTransportModeAuto)}
	}
	var mtlsSource *MTLS
	if mtlsConfig != nil && input.FlagMTLSCert == "" && input.FlagMTLSKey == "" && input.EnvMTLSCert == "" && input.EnvMTLSKey == "" {
		if auth := selectedAuth(ctx, env); auth != nil {
			mtlsSource = auth.MTLS
		}
	}
	// An overriding bearer does not inherit the saved identity's issuer.
	// A stored login can still be used without selecting a project.
	storedToken := firstNonEmpty(input.FlagToken, input.EnvToken) == ""
	linked := apiURLExplicit != "" || env != nil
	return Resolved{
		managedToken:        token != "" && (explicitTarget || storedToken && linked),
		APIURL:              apiURL,
		ContextName:         contextName,
		Environment:         env,
		Context:             ctx,
		Engine:              engine,
		StableDomainEngine:  engine,
		Region:              region,
		Token:               token,
		Transport:           transport,
		TransportConfig:     resolvedTransportConfig,
		TLSClientConfig:     tlsClientConfig,
		ControlPlaneHeaders: controlPlaneHeaders,
		CredentialID:        credentialID,
		mtlsSource:          mtlsSource,
	}, nil
}

// HasMTLS reports whether a client identity is configured, including lazy
// external signers. A TLS config containing only server trust is not mTLS.
func (r Resolved) HasMTLS() bool {
	return r.TLSClientConfig != nil && (len(r.TLSClientConfig.Certificates) > 0 || r.TLSClientConfig.GetClientCertificate != nil)
}

func selectedAuth(ctx *Context, env *Environment) *Auth {
	if ctx != nil && ctx.Auth != nil && (ctx.Auth.Token != nil || ctx.Auth.MTLS != nil) {
		return ctx.Auth
	}
	if env != nil && (ctx == nil || NormalizeAPIURL(ctx.APIURL) == NormalizeAPIURL(env.APIURL)) {
		return env.Auth
	}
	return nil
}

func resolveAuthentication(input ResolveInput, ctx *Context, env *Environment, engineOverride string) (string, *tls.Config, string, error) {
	token := firstNonEmpty(input.FlagToken, input.EnvToken)
	explicitToken := token != ""
	shouldResolveToken := input.ResolveToken || input.RequireToken || explicitToken
	if input.TokenOnly {
		if token == "" && shouldResolveToken {
			var err error
			token, err = resolveToken(ctx, env)
			if err != nil {
				return "", nil, "", err
			}
			if token != "" && engineOverrideUsesStoredToken(engineOverride, ctx) {
				return "", nil, "", errors.New("refusing to use a stored token with an explicit engine override; set RSTREAM_AUTHENTICATION_TOKEN or pass --token for the selected engine")
			}
		}
		return token, nil, "", nil
	}
	auth := selectedAuth(ctx, env)
	certFile := firstNonEmpty(input.FlagMTLSCert, input.EnvMTLSCert)
	keyFile := firstNonEmpty(input.FlagMTLSKey, input.EnvMTLSKey)
	explicitMTLS := certFile != "" || keyFile != ""
	if explicitMTLS {
		auth = &Auth{MTLS: &MTLS{CertificateFile: certFile, KeyFile: keyFile}}
	}
	hasMTLS := auth != nil && auth.MTLS != nil && (hasMTLSAlias(auth.MTLS) || auth.MTLS.Storage != nil)
	if hasMTLS && (explicitToken || auth.Token != nil) {
		return "", nil, "", errors.New("token and mTLS authentication cannot be used together")
	}
	if hasMTLS && !explicitMTLS && engineOverrideUsesStoredToken(engineOverride, ctx) {
		return "", nil, "", errors.New("refusing to use stored mTLS credentials with an explicit engine override; select a context for the selected engine or set RSTREAM_MTLS_CERT_FILE and RSTREAM_MTLS_KEY_FILE")
	}
	if token == "" && shouldResolveToken && !hasMTLS {
		var err error
		token, _, err = TokenFromAuth(auth)
		if err != nil {
			return "", nil, "", err
		}
		if token != "" && engineOverrideUsesStoredToken(engineOverride, ctx) {
			return "", nil, "", errors.New("refusing to use a stored token with an explicit engine override; set RSTREAM_AUTHENTICATION_TOKEN or pass --token for the selected engine")
		}
	}
	mtls, _, err := MTLSConfigFromAuth(auth)
	if err != nil {
		return "", nil, "", err
	}
	// Include loaded public material so renewing a file certificate changes the
	// identity even when its path remains the same. Exec identities use the pin.
	source, err := json.Marshal(auth)
	if err != nil {
		return "", nil, "", fmt.Errorf("encode authentication source: %w", err)
	}
	h := sha256.New()
	_, _ = h.Write(source)
	if mtls != nil {
		for _, cert := range mtls.Certificates {
			for _, der := range cert.Certificate {
				_, _ = h.Write(der)
			}
		}
	}
	return token, mtls, fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (r Resolved) StableDomainEndpoint() string {
	if value := strings.TrimSpace(r.StableDomainEngine); value != "" {
		return value
	}
	return r.Engine
}

func ResolveControlPlaneHeaders(env *Environment, raw string) (map[string]string, error) {
	headers := map[string]string{}
	if env != nil {
		configured, err := controlplane.NormalizeHeaders(env.Headers)
		if err != nil {
			return nil, err
		}
		for name, value := range configured {
			headers[name] = value
		}
	}
	if strings.TrimSpace(raw) != "" {
		var runtimeHeaders map[string]string
		if err := json.Unmarshal([]byte(raw), &runtimeHeaders); err != nil {
			return nil, fmt.Errorf("invalid RSTREAM_CONTROL_PLANE_HEADERS JSON: %w", err)
		}
		normalized, err := controlplane.NormalizeHeaders(runtimeHeaders)
		if err != nil {
			return nil, err
		}
		for name, value := range normalized {
			headers[name] = value
		}
	}
	return headers, nil
}

func mergeTLSClientConfig(mtlsConfig *tls.Config, transportConfig *TransportConfig) (*tls.Config, error) {
	engineTLSConfig, err := EngineTLSConfig(transportConfig)
	if err != nil {
		return nil, err
	}
	if mtlsConfig == nil {
		return engineTLSConfig, nil
	}
	if engineTLSConfig == nil {
		return mtlsConfig, nil
	}
	out := mtlsConfig.Clone()
	if engineTLSConfig.RootCAs != nil {
		out.RootCAs = engineTLSConfig.RootCAs
	}
	if engineTLSConfig.ServerName != "" {
		out.ServerName = engineTLSConfig.ServerName
	}
	out.InsecureSkipVerify = engineTLSConfig.InsecureSkipVerify
	return out, nil
}

func engineOverrideUsesStoredToken(engineOverride string, ctx *Context) bool {
	engineOverride = strings.TrimSpace(engineOverride)
	if engineOverride == "" {
		return false
	}
	if ctx == nil {
		return true
	}
	ctxEngine := strings.TrimSpace(ctx.Engine)
	if ctxEngine == "" {
		return true
	}
	return ctxEngine != engineOverride
}

func resolveToken(ctx *Context, env *Environment) (string, error) {
	if ctx != nil {
		if token, ok, err := TokenFromAuth(ctx.Auth); err != nil {
			return "", err
		} else if ok {
			return token, nil
		}
	}
	if env != nil && (ctx == nil || NormalizeAPIURL(ctx.APIURL) == NormalizeAPIURL(env.APIURL)) {
		if token, ok, err := TokenFromAuth(env.Auth); err != nil {
			return "", err
		} else if ok {
			return token, nil
		}
	}
	return "", nil
}

func MTLSConfigFromAuth(auth *Auth) (*tls.Config, bool, error) {
	if auth == nil || auth.MTLS == nil {
		return nil, false, nil
	}
	if strings.TrimSpace(auth.MTLS.Certificate) == "" &&
		strings.TrimSpace(auth.MTLS.Key) == "" &&
		strings.TrimSpace(auth.MTLS.CertificateFile) == "" &&
		strings.TrimSpace(auth.MTLS.KeyFile) == "" &&
		auth.MTLS.Storage == nil {
		return nil, false, nil
	}
	if auth.MTLS.Storage != nil {
		if hasMTLSAlias(auth.MTLS) {
			return nil, false, errors.New("mTLS storage cannot be mixed with certificate/key aliases")
		}
		cfg, err := loadMTLSStorageConfig(auth.MTLS.Storage)
		if err != nil {
			return nil, false, err
		}
		return cfg, true, nil
	}
	cfg, err := loadMTLSConfig(
		auth.MTLS.Certificate,
		auth.MTLS.Key,
		auth.MTLS.CertificateFile,
		auth.MTLS.KeyFile,
	)
	if err != nil {
		return nil, false, err
	}
	return cfg, true, nil
}

func loadMTLSConfig(certPEM string, keyPEM string, certFile string, keyFile string) (*tls.Config, error) {
	certPEM = strings.TrimSpace(certPEM)
	keyPEM = strings.TrimSpace(keyPEM)
	certFile = strings.TrimSpace(certFile)
	keyFile = strings.TrimSpace(keyFile)
	hasInline := certPEM != "" || keyPEM != ""
	hasFiles := certFile != "" || keyFile != ""
	if hasInline && hasFiles {
		return nil, errors.New("mTLS certificate and key must be configured either inline or with files, not both")
	}
	var certificate tls.Certificate
	var err error
	switch {
	case hasInline:
		if certPEM == "" || keyPEM == "" {
			return nil, errors.New("mTLS inline certificate and key are both required")
		}
		certificate, err = tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	case hasFiles:
		if certFile == "" || keyFile == "" {
			return nil, errors.New("mTLS certificate and key files are both required")
		}
		certificate, err = tls.LoadX509KeyPair(certFile, keyFile)
	default:
		return nil, errors.New("mTLS certificate and key are required")
	}
	if err != nil {
		return nil, fmt.Errorf("load mTLS certificate: %w", err)
	}
	return &tls.Config{Certificates: []tls.Certificate{certificate}}, nil
}

func hasMTLSAlias(mtls *MTLS) bool {
	if mtls == nil {
		return false
	}
	return strings.TrimSpace(mtls.Certificate) != "" ||
		strings.TrimSpace(mtls.Key) != "" ||
		strings.TrimSpace(mtls.CertificateFile) != "" ||
		strings.TrimSpace(mtls.KeyFile) != ""
}

func TokenFromAuth(auth *Auth) (string, bool, error) {
	if auth == nil || auth.Token == nil {
		return "", false, nil
	}
	if auth.Token.Storage == nil {
		return "", false, errors.New("token storage kind is required")
	}
	kind := strings.TrimSpace(auth.Token.Storage.Kind)
	if kind == "" {
		return "", false, errors.New("token storage kind is required")
	}
	switch kind {
	case TokenStorageInline:
		return auth.Token.Storage.Value, auth.Token.Storage.Value != "", nil
	case TokenStorageKeychain:
		return tokenFromKeychainStorage(auth.Token.Storage)
	default:
		return "", false, fmt.Errorf("token storage kind %q is not supported", kind)
	}
}

func envTransport(env *Environment) *TransportConfig {
	if env == nil {
		return nil
	}
	return env.Transport
}

func ctxTransport(ctx *Context) *TransportConfig {
	if ctx == nil {
		return nil
	}
	return ctx.Transport
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func isTokenExpired(token string, now time.Time) (bool, error) {
	claims, err := parseJWTClaims(token)
	if err != nil {
		return false, err
	}
	if claims == nil || claims.Exp == nil {
		return false, nil
	}
	exp, err := claims.Exp.Float64()
	if err != nil {
		return false, nil
	}
	return now.After(time.Unix(int64(exp), 0)), nil
}

type jwtClaims struct {
	Exp *json.Number `json:"exp"`
}

func parseJWTClaims(token string) (*jwtClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil, nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, nil
	}
	var claims jwtClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, nil
	}
	return &claims, nil
}
