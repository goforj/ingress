// Package tlspolicy loads host-owned TLS policies independently of application routes.
package tlspolicy

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/mail"
	"os"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Config holds normalized policies loaded together with their certificate and secret material.
// Its selected policy pointers are immutable and must not be modified by callers.
type Config struct {
	present bool
	email   string
	zones   map[string]Policy
}

// Policy describes the most specific host-owned policy covering a hostname.
// DNS and Certificate are immutable after loading.
type Policy struct {
	Zone        string
	Challenge   string
	DNS         *DNS
	Certificate *tls.Certificate
}

// DNS supplies the provider and resolved credential for DNS certificate challenges.
// Token is secret material and must never be logged.
type DNS struct {
	Provider string
	Token    string
}

// fileConfig keeps the accepted file schema separate from normalized runtime policies.
type fileConfig struct {
	TLS *tlsConfig `yaml:"tls"`
}

// tlsConfig limits host configuration to account settings and zone policies.
type tlsConfig struct {
	Email string                `yaml:"email"`
	Zones map[string]zoneConfig `yaml:"zones"`
}

// zoneConfig preserves whether a challenge was explicitly selected.
type zoneConfig struct {
	Challenge   *string    `yaml:"challenge"`
	DNS         *dnsConfig `yaml:"dns"`
	Certificate *string    `yaml:"certificate"`
	Key         *string    `yaml:"key"`
}

// dnsConfig restricts credentials to exactly one host-controlled reference.
type dnsConfig struct {
	Provider  string  `yaml:"provider"`
	TokenFile *string `yaml:"token_file"`
	TokenEnv  *string `yaml:"token_env"`
}

// Load reads an optional host configuration, resolving credentials and certificates immediately.
// Only a missing file selects the automatic default; malformed or unreadable files fail closed.
// Errors intentionally exclude YAML contents, credential values, and parser diagnostics.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Lstat(path); errors.Is(statErr, os.ErrNotExist) {
			return &Config{}, nil
		}
	}
	if err != nil {
		return nil, errors.New("read TLS policy configuration")
	}
	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&document); err != nil || len(document.Content) != 1 {
		return nil, errors.New("invalid TLS policy configuration")
	}
	if err := validateNode(document.Content[0]); err != nil {
		return nil, err
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("TLS policy configuration must contain one document")
	}
	var raw fileConfig
	strict := yaml.NewDecoder(bytes.NewReader(data))
	strict.KnownFields(true)
	if err := strict.Decode(&raw); err != nil || raw.TLS == nil {
		return nil, errors.New("invalid TLS policy configuration fields")
	}
	if raw.TLS.Email != "" {
		address, err := mail.ParseAddress(raw.TLS.Email)
		if err != nil || address.Address != raw.TLS.Email {
			return nil, errors.New("invalid TLS account email")
		}
	}
	config := &Config{present: true, email: raw.TLS.Email, zones: make(map[string]Policy, len(raw.TLS.Zones))}
	for zone, rawPolicy := range raw.TLS.Zones {
		if !ValidHostname(zone) {
			return nil, errors.New("invalid TLS policy zone")
		}
		policy, err := loadPolicy(rawPolicy)
		if err != nil {
			return nil, err
		}
		policy.Zone = zone
		config.zones[zone] = policy
	}
	return config, nil
}

// Present reports whether a configuration file existed when this snapshot was loaded.
func (c *Config) Present() bool { return c.present }

// Email returns the optional ACME account contact address.
func (c *Config) Email() string { return c.email }

// Select returns the longest matching zone on DNS label boundaries.
// Supplied certificates must be valid now and cover the actual hostname, including SAN rules.
func (c *Config) Select(hostname string) (Policy, error) {
	if !ValidHostname(hostname) {
		return Policy{}, errors.New("invalid TLS hostname")
	}
	policy := Policy{Challenge: "auto"}
	for suffix := hostname; ; {
		if match, ok := c.zones[suffix]; ok {
			policy = match
			break
		}
		_, rest, ok := strings.Cut(suffix, ".")
		if !ok {
			break
		}
		suffix = rest
	}
	if policy.Certificate != nil {
		leaf := policy.Certificate.Leaf
		if err := validCertificate(leaf, time.Now()); err != nil {
			return Policy{}, err
		}
		if err := leaf.VerifyHostname(hostname); err != nil {
			return Policy{}, errors.New("supplied TLS certificate does not cover hostname")
		}
	}
	return policy, nil
}

// validateNode rejects implicit types and YAML features that obscure configuration mistakes.
func validateNode(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		return nil
	}
	if node.Kind != yaml.MappingNode || node.Tag != "!!map" {
		return errors.New("TLS policy configuration requires mappings and strings")
	}
	seen := make(map[string]bool)
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] {
			return errors.New("invalid or duplicate TLS policy configuration key")
		}
		seen[key.Value] = true
		if err := validateNode(value); err != nil {
			return err
		}
	}
	return nil
}

// loadPolicy resolves one explicit policy without retaining credential reference paths.
func loadPolicy(raw zoneConfig) (Policy, error) {
	count := 0
	if raw.Challenge != nil {
		count++
	}
	if raw.DNS != nil {
		count++
	}
	if raw.Certificate != nil || raw.Key != nil {
		count++
	}
	if count != 1 {
		return Policy{}, errors.New("TLS zone requires exactly one challenge, DNS, or certificate policy")
	}
	if raw.Challenge != nil {
		switch *raw.Challenge {
		case "auto", "http-01", "tls-alpn-01":
			return Policy{Challenge: *raw.Challenge}, nil
		default:
			return Policy{}, errors.New("unsupported TLS challenge")
		}
	}
	if raw.DNS != nil {
		dns, err := loadDNS(*raw.DNS)
		return Policy{DNS: dns}, err
	}
	if raw.Certificate == nil || raw.Key == nil || *raw.Certificate == "" || *raw.Key == "" {
		return Policy{}, errors.New("TLS certificate policy requires certificate and key files")
	}
	certificate, err := tls.LoadX509KeyPair(*raw.Certificate, *raw.Key)
	if err != nil {
		return Policy{}, errors.New("load supplied TLS certificate and key")
	}
	certificate.Leaf, err = x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		return Policy{}, errors.New("parse supplied TLS certificate")
	}
	if err := validCertificate(certificate.Leaf, time.Now()); err != nil {
		return Policy{}, err
	}
	return Policy{Certificate: &certificate}, nil
}

// loadDNS resolves exactly one credential source without exposing its contents in errors.
func loadDNS(raw dnsConfig) (*DNS, error) {
	if raw.Provider != "cloudflare" {
		return nil, errors.New("unsupported TLS DNS provider")
	}
	if (raw.TokenFile == nil) == (raw.TokenEnv == nil) {
		return nil, errors.New("TLS DNS policy requires exactly one token source")
	}
	var token string
	if raw.TokenFile != nil {
		if *raw.TokenFile == "" {
			return nil, errors.New("empty TLS DNS token file reference")
		}
		data, err := os.ReadFile(*raw.TokenFile)
		if err != nil {
			return nil, errors.New("read TLS DNS token file")
		}
		token = strings.TrimSpace(string(data))
	} else {
		if *raw.TokenEnv == "" {
			return nil, errors.New("empty TLS DNS token environment reference")
		}
		token = strings.TrimSpace(os.Getenv(*raw.TokenEnv))
	}
	if token == "" {
		return nil, errors.New("TLS DNS token is empty or unavailable")
	}
	return &DNS{Provider: raw.Provider, Token: token}, nil
}

// validCertificate enforces leaf validity both when loading and when selecting a policy.
func validCertificate(leaf *x509.Certificate, now time.Time) error {
	if len(leaf.ExtKeyUsage)+len(leaf.UnknownExtKeyUsage) > 0 &&
		!slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) && !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny) {
		return errors.New("supplied TLS certificate does not allow server authentication")
	}
	if now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return errors.New("supplied TLS certificate is not currently valid")
	}
	return nil
}

// ValidHostname accepts canonical DNS names so zone matching cannot bypass label boundaries.
func ValidHostname(host string) bool {
	if len(host) == 0 || len(host) > 253 || net.ParseIP(host) != nil {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, ch := range label {
			if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '-') {
				return false
			}
		}
	}
	return true
}
