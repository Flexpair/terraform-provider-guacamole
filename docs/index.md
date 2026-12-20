---
page_title: "Provider: Guacamole"
subcategory: ""
description: |-
  Terraform provider for interacting with Apache Guacamole web API
---

# Guacamole Provider


The guacamole provider is used to interact with the [Apache Guacamole](https://guacamole.apache.org/) web API.  The provider includes the following capabilities

1. Data sources to read users, user groups, connections for ssh, telnet, vnc, rdp, and kubernetes, and connection groups.
2. Resources to perform CRUD operations on users, user groups, connections for ssh, telnet, vnc, rdp, and kubernetes, and connection groups.

This is the Flexpair fork of the upstream provider; fork versions are tracked independently (see the README for the fork version history).

## Required Providers

```terraform
terraform {
  required_providers {
    guacamole = {
      source  = "app.terraform.io/Flexpair/guacamole"
      version = "~> 2.0"
    }
  }
}
```

The provider is published to the HCP Terraform private registry of the Flexpair organization.

## Example Usage

To use the provider you will need the Guacamole web server url, username, and password as shown in the example below

```terraform
provider "guacamole" {
  url      = "https://guacamole.example.com"
  username = "guacadmin"
  password = "guacadmin"
}
```

Alternatively, if you are using dual factor authentication, you will need the Guacamole web server url, token, and data_source as shown in the example below.  One way to retrieve the token is to login via the UI using DFA then open the developer console of your browser.  Inspect any Fetch/XHR operation and you'll find the token in the request headers under `guacamole-token` (this assumes you are using guacamole `1.4` or later)

```terraform
provider "guacamole" {
  url         = "https://guacamole.example.com"
  token       = "8675309"
  data_source = "mysql"
}
```

One more example including optional cookies

```terraform
provider "guacamole" {
  url         = "https://guacamole.example.com"
  token       = "8675309"
  data_source = "mysql"
  cookies     = {
    SERVERID = "field-guacp1-3"
  }
}
```

## TLS Certificate Verification

The provider always verifies the Guacamole server's TLS certificate, including its hostname, because the provider sends the Guacamole credentials, session token, and connection secrets to that server. If the server uses a certificate from a private CA or a self-signed certificate, trust it with `ca_certificate` instead of disabling verification.

```terraform
provider "guacamole" {
  url            = "https://guacamole.example.com"
  username       = "guacadmin"
  password       = "guacadmin"
  ca_certificate = file("${path.module}/guacamole-ca.pem")
}
```

While the server is unreachable, for example while a new gateway boots, the provider keeps retrying for up to about 30 minutes. A certificate that fails verification (untrusted issuer, expired, or not valid for the host in `url`) is reported immediately with its cause instead, because waiting will not fix it. If `ca_certificate` is not yet known during planning, for example because it comes from a component that has not been applied, the provider defers connecting, the same way it does for an empty `url`.

## Schema

- **url** (String) URL of guacamole web server (defaults to environment variable `GUACAMOLE_URL`)
- **username** (String) Username to authenticate to guacamole (defaults to environment variable `GUACAMOLE_USERNAME`)
- **password** (String) Password to authenticate to guacamole (defaults to environment variable `GUACAMOLE_PASSWORD`). At least one of `password` or `token` must be provided; when authenticating with a password, `username` is also required
- **token** (String) Token to authenticate to guacamole (defaults to environment variable `GUACAMOLE_TOKEN`). At least one of `password` or `token` must be provided; when authenticating with a token, `data_source` is also required
- **data_source** (String) Datasource for guacamole configuration data (defaults to environment variable `GUACAMOLE_DATA_SOURCE`).  This parameter is required for token based authentication.  Values must be one of:
  - `mysql`
  - `postgresql`
- **cookies** (Map[string], Optional, Sensitive) Map of cookies to be included with requests if using `token` based authentication.  This parameter helps support cookie based load balancing use cases coupled with dual factor authentication.
- **ca_certificate** (String, Optional) PEM-encoded CA certificate bundle used to verify the Guacamole server's TLS certificate, for example a private CA or the server's self-signed certificate (defaults to environment variable `GUACAMOLE_CA_CERTIFICATE`). When set, only these certificates are trusted instead of the system trust store; the certificate must still be valid for the host in `url`.
- **disable_tls_verification** (Bool, Optional, Deprecated) No longer supported: TLS certificate verification is always enforced, and setting this argument (or `GUACAMOLE_DISABLE_TLS`) to `true` is an error. Use `ca_certificate` to trust a private CA or self-signed certificate.
- **disable_cookies** (Bool, Optional) Whether to disable cookie collection in session (defaults to `false`)

## Using Guacamole Parameter Tokens

Apache Guacamole allows users to use system generated [parmater tokens](https://guacamole.apache.org/doc/gug/configuring-guacamole.html#parameter-tokens) within connection definitions.  The parameter token syntax is the same syntax used for HCL string interpolation of variables and must therefore be escaped.

Below is an example of how to use the `${GUAC_USERNAME}` and `${GUAC_PASSWORD}` parameter tokens

```terraform
resource "guacamole_connection_ssh" "ssh" {
  name = "sshConnection"
  parent_identifier = "ROOT"
  parameters {
    hostname = "testing.example.com"
    username = "$${GUAC_USERNAME}"
    password ="$${GUAC_PASSWORD}"
  }
}
```