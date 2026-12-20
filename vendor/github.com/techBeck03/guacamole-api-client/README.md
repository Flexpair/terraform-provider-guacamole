# Go Apache Guacamole API client

This go-based client is intended to be used as an sdk for the [Apache Guacamole](https://guacamole.apache.org/) web API.  To my knowledge this API is undocumented and could therefore change from release to release.

The primary intent of this sdk is to be used with the following Terraform provider:

https://registry.terraform.io/providers/techBeck03/guacamole/latest

Be sure to checkout the release that matches the version of Guacamole you are running.  The developement of this sdk started with the Guacamole 1.2.0 release so no prior releases are currently supported.

# Usage

## Connect/Discconect


```go
package main

import (
	"crypto/x509"
	"fmt"
	"log"
	"os"

	guac "github.com/techBeck03/guacamole-api-client"
)

func main() {
	// Trust a private CA or self-signed certificate. Without RootCAs the
	// system roots are used; verification itself cannot be disabled.
	caPEM, err := os.ReadFile("guacamole-ca.pem")
	if err != nil {
		log.Fatal(err)
	}
	rootCAs := x509.NewCertPool()
	if !rootCAs.AppendCertsFromPEM(caPEM) {
		log.Fatal("guacamole-ca.pem contains no PEM certificate")
	}

	// Read the connection settings from the environment (see .env_example)
	// rather than hard-coding credentials.
	client := guac.New(guac.Config{
		URL:      os.Getenv("GUACAMOLE_URL"),
		Username: os.Getenv("GUACAMOLE_USERNAME"),
		Password: os.Getenv("GUACAMOLE_PASSWORD"),
		RootCAs:  rootCAs,
	})

	err = client.Connect()
	if err != nil {
		log.Fatal(err)
	} else {
		fmt.Println("Connection successful")
	}

	err = client.Disconnect()
	if err != nil {
		log.Fatal(err)
	} else {
		fmt.Println("Disconnect successful")
	}
}
```

## Testing

1) Copy/Rename the example env file and change values to match your envrionment <br>
   ```bash
    cp .env_example .env
    ```
2) Run tests
    ```bash
    make test
    ```

## Examples
Check the examples folder for more detailed usage examples