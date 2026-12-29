package tlspolicy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLoadDefault verifies that only absent configuration selects the implicit default.
func TestLoadDefault(t *testing.T) {
	config, err := Load(filepath.Join(t.TempDir(), "missing.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if config.Present() || config.Email() != "" {
		t.Fatal("absent config retained settings")
	}
	policy, err := config.Select("shop.example.com")
	if err != nil || policy.Challenge != "auto" || policy.Zone != "" {
		t.Fatalf("default policy: %+v, %v", policy, err)
	}
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("directory accepted as config")
	}
	link := filepath.Join(t.TempDir(), "ingress.yml")
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing.yml"), link); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(link); err == nil {
		t.Fatal("present dangling symlink treated as absent configuration")
	}
	config, err = Load(writeConfig(t, "tls: {}\n"))
	if err != nil || !config.Present() {
		t.Fatalf("explicit default: %v", err)
	}
}

// TestSelectZones verifies exact matches, longest suffixes, and hostname boundaries.
func TestSelectZones(t *testing.T) {
	config, err := Load(writeConfig(t, `tls:
  email: admin@example.com
  zones:
    example.com:
      challenge: http-01
    private.example.com:
      challenge: tls-alpn-01
    auto.example.com:
      challenge: auto
`))
	if err != nil {
		t.Fatal(err)
	}
	if config.Email() != "admin@example.com" || !config.Present() {
		t.Fatal("account settings were lost")
	}
	for _, test := range []struct{ host, zone, challenge string }{
		{"example.com", "example.com", "http-01"},
		{"shop.example.com", "example.com", "http-01"},
		{"private.example.com", "private.example.com", "tls-alpn-01"},
		{"deep.private.example.com", "private.example.com", "tls-alpn-01"},
		{"auto.example.com", "auto.example.com", "auto"},
		{"notexample.com", "", "auto"},
		{"example.com.evil.test", "", "auto"},
	} {
		t.Run(test.host, func(t *testing.T) {
			policy, err := config.Select(test.host)
			if err != nil || policy.Zone != test.zone || policy.Challenge != test.challenge {
				t.Fatalf("selection: %+v, %v", policy, err)
			}
		})
	}
	for _, host := range []string{"", "EXAMPLE.com", "*.example.com", "example.com.", "bad..example.com", "-bad.example.com", "bad-.example.com", "under_score.example.com", "127.0.0.1", "::1", "example.com:443", strings.Repeat("a", 64) + ".com", strings.Repeat("a.", 127) + "com"} {
		if _, err := config.Select(host); err == nil {
			t.Errorf("accepted invalid hostname %q", host)
		}
	}
}

// TestLoadRejectsInvalidConfiguration ensures present mistakes never fall back to automatic TLS.
func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	for name, text := range map[string]string{
		"empty":                         "",
		"comment":                       "# nothing\n",
		"missing tls":                   "{}",
		"unknown root":                  "tls: {}\nother: secret-marker",
		"unknown tls":                   "tls: {emali: secret-marker}",
		"duplicate root":                "tls: {}\ntls: {}",
		"duplicate zone":                "tls: {zones: {example.com: {challenge: auto}, example.com: {challenge: auto}}}",
		"duplicate policy":              "tls: {zones: {example.com: {challenge: auto, challenge: http-01}}}",
		"malformed":                     "tls: [secret-marker",
		"multiple documents":            "tls: {}\n---\ntls: {}",
		"null document":                 "null",
		"null tls":                      "tls:",
		"null zones":                    "tls: {zones: null}",
		"alias":                         "tls: &alias {zones: {example.com: *alias}}",
		"merge":                         "tls: {<<: {email: admin@example.com}}",
		"numeric scalar":                "tls: {email: 123}",
		"sequence":                      "tls: {zones: []}",
		"invalid email":                 "tls: {email: secret-marker}",
		"display email":                 "tls: {email: 'Admin <admin@example.com>'}",
		"upper zone":                    zoneYAML("EXAMPLE.com", "challenge: auto"),
		"wildcard zone":                 zoneYAML("'*.example.com'", "challenge: auto"),
		"ip zone":                       zoneYAML("127.0.0.1", "challenge: auto"),
		"trailing dot zone":             zoneYAML("example.com.", "challenge: auto"),
		"empty policy":                  zoneYAML("example.com", ""),
		"unknown policy":                zoneYAML("example.com", "challange: secret-marker"),
		"invalid challenge":             zoneYAML("example.com", "challenge: secret-marker"),
		"null challenge":                zoneYAML("example.com", "challenge: null"),
		"empty challenge":               zoneYAML("example.com", "challenge: ''"),
		"mixed modes":                   zoneYAML("example.com", "challenge: auto, dns: {provider: cloudflare, token_env: SECRET}"),
		"certificate only":              zoneYAML("example.com", "certificate: /missing"),
		"key only":                      zoneYAML("example.com", "key: /missing"),
		"empty certificate":             zoneYAML("example.com", "certificate: '', key: /missing"),
		"empty key":                     zoneYAML("example.com", "certificate: /missing, key: ''"),
		"missing certificate files":     zoneYAML("example.com", "certificate: /missing, key: /missing"),
		"mixed certificate":             zoneYAML("example.com", "challenge: auto, certificate: /missing, key: /missing"),
		"unknown provider":              zoneYAML("example.com", "dns: {provider: secret-marker, token_env: SECRET}"),
		"missing source":                zoneYAML("example.com", "dns: {provider: cloudflare}"),
		"two sources":                   zoneYAML("example.com", "dns: {provider: cloudflare, token_file: /missing, token_env: SECRET}"),
		"empty file reference":          zoneYAML("example.com", "dns: {provider: cloudflare, token_file: ''}"),
		"empty environment reference":   zoneYAML("example.com", "dns: {provider: cloudflare, token_env: ''}"),
		"missing token file":            zoneYAML("example.com", "dns: {provider: cloudflare, token_file: /missing}"),
		"unavailable token environment": zoneYAML("example.com", "dns: {provider: cloudflare, token_env: TLS_POLICY_MISSING_TOKEN}"),
		"unknown DNS field":             zoneYAML("example.com", "dns: {provider: cloudflare, token: secret-marker}"),
	} {
		t.Run(name, func(t *testing.T) {
			config, err := Load(writeConfig(t, text))
			if err == nil || config != nil {
				t.Fatal("invalid configuration accepted")
			}
			if strings.Contains(err.Error(), "secret-marker") {
				t.Fatal("configuration error exposed input")
			}
		})
	}
}

// TestLoadDNS verifies eager secret resolution and rejects empty credentials.
func TestLoadDNS(t *testing.T) {
	t.Setenv("TLS_POLICY_TEST_TOKEN", "  private-token-value \n")
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(" private-token-value\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"token_env: TLS_POLICY_TEST_TOKEN", "token_file: " + file} {
		config, err := Load(writeConfig(t, zoneYAML("example.com", "dns: {provider: cloudflare, "+source+"}")))
		if err != nil {
			t.Fatal(err)
		}
		policy, err := config.Select("app.example.com")
		if err != nil || policy.DNS == nil || policy.DNS.Provider != "cloudflare" || policy.DNS.Token != "private-token-value" || policy.Challenge != "" {
			t.Fatal("DNS credential was not resolved")
		}
	}
	t.Setenv("TLS_POLICY_TEST_TOKEN", " \n")
	if err := os.WriteFile(file, []byte(" \n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"token_env: TLS_POLICY_TEST_TOKEN", "token_file: " + file} {
		if _, err := Load(writeConfig(t, zoneYAML("example.com", "dns: {provider: cloudflare, "+source+"}"))); err == nil {
			t.Fatal("empty credential accepted")
		}
	}
}

// TestCertificateUsage prevents replacing a working server certificate with a client-only one.
func TestCertificateUsage(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name    string
		usages  []x509.ExtKeyUsage
		allowed bool
	}{
		{"unrestricted", nil, true},
		{"any", []x509.ExtKeyUsage{x509.ExtKeyUsageAny}, true},
		{"server", []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}, true},
		{"client", []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, false},
	} {
		leaf := &x509.Certificate{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), ExtKeyUsage: test.usages}
		if err := validCertificate(leaf, now); (err == nil) != test.allowed {
			t.Errorf("%s: %v", test.name, err)
		}
	}
}

// TestSuppliedCertificate validates material at load time and SAN coverage at selection time.
func TestSuppliedCertificate(t *testing.T) {
	now := time.Now()
	cert, key := writeCertificate(t, []string{"*.example.com", "exact.other.test"}, now.Add(-time.Hour), now.Add(time.Hour))
	config, err := Load(writeConfig(t, zoneYAML("example.com", "certificate: "+cert+", key: "+key)))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := config.Select("app.example.com")
	if err != nil || policy.Certificate == nil || policy.DNS != nil || policy.Challenge != "" {
		t.Fatal("valid wildcard certificate was rejected")
	}
	for _, host := range []string{"example.com", "nested.app.example.com"} {
		if _, err := config.Select(host); err == nil {
			t.Errorf("wildcard certificate accepted for %s", host)
		}
	}
	policy.Certificate.Leaf.NotAfter = now.Add(-time.Minute)
	if _, err := config.Select("app.example.com"); err == nil {
		t.Fatal("expired selected certificate accepted")
	}
	exactCert, exactKey := writeCertificate(t, []string{"example.com"}, now.Add(-time.Hour), now.Add(time.Hour))
	exactConfig, err := Load(writeConfig(t, zoneYAML("example.com", "certificate: "+exactCert+", key: "+exactKey)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exactConfig.Select("example.com"); err != nil {
		t.Fatal("exact SAN rejected")
	}
	if _, err := exactConfig.Select("app.example.com"); err == nil {
		t.Fatal("apex SAN accepted for child hostname")
	}
	for _, test := range []struct {
		name       string
		start, end time.Time
	}{
		{"expired", now.Add(-2 * time.Hour), now.Add(-time.Hour)},
		{"future", now.Add(time.Hour), now.Add(2 * time.Hour)},
	} {
		t.Run(test.name, func(t *testing.T) {
			cert, key := writeCertificate(t, []string{"example.com"}, test.start, test.end)
			if _, err := Load(writeConfig(t, zoneYAML("example.com", "certificate: "+cert+", key: "+key))); err == nil {
				t.Fatal("invalid certificate validity accepted")
			}
		})
	}
	otherCert, otherKey := writeCertificate(t, []string{"example.com"}, now.Add(-time.Hour), now.Add(time.Hour))
	if _, err := Load(writeConfig(t, zoneYAML("example.com", "certificate: "+cert+", key: "+otherKey))); err == nil {
		t.Fatal("mismatched key accepted")
	}
	if err := os.WriteFile(otherCert, []byte("secret-marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(writeConfig(t, zoneYAML("example.com", "certificate: "+otherCert+", key: "+otherKey))); err == nil || strings.Contains(err.Error(), "secret-marker") {
		t.Fatal("malformed PEM accepted or exposed")
	}
	cnCert, cnKey := writeCertificate(t, nil, now.Add(-time.Hour), now.Add(time.Hour))
	cnConfig, err := Load(writeConfig(t, zoneYAML("example.com", "certificate: "+cnCert+", key: "+cnKey)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cnConfig.Select("example.com"); err == nil {
		t.Fatal("legacy common name accepted without SAN")
	}
}

// writeConfig creates an isolated configuration without altering repository fixtures.
func writeConfig(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ingress.yml")
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

// zoneYAML makes single-zone validation cases readable without exposing parser internals.
func zoneYAML(zone, policy string) string {
	return "tls: {zones: {" + zone + ": {" + policy + "}}}"
}

// writeCertificate produces self-contained material for SAN, key, and validity checks.
func writeCertificate(t *testing.T, names []string, start, end time.Time) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "example.com"},
		DNSNames: names, NotBefore: start, NotAfter: end,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "certificate.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}
