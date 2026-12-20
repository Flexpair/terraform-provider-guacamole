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

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/go-cty/cty/msgpack"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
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

// configureTestProvider configures a fresh provider the way Terraform does,
// through the protocol server with a msgpack-encoded config, so that
// providerConfigure sees the raw config, including unknown values. url,
// username, and password default to test values; other attributes are null
// unless set in attributes. It returns the LazyClient the provider built, or
// nil when configuration failed.
func configureTestProvider(t *testing.T, attributes map[string]cty.Value) (*LazyClient, []*tfprotov5.Diagnostic) {
	t.Helper()
	provider := Provider()
	ty := schema.InternalMap(provider.Schema).CoreConfigSchema().ImpliedType()
	values := map[string]cty.Value{
		"url":      cty.StringVal("https://guacamole.example.test"),
		"username": cty.StringVal("guacadmin"),
		"password": cty.StringVal("secret"),
	}
	for name, attributeType := range ty.AttributeTypes() {
		if _, ok := values[name]; !ok {
			values[name] = cty.NullVal(attributeType)
		}
	}
	for name, value := range attributes {
		values[name] = value
	}
	configMP, err := msgpack.Marshal(cty.ObjectVal(values), ty)
	if err != nil {
		t.Fatalf("marshal provider config: %v", err)
	}
	resp, err := newGRPCProviderServer(provider).ConfigureProvider(context.Background(), &tfprotov5.ConfigureProviderRequest{
		Config: &tfprotov5.DynamicValue{MsgPack: configMP},
	})
	if err != nil {
		t.Fatalf("ConfigureProvider: %v", err)
	}
	if hasErrorDiagnostic(resp.Diagnostics) {
		return nil, resp.Diagnostics
	}
	lazyClient, ok := provider.Meta().(*LazyClient)
	if !ok {
		t.Fatalf("provider meta = %T, want *LazyClient", provider.Meta())
	}
	return lazyClient, resp.Diagnostics
}

// errorSummaries returns the summaries of the error diagnostics in diags.
func errorSummaries(diags []*tfprotov5.Diagnostic) []string {
	var summaries []string
	for _, d := range diags {
		if d.Severity == tfprotov5.DiagnosticSeverityError {
			summaries = append(summaries, d.Summary)
		}
	}
	return summaries
}

func TestProviderConfigureCACertificate(t *testing.T) {
	clearProviderEnv(t)
	caPEM := certificatePEM(selfSignedCertificate(t, "guacamole.invalid").Certificate[0])

	cases := []struct {
		name           string
		caCertificate  cty.Value
		env            string
		wantConfigured bool
		wantRootCAs    bool
	}{
		{name: "unset keeps the system roots", caCertificate: cty.NullVal(cty.String), wantConfigured: true},
		{name: "attribute", caCertificate: cty.StringVal(caPEM), wantConfigured: true, wantRootCAs: true},
		{name: "environment", caCertificate: cty.NullVal(cty.String), env: caPEM, wantConfigured: true, wantRootCAs: true},
		// HCP Terraform Stacks deferred planning: the CA comes from a component
		// that is not applied yet, so the provider must not connect with the
		// system roots in the meantime.
		{name: "unknown defers connecting", caCertificate: cty.UnknownVal(cty.String)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("GUACAMOLE_CA_CERTIFICATE", tc.env)
			lazyClient, diags := configureTestProvider(t, map[string]cty.Value{"ca_certificate": tc.caCertificate})
			requireNoErrorDiagnostics(t, "ConfigureProvider", diags)
			if got := lazyClient.IsConfigured(); got != tc.wantConfigured {
				t.Fatalf("IsConfigured() = %t, want %t", got, tc.wantConfigured)
			}
			if got := lazyClient.config.RootCAs != nil; got != tc.wantRootCAs {
				t.Fatalf("RootCAs configured = %t, want %t", got, tc.wantRootCAs)
			}
		})
	}
}

// TestProviderReadDefersWhileCACertificateUnknown covers deferred planning with
// a known url but an unknown ca_certificate end to end: Read must leave state
// unchanged without connecting, because the system roots would reject the
// gateway's certificate.
func TestProviderReadDefersWhileCACertificateUnknown(t *testing.T) {
	clearProviderEnv(t)
	lazyClient, diags := configureTestProvider(t, map[string]cty.Value{"ca_certificate": cty.UnknownVal(cty.String)})
	requireNoErrorDiagnostics(t, "ConfigureProvider", diags)
	lazyClient.connect = func(guac.Config) (*guac.Client, error) {
		t.Error("connected to Guacamole while ca_certificate was unknown")
		return nil, errors.New("unexpected connection")
	}
	// If the deferral regresses, fail on the first attempt instead of polling.
	lazyClient.maxAttempts = 1
	lazyClient.sleep = func(time.Duration) {}
	data := schema.TestResourceDataRaw(t, guacamoleUser().Schema, map[string]interface{}{"username": "someone"})
	data.SetId("someone")

	client, readDiags := readWithClient(lazyClient, data)
	if client != nil || readDiags.HasError() {
		t.Fatalf("readWithClient() = %v, %#v; want no client and no diagnostics", client, readDiags)
	}
	if data.Id() != "someone" {
		t.Fatalf("id = %q, want the existing id preserved", data.Id())
	}
}

func TestProviderConfigureRejectsInvalidCACertificate(t *testing.T) {
	clearProviderEnv(t)
	_, diags := configureTestProvider(t, map[string]cty.Value{"ca_certificate": cty.StringVal("not a certificate")})
	if got := errorSummaries(diags); len(got) != 1 || got[0] != "Invalid ca_certificate" {
		t.Fatalf("ConfigureProvider errors = %q, want [Invalid ca_certificate]", got)
	}
}

// TestLazyClientStopsRetryingCertificateVerificationFailures covers the real
// error chain from the vendored client: a certificate that fails verification
// is reported at once with its cause instead of being polled for ~30 minutes.
func TestLazyClientStopsRetryingCertificateVerificationFailures(t *testing.T) {
	server, requests := newTLSTokenServer(t, nil)
	lazyClient := NewLazyClient(guac.Config{URL: server.URL, Username: "guacadmin", Password: "secret"})
	var retries int
	lazyClient.sleep = func(time.Duration) { retries++ }

	_, err := lazyClient.Get()

	var verificationErr *tls.CertificateVerificationError
	if !errors.As(err, &verificationErr) {
		t.Fatalf("Get() error = %v, want a certificate verification error", err)
	}
	if !strings.Contains(err.Error(), "ca_certificate") {
		t.Errorf("Get() error = %q, want guidance to set ca_certificate", err)
	}
	if retries != 0 {
		t.Fatalf("Get() retried %d times, want no retries for a certificate verification failure", retries)
	}
	if got := requests.Load(); got != 0 {
		t.Fatalf("untrusted server received %d requests, want 0", got)
	}
}

// TestLazyClientKeepsRetryingConnectionFailures makes sure only certificate
// failures skip the polling: a server that is not listening yet, as while the
// gateway boots, is still retried.
func TestLazyClientKeepsRetryingConnectionFailures(t *testing.T) {
	server, _ := newTLSTokenServer(t, nil)
	url := server.URL
	server.Close()

	lazyClient := NewLazyClient(guac.Config{URL: url, Username: "guacadmin", Password: "secret"})
	lazyClient.maxAttempts = 3
	var retries int
	lazyClient.sleep = func(time.Duration) { retries++ }

	_, err := lazyClient.Get()
	if err == nil || !strings.Contains(err.Error(), "after 3 attempts") {
		t.Fatalf("Get() error = %v, want a failure after 3 attempts", err)
	}
	if retries != 2 {
		t.Fatalf("Get() retried %d times, want 2 for a refused connection", retries)
	}
}
