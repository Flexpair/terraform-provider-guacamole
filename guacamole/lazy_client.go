package guacamole

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	guac "github.com/techBeck03/guacamole-api-client"
)

// LazyClient defers Guacamole authentication until the first API call.
// This allows Terraform to plan resources even when the Guacamole server
// is not yet available (e.g., during HCP Terraform Stacks planning phase
// where the gateway VM has not been created yet).
//
// On first Get() call, it polls the connection every 15 seconds for up to
// roughly 30 minutes to handle the case where the gateway VM has just been
// launched and Docker/Guacamole is still starting up.
//
// When the provider URL is empty (common during Stacks multi-wave planning),
// the client operates in "unconfigured" mode: Get() returns nil without error,
// and resource Read functions leave their existing state unchanged.
type LazyClient struct {
	config guac.Config
	client *guac.Client
	mu     sync.Mutex
	err    error

	connect       func(guac.Config) (*guac.Client, error)
	sleep         func(time.Duration)
	retryInterval time.Duration
	maxAttempts   int
}

const (
	defaultRetryInterval = 15 * time.Second
	defaultMaxAttempts   = 120
)

// NewLazyClient stores the provider configuration without connecting.
func NewLazyClient(config guac.Config) *LazyClient {
	return &LazyClient{
		config:        config,
		connect:       connectGuacamole,
		sleep:         time.Sleep,
		retryInterval: defaultRetryInterval,
		maxAttempts:   defaultMaxAttempts,
	}
}

func connectGuacamole(config guac.Config) (*guac.Client, error) {
	client := guac.New(config)
	if err := client.Connect(); err != nil {
		return nil, err
	}
	return &client, nil
}

// IsConfigured reports whether the provider has a non-empty server URL.
func (lc *LazyClient) IsConfigured() bool {
	return lc.config.URL != ""
}

// isNotFoundError reports whether err originates from a Guacamole REST call
// that returned HTTP 404 (resource missing on the server). The vendored API
// client does not expose typed errors, so the HTTP status is matched from the
// error message, whose format ("failed with status code 404") is produced by
// the client's Call method and is stable across versions.
//
// This lets Read functions treat a missing resource as "recreate" instead of a
// hard error, and Delete functions treat it as already-deleted. Both are
// required when the gateway VM (and therefore the Guacamole database) has been
// replaced, leaving stale numeric IDs in Terraform state.
func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "status code 404")
}

// readWithClient returns an authenticated client for Read operations.
// If the provider URL is empty (Stacks deferred planning), it returns nil
// without changing the resource ID. An empty URL does not establish that the
// remote resource is missing.
func readWithClient(m interface{}, d *schema.ResourceData) (*guac.Client, diag.Diagnostics) {
	lc := m.(*LazyClient)
	if !lc.IsConfigured() {
		return nil, nil
	}
	client, err := lc.Get()
	if err != nil {
		return nil, diag.FromErr(err)
	}
	return client, nil
}

// writeWithClient returns an authenticated client for Create/Update/Delete.
// If the provider URL is empty, it returns an error — write operations
// cannot proceed without a configured server.
func writeWithClient(m interface{}) (*guac.Client, diag.Diagnostics) {
	lc := m.(*LazyClient)
	if !lc.IsConfigured() {
		return nil, diag.Errorf("guacamole provider: server URL not configured (gateway not yet deployed)")
	}
	client, err := lc.Get()
	if err != nil {
		return nil, diag.FromErr(err)
	}
	return client, nil
}

// Get returns an authenticated Guacamole client, connecting on first call.
// Polls at a fixed interval if the server is not yet reachable.
// Subsequent calls return the cached client. Thread-safe.
func (lc *LazyClient) Get() (*guac.Client, error) {
	lc.mu.Lock()
	defer lc.mu.Unlock()

	if lc.client != nil {
		return lc.client, nil
	}
	if lc.err != nil {
		return nil, lc.err
	}

	client, err := lc.connectWithRetry()
	if err != nil {
		lc.err = err
		return nil, lc.err
	}

	lc.client = client
	return lc.client, nil
}

func (lc *LazyClient) connectWithRetry() (*guac.Client, error) {
	connect, sleep, retryInterval, maxAttempts := lc.retryPolicy()

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		client, err := connect(lc.config)
		if err == nil {
			if attempt > 1 {
				log.Printf("[INFO] Guacamole connection succeeded on attempt %d/%d", attempt, maxAttempts)
			}
			return client, nil
		}
		var certErr *tls.CertificateVerificationError
		if errors.As(err, &certErr) {
			// An untrusted, expired, or mismatched certificate will not start
			// passing while the gateway boots, so fail now with the cause
			// instead of polling for ~30 minutes. Only the TLS error is
			// reported: it is raised during the handshake, before any request
			// headers or tokens exist that it could expose.
			return nil, fmt.Errorf("guacamole server certificate could not be verified (not retried): %w; set ca_certificate to the CA or self-signed certificate that issued it, and make sure it covers the host in url", certErr)
		}

		if attempt == maxAttempts {
			break
		}
		log.Printf("[INFO] Guacamole connection attempt %d/%d failed. Retrying in %s...", attempt, maxAttempts, retryInterval)
		sleep(retryInterval)
	}

	return nil, fmt.Errorf("unable to create guacamole client after %d attempts", maxAttempts)
}

func (lc *LazyClient) retryPolicy() (func(guac.Config) (*guac.Client, error), func(time.Duration), time.Duration, int) {
	connect := lc.connect
	if connect == nil {
		connect = connectGuacamole
	}
	sleep := lc.sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	retryInterval := lc.retryInterval
	if retryInterval < 0 {
		retryInterval = 0
	}
	maxAttempts := lc.maxAttempts
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	return connect, sleep, retryInterval, maxAttempts
}
