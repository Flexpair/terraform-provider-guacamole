package guacamole

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	guac "github.com/techBeck03/guacamole-api-client"
)

// newTLSTokenServer starts a fake Guacamole API over TLS that answers token
// requests and counts every request it receives, so tests can prove that the
// credentials never reach a server whose certificate fails verification. A nil
// cert serves the built-in httptest certificate (valid for 127.0.0.1).
func newTLSTokenServer(t *testing.T, cert *tls.Certificate) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"authToken":"fixture","dataSource":"test"}`))
	}))
	// Rejected handshakes are expected; keep them out of the test output.
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	if cert != nil {
		server.TLS = &tls.Config{Certificates: []tls.Certificate{*cert}}
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, &requests
}

// selfSignedCertificate returns a self-signed CA certificate that is valid only
// for dnsName.
func selfSignedCertificate(t *testing.T, dnsName string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: dnsName},
		DNSNames:              []string{dnsName},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func certificatePEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func mustCACertPool(t *testing.T, pemCerts string) *x509.CertPool {
	t.Helper()
	pool, err := caCertPool(pemCerts)
	if err != nil {
		t.Fatalf("caCertPool() error = %v", err)
	}
	return pool
}

// TestClientRejectsUntrustedServerCertificate covers the default trust store:
// a self-signed server certificate must fail verification before the
// credentials are sent.
func TestClientRejectsUntrustedServerCertificate(t *testing.T) {
	server, requests := newTLSTokenServer(t, nil)

	client := guac.New(guac.Config{URL: server.URL, Username: "guacadmin", Password: "secret"})
	err := client.Connect()

	var verificationErr *tls.CertificateVerificationError
	if !errors.As(err, &verificationErr) {
		t.Fatalf("Connect() error = %v, want a certificate verification error", err)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("untrusted server received %d requests, want 0", got)
	}
}

// TestClientTrustsConfiguredCACertificate covers the supported replacement for
// disabling verification: trusting the server's self-signed certificate.
func TestClientTrustsConfiguredCACertificate(t *testing.T) {
	server, requests := newTLSTokenServer(t, nil)
	rootCAs := mustCACertPool(t, certificatePEM(server.Certificate().Raw))

	client := guac.New(guac.Config{URL: server.URL, Username: "guacadmin", Password: "secret", RootCAs: rootCAs})
	if err := client.Connect(); err != nil {
		t.Fatalf("Connect() error = %v, want success with the server certificate trusted", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("server received %d requests, want 1 token request", got)
	}
}

// TestClientWithRootCAsRejectsOtherIssuers guards against the RootCAs path
// skipping chain verification: a certificate from an untrusted issuer must
// still be rejected, and the configured roots replace the system roots.
func TestClientWithRootCAsRejectsOtherIssuers(t *testing.T) {
	server, requests := newTLSTokenServer(t, nil)
	otherCA := selfSignedCertificate(t, "other-ca.invalid")
	rootCAs := mustCACertPool(t, certificatePEM(otherCA.Certificate[0]))

	client := guac.New(guac.Config{URL: server.URL, Username: "guacadmin", Password: "secret", RootCAs: rootCAs})
	err := client.Connect()

	var unknownAuthority x509.UnknownAuthorityError
	if !errors.As(err, &unknownAuthority) {
		t.Fatalf("Connect() error = %v, want x509.UnknownAuthorityError", err)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("untrusted server received %d requests, want 0", got)
	}
}

// TestClientWithRootCAsVerifiesHostname guards against the RootCAs path
// skipping hostname verification: a trusted certificate issued for another
// host must be rejected.
func TestClientWithRootCAsVerifiesHostname(t *testing.T) {
	cert := selfSignedCertificate(t, "guacamole.invalid")
	server, requests := newTLSTokenServer(t, &cert)
	rootCAs := mustCACertPool(t, certificatePEM(cert.Certificate[0]))

	// server.URL addresses 127.0.0.1, which the certificate does not cover.
	client := guac.New(guac.Config{URL: server.URL, Username: "guacadmin", Password: "secret", RootCAs: rootCAs})
	err := client.Connect()

	var hostnameErr x509.HostnameError
	if !errors.As(err, &hostnameErr) {
		t.Fatalf("Connect() error = %v, want x509.HostnameError", err)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("mismatched server received %d requests, want 0", got)
	}
}

// clearProviderEnv unsets the provider's environment defaults (an empty value
// counts as unset) so ambient GUACAMOLE_* variables cannot affect a test.
func clearProviderEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"GUACAMOLE_URL", "GUACAMOLE_USERNAME", "GUACAMOLE_PASSWORD", "GUACAMOLE_TOKEN",
		"GUACAMOLE_DATA_SOURCE", "GUACAMOLE_CA_CERTIFICATE", "GUACAMOLE_DISABLE_TLS", "GUACAMOLE_DISABLE_COOKIES",
	} {
		t.Setenv(name, "")
	}
}

func testProviderConfig(extra map[string]interface{}) *terraform.ResourceConfig {
	raw := map[string]interface{}{
		"url":      "https://guacamole.example.test",
		"username": "guacadmin",
		"password": "secret",
	}
	for key, value := range extra {
		raw[key] = value
	}
	return terraform.NewResourceConfigRaw(raw)
}

func hasDiagnostic(diags diag.Diagnostics, severity diag.Severity, summary string) bool {
	for _, d := range diags {
		if d.Severity == severity && strings.Contains(d.Summary, summary) {
			return true
		}
	}
	return false
}

func TestProviderRejectsDisabledTLSVerification(t *testing.T) {
	clearProviderEnv(t)

	if diags := Provider().Validate(testProviderConfig(nil)); len(diags) != 0 {
		t.Fatalf("Validate() without disable_tls_verification = %#v, want no diagnostics", diags)
	}

	diags := Provider().Validate(testProviderConfig(map[string]interface{}{"disable_tls_verification": false}))
	if diags.HasError() || !hasDiagnostic(diags, diag.Warning, "deprecated") {
		t.Fatalf("Validate() with disable_tls_verification = false: %#v, want only a deprecation warning", diags)
	}

	diags = Provider().Validate(testProviderConfig(map[string]interface{}{"disable_tls_verification": true}))
	if !hasDiagnostic(diags, diag.Error, "cannot be disabled") {
		t.Fatalf("Validate() with disable_tls_verification = true: %#v, want an error", diags)
	}

	t.Setenv("GUACAMOLE_DISABLE_TLS", "true")
	diags = Provider().Validate(testProviderConfig(nil))
	if !hasDiagnostic(diags, diag.Error, "cannot be disabled") {
		t.Fatalf("Validate() with GUACAMOLE_DISABLE_TLS=true: %#v, want an error", diags)
	}
}

// configureTestProvider configures a fresh provider with testProviderConfig and
// returns the LazyClient it built, or nil when configuration failed.
func configureTestProvider(t *testing.T, config map[string]interface{}) (*LazyClient, diag.Diagnostics) {
	t.Helper()
	provider := Provider()
	diags := provider.Configure(context.Background(), testProviderConfig(config))
	if diags.HasError() {
		return nil, diags
	}
	lazyClient, ok := provider.Meta().(*LazyClient)
	if !ok {
		t.Fatalf("provider meta = %T, want *LazyClient", provider.Meta())
	}
	return lazyClient, diags
}

func TestProviderConfigureCACertificate(t *testing.T) {
	clearProviderEnv(t)
	caPEM := certificatePEM(selfSignedCertificate(t, "guacamole.invalid").Certificate[0])

	cases := []struct {
		name        string
		config      map[string]interface{}
		env         string
		wantRootCAs bool
	}{
		{name: "unset keeps the system roots"},
		{name: "attribute", config: map[string]interface{}{"ca_certificate": caPEM}, wantRootCAs: true},
		{name: "environment", env: caPEM, wantRootCAs: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GUACAMOLE_CA_CERTIFICATE", tc.env)
			lazyClient, diags := configureTestProvider(t, tc.config)
			if diags.HasError() {
				t.Fatalf("Configure() = %#v, want no errors", diags)
			}
			if got := lazyClient.config.RootCAs != nil; got != tc.wantRootCAs {
				t.Fatalf("RootCAs configured = %t, want %t", got, tc.wantRootCAs)
			}
		})
	}
}

func TestProviderConfigureRejectsInvalidCACertificate(t *testing.T) {
	clearProviderEnv(t)
	_, diags := configureTestProvider(t, map[string]interface{}{"ca_certificate": "not a certificate"})
	if !hasDiagnostic(diags, diag.Error, "Invalid ca_certificate") {
		t.Fatalf("Configure() = %#v, want an invalid ca_certificate error", diags)
	}
}
