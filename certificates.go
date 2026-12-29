package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/goforj/ingress/internal/tlspolicy"
	"github.com/libdns/cloudflare"
	"github.com/mholt/acmez/v3"
	"github.com/mholt/acmez/v3/acme"
)

const policyPath = "/etc/forj/ingress.yml"

// certificates shares one cache across every route, even when the host changes DNS providers.
type certificates struct {
	cache     *certmagic.Cache
	storage   certmagic.Storage
	directory string
	roots     *x509.CertPool
	policy    *tlspolicy.Config
	live      func(string) *siteTLS
	jobs      map[string]context.CancelFunc
}

// siteTLS binds only a registered name to its certificate or issuer. A zone alone never authorizes a name.
type siteTLS struct {
	pair *tls.Certificate
	auto *automation
}

// automation shares an issuer between names with the same challenge settings.
type automation struct {
	settings issuerSettings
	manager  *certmagic.Config
	issuer   *certmagic.ACMEIssuer
}

// issuerSettings identifies equivalent policies across reloads without exposing secrets in logs.
type issuerSettings struct {
	email, challenge string
	dns              tlspolicy.DNS
}

// newCertificates keeps private issuers and their credentials separate from public ACME storage.
func (e *edge) newCertificates(path, data, ca string) (*certificates, error) {
	directory, err := issuer()
	if err != nil {
		return nil, err
	}
	policy, err := tlspolicy.Load(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var roots *x509.CertPool
	var renewCheck time.Duration
	if pem, err := os.ReadFile(ca); err == nil {
		// Private CAs can issue five-minute certificates. CertMagic renews within five check intervals.
		renewCheck = 30 * time.Second
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("invalid private CA")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return &certificates{
		directory: directory, roots: roots, policy: policy,
		live:    e.registeredSite,
		storage: &certmagic.FileStorage{Path: filepath.Join(data, "certmagic", url.PathEscape(directory))},
		cache: certmagic.NewCache(certmagic.CacheOptions{
			GetConfigForCert:   e.renewalConfig,
			RenewCheckInterval: renewCheck,
		}),
	}, nil
}

// renewalConfig consults the active snapshot so renewals pick up credential changes and withdrawals.
func (e *edge) renewalConfig(cert certmagic.Certificate) (*certmagic.Config, error) {
	if len(cert.Names) == 1 {
		if site := e.current.Load().sites[cert.Names[0]]; site != nil && site.auto != nil {
			return site.auto.manager, nil
		}
	}
	return nil, errors.New("certificate is no longer managed")
}

// managed assigns exactly one ACME issuer and checks queued renewals against the current route.
func (c *certificates) managed(settings issuerSettings) *automation {
	manager := certmagic.New(c.cache, certmagic.Config{Storage: c.storage})
	active := func(host string) error {
		site := c.live(host)
		if site == nil || site.auto == nil || site.auto.manager != manager {
			return errors.New("certificate policy withdrawn")
		}
		return nil
	}
	// CertMagic's periodic renewal queue outlives the context used for initial issuance.
	manager.ShouldEmitFunc = func(event string) bool { return event == "cert_obtaining" }
	manager.OnEvent = func(_ context.Context, event string, data map[string]any) error {
		if event != "cert_obtaining" {
			return nil
		}
		host, _ := data["identifier"].(string)
		return active(host)
	}
	opts := certmagic.ACMEIssuer{
		CA: c.directory, TrustedRoots: c.roots, Email: settings.email, Agreed: true,
		DisableHTTPChallenge:    settings.challenge == "tls-alpn-01" || settings.dns.Provider != "",
		DisableTLSALPNChallenge: settings.challenge == "http-01" || settings.dns.Provider != "",
	}
	if settings.dns.Provider != "" {
		opts.DNS01Solver = &routeDNS{
			DNS01Solver: &certmagic.DNS01Solver{DNSManager: certmagic.DNSManager{
				DNSProvider: &cloudflare.Provider{APIToken: settings.dns.Token},
			}},
			active: active,
		}
	}
	issuer := certmagic.NewACMEIssuer(manager, opts)
	manager.Issuers = []certmagic.Issuer{issuer}
	return &automation{settings, manager, issuer}
}

// routeDNS checks ownership just before a TXT write. Cleanup must still run after a withdrawal.
type routeDNS struct {
	*certmagic.DNS01Solver
	active func(string) error
}

// Present declines a DNS challenge that was queued before its route or credential changed.
func (d *routeDNS) Present(ctx context.Context, challenge acme.Challenge) error {
	if err := d.active(challenge.Identifier.Value); err != nil {
		return err
	}
	return d.DNS01Solver.Present(ctx, challenge)
}

// prepare validates all affected names before any listener, certificate or route changes.
func (c *certificates) prepare(config *tlspolicy.Config, hosts map[string]*backend, previous map[string]*siteTLS) (map[string]*siteTLS, error) {
	sites := make(map[string]*siteTLS, len(hosts))
	issuers := make(map[issuerSettings]*automation)
	for _, site := range previous {
		if site.auto != nil {
			issuers[site.auto.settings] = site.auto
		}
	}
	for host := range hosts {
		if existing := previous[host]; existing != nil && config == c.policy {
			sites[host] = existing
			continue
		}
		policy, err := config.Select(host)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", host, err)
		}
		if policy.Certificate != nil {
			sites[host] = &siteTLS{pair: policy.Certificate}
			continue
		}
		settings := issuerSettings{email: config.Email(), challenge: policy.Challenge}
		if policy.DNS != nil {
			settings.dns = *policy.DNS
		}
		if issuers[settings] == nil {
			issuers[settings] = c.managed(settings)
		}
		sites[host] = &siteTLS{auto: issuers[settings]}
	}
	return sites, nil
}

// activate starts issuance after binding both public listeners and publishing the challenge routes.
// Only a change in policy or ownership should interrupt a pending order.
func (c *certificates) activate(previous, next map[string]*siteTLS) {
	if c.jobs == nil {
		return
	}
	for host, cancel := range c.jobs {
		if next[host] != nil && next[host].auto == previous[host].auto {
			continue
		}
		cancel()
		delete(c.jobs, host)
		if next[host] == nil || next[host].auto == nil {
			c.cache.RemoveManaged([]certmagic.SubjectIssuer{{Subject: host}})
		}
	}
	for host, site := range next {
		if site.auto == nil || c.jobs[host] != nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		c.jobs[host] = cancel
		if err := site.auto.manager.ManageAsync(ctx, []string{host}); err != nil {
			log.Printf("start certificate management for %s: %v", host, err)
		}
	}
}

// reloadTLS leaves the last good snapshot in service during partial file or secret rotations.
func (e *edge) reloadTLS(path string) error {
	policy, err := tlspolicy.Load(path)
	if err != nil {
		return err
	}
	e.reload.Lock()
	defer e.reload.Unlock()
	if e.certs.policy.Present() && !policy.Present() {
		return errors.New("missing TLS configuration, use tls: {} to restore automatic HTTPS")
	}
	old := e.current.Load()
	next := *old
	next.sites, err = e.certs.prepare(policy, old.hosts, old.sites)
	if err != nil {
		return err
	}
	e.certs.policy = policy
	e.current.Store(&next)
	e.certs.activate(old.sites, next.sites)
	return nil
}

// tlsConfig keeps application protocols ahead of the dedicated ACME negotiation protocol.
func (e *edge) tlsConfig() *tls.Config {
	return &tls.Config{
		NextProtos:     []string{"h2", "http/1.1", acmez.ACMETLS1Protocol},
		GetCertificate: e.getCertificate,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if cs.DidResume && e.registeredSite(cs.ServerName) == nil {
				return errors.New("unregistered domain")
			}
			return nil
		},
	}
}

// registeredSite applies the same SNI rules to new and resumed handshakes. SNI never includes a port.
func (e *edge) registeredSite(name string) *siteTLS {
	return e.current.Load().sites[strings.ToLower(strings.TrimSuffix(name, "."))]
}

// getCertificate checks ownership before consulting any cache, including supplied wildcard certificates.
func (e *edge) getCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	site := e.registeredSite(hello.ServerName)
	if site == nil {
		return nil, errors.New("unregistered domain")
	}
	if len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == acmez.ACMETLS1Protocol && (site.auto == nil || site.auto.issuer.DisableTLSALPNChallenge) {
		return nil, errors.New("TLS-ALPN challenge disabled")
	}
	if site.pair != nil {
		return site.pair, nil
	}
	return site.auto.manager.GetCertificate(hello)
}

// servePlain answers challenges only for registered names and leaves redirects to the normal router.
func (e *edge) servePlain(w http.ResponseWriter, r *http.Request) {
	if certmagic.LooksLikeHTTPChallenge(r) {
		site := e.current.Load().sites[hostName(r.Host)]
		if site != nil && site.auto != nil && site.auto.issuer.HandleHTTPChallenge(w, r) {
			return
		}
		http.NotFound(w, r)
		return
	}
	e.ServeHTTP(w, r)
}
