package guacamole

import (
	"context"
	"crypto/x509"
	"errors"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	guac "github.com/techBeck03/guacamole-api-client"
)

// Provider -
func Provider() *schema.Provider {
	resources := map[string]*schema.Resource{
		"guacamole_user":       guacamoleUser(),
		"guacamole_user_group": guacamoleUserGroup(),
	}
	for name, resource := range connectionSchemas(false) {
		resources[name] = resource
	}

	dataSources := map[string]*schema.Resource{
		"guacamole_user":       dataSourceUser(),
		"guacamole_user_group": dataSourceUserGroup(),
	}
	for name, dataSource := range connectionSchemas(true) {
		dataSources[name] = dataSource
	}

	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"url": {
				Type:        schema.TypeString,
				Required:    true,
				DefaultFunc: schema.EnvDefaultFunc("GUACAMOLE_URL", nil),
			},
			"username": {
				Type:         schema.TypeString,
				Optional:     true,
				RequiredWith: []string{"password"},
				DefaultFunc:  schema.EnvDefaultFunc("GUACAMOLE_USERNAME", nil),
			},
			"password": {
				Type:         schema.TypeString,
				Optional:     true,
				RequiredWith: []string{"username"},
				AtLeastOneOf: []string{"password", "token"},
				Sensitive:    true,
				DefaultFunc:  schema.EnvDefaultFunc("GUACAMOLE_PASSWORD", nil),
			},
			"token": {
				Type:         schema.TypeString,
				Optional:     true,
				AtLeastOneOf: []string{"password", "token"},
				Sensitive:    true,
				DefaultFunc:  schema.EnvDefaultFunc("GUACAMOLE_TOKEN", nil),
			},
			"data_source": {
				Type:             schema.TypeString,
				Optional:         true,
				RequiredWith:     []string{"token"},
				ValidateDiagFunc: validation.ToDiagFunc(validation.StringInSlice([]string{"postgresql", "mysql"}, true)),
				DefaultFunc:      schema.EnvDefaultFunc("GUACAMOLE_DATA_SOURCE", nil),
			},
			"cookies": {
				Type:      schema.TypeMap,
				Optional:  true,
				Sensitive: true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"ca_certificate": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("GUACAMOLE_CA_CERTIFICATE", nil),
			},
			"disable_tls_verification": {
				Type:      schema.TypeBool,
				Optional:  true,
				Sensitive: true,
				// A nil default keeps the deprecation warning to configurations
				// that actually set this argument or GUACAMOLE_DISABLE_TLS.
				DefaultFunc:      schema.EnvDefaultFunc("GUACAMOLE_DISABLE_TLS", nil),
				Deprecated:       "TLS certificate verification can no longer be disabled. Remove disable_tls_verification and use ca_certificate to trust a private CA or self-signed certificate.",
				ValidateDiagFunc: validateTLSVerificationNotDisabled,
			},
			"disable_cookies": {
				Type:        schema.TypeBool,
				Optional:    true,
				Sensitive:   true,
				DefaultFunc: schema.EnvDefaultFunc("GUACAMOLE_DISABLE_COOKIES", false),
			},
		},
		ResourcesMap:         resources,
		DataSourcesMap:       dataSources,
		ConfigureContextFunc: providerConfigure,
	}
}

var (
	sshResourceFields          = []string{"password", "private_key", "passphrase"}
	sshDataSourceFields        = []string{"private_key", "passphrase"}
	rdpCredentialFields        = []string{"password", "gateway_password", "sftp_password", "sftp_private_key", "sftp_passphrase"}
	vncCredentialFields        = []string{"password", "sftp_password", "sftp_private_key", "sftp_passphrase"}
	kubernetesCredentialFields = []string{"client_cert", "client_key"}
)

type connectionSchemaDefinition struct {
	name             string
	resource         func() *schema.Resource
	dataSource       func() *schema.Resource
	resourceFields   []string
	dataSourceFields []string
	// decorate attaches plan-time schema validation to resource schemas.
	decorate func(*schema.Resource) *schema.Resource
}

var connectionSchemaDefinitions = []connectionSchemaDefinition{
	{
		name:             "guacamole_connection_ssh",
		resource:         guacamoleConnectionSSH,
		dataSource:       dataSourceConnectionSSH,
		resourceFields:   sshResourceFields,
		dataSourceFields: sshDataSourceFields,
		decorate:         func(r *schema.Resource) *schema.Resource { return applyConnectionValidation(r, sshValidationSpec()) },
	},
	{
		name:           "guacamole_connection_telnet",
		resource:       guacamoleConnectionTelnet,
		dataSource:     dataSourceConnectionTelnet,
		resourceFields: []string{"password"},
		decorate:       func(r *schema.Resource) *schema.Resource { return applyConnectionValidation(r, telnetValidationSpec()) },
	},
	{
		name:             "guacamole_connection_rdp",
		resource:         guacamoleConnectionRDP,
		dataSource:       dataSourceConnectionRDP,
		resourceFields:   rdpCredentialFields,
		dataSourceFields: rdpCredentialFields,
		decorate:         func(r *schema.Resource) *schema.Resource { return applyConnectionValidation(r, rdpValidationSpec()) },
	},
	{
		name:             "guacamole_connection_vnc",
		resource:         guacamoleConnectionVNC,
		dataSource:       dataSourceConnectionVNC,
		resourceFields:   vncCredentialFields,
		dataSourceFields: vncCredentialFields,
		decorate:         func(r *schema.Resource) *schema.Resource { return applyConnectionValidation(r, vncValidationSpec()) },
	},
	{
		name:             "guacamole_connection_kubernetes",
		resource:         guacamoleConnectionKubernetes,
		dataSource:       dataSourceConnectionKubernetes,
		resourceFields:   kubernetesCredentialFields,
		dataSourceFields: kubernetesCredentialFields,
		decorate: func(r *schema.Resource) *schema.Resource {
			return applyConnectionValidation(r, kubernetesValidationSpec())
		},
	},
	{
		name:       "guacamole_connection_group",
		resource:   guacamoleConnectionGroup,
		dataSource: dataSourceConnectionGroup,
		decorate:   applyConnectionGroupValidation,
	},
}

func connectionSchemas(dataSource bool) map[string]*schema.Resource {
	result := make(map[string]*schema.Resource, len(connectionSchemaDefinitions))
	for _, definition := range connectionSchemaDefinitions {
		resource := definition.resource()
		fields := definition.resourceFields
		if dataSource {
			resource = definition.dataSource()
			fields = definition.dataSourceFields
		} else if definition.decorate != nil {
			resource = definition.decorate(resource)
		}
		result[definition.name] = markConnectionParametersSensitive(resource, fields...)
	}
	return result
}

func markConnectionParametersSensitive(resource *schema.Resource, fields ...string) *schema.Resource {
	if len(fields) == 0 {
		return resource
	}
	parameters := resource.Schema["parameters"].Elem.(*schema.Resource).Schema
	for _, field := range fields {
		parameters[field].Sensitive = true
	}
	return resource
}

// validateTLSVerificationNotDisabled rejects disable_tls_verification = true.
// Skipping certificate verification would let anyone on the network path
// impersonate the Guacamole server and capture the provider credentials,
// session token, and every connection secret it manages (CWE-295).
func validateTLSVerificationNotDisabled(v interface{}, path cty.Path) diag.Diagnostics {
	if disabled, _ := v.(bool); !disabled {
		return nil
	}
	return diag.Diagnostics{{
		Severity:      diag.Error,
		Summary:       "TLS certificate verification cannot be disabled",
		Detail:        "The provider always verifies the Guacamole server certificate. If the server uses a private CA or a self-signed certificate, set ca_certificate (or GUACAMOLE_CA_CERTIFICATE) to that PEM-encoded certificate instead.",
		AttributePath: path,
	}}
}

// caCertPool parses a PEM-encoded CA certificate bundle into the pool used to
// verify the Guacamole server certificate in place of the system roots. An
// empty bundle returns a nil pool, which keeps the system roots.
func caCertPool(pemCerts string) (*x509.CertPool, error) {
	if pemCerts == "" {
		return nil, nil
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(pemCerts)) {
		return nil, errors.New("no PEM-encoded certificate could be parsed")
	}
	return pool, nil
}

func providerConfigure(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	url := strings.TrimRight(d.Get("url").(string), "/")
	username := d.Get("username").(string)
	password := d.Get("password").(string)
	token := d.Get("token").(string)
	dataSource := d.Get("data_source").(string)
	disableCookies := d.Get("disable_cookies").(bool)

	if rawConfig := d.GetRawConfig(); !rawConfig.IsNull() && !rawConfig.GetAttr("ca_certificate").IsKnown() {
		return NewLazyClient(guac.Config{}), nil
	}
	rootCAs, err := caCertPool(d.Get("ca_certificate").(string))
	if err != nil {
		return nil, diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "Invalid ca_certificate",
			Detail:        err.Error(),
			AttributePath: cty.GetAttrPath("ca_certificate"),
		}}
	}

	cookies := make(map[string]string)
	cookieMap := d.Get("cookies").(map[string]interface{})
	if len(cookieMap) > 0 {
		for k, v := range cookieMap {
			cookies[k] = v.(string)
		}
	}

	config := guac.Config{
		URL:            url,
		Username:       username,
		Password:       password,
		Token:          token,
		DataSource:     dataSource,
		Cookies:        cookies,
		RootCAs:        rootCAs,
		DisableCookies: disableCookies,
	}

	// Return a LazyClient that defers authentication until the first API call.
	// This allows Terraform to plan resources even when the Guacamole server
	// is not yet available (e.g., during HCP Terraform Stacks planning).
	return NewLazyClient(config), nil
}
