#!/usr/bin/env bash
set -euo pipefail

client_file="vendor/github.com/techBeck03/guacamole-api-client/client.go"
client_readme_file="vendor/github.com/techBeck03/guacamole-api-client/README.md"
users_file="vendor/github.com/techBeck03/guacamole-api-client/types/users.go"
connections_file="vendor/github.com/techBeck03/guacamole-api-client/types/connections.go"
mkerrors_file="vendor/golang.org/x/sys/unix/mkerrors.sh"
env_file="vendor/github.com/techBeck03/guacamole-api-client/.env_example"
tfplugin5_grpc_file="vendor/github.com/hashicorp/terraform-plugin-go/tfprotov5/internal/tfplugin5/tfplugin5_grpc.pb.go"
tfplugin6_grpc_file="vendor/github.com/hashicorp/terraform-plugin-go/tfprotov6/internal/tfplugin6/tfplugin6_grpc.pb.go"
health_grpc_file="vendor/google.golang.org/grpc/health/grpc_health_v1/health_grpc.pb.go"
mkall_file="vendor/golang.org/x/sys/unix/mkall.sh"
regen_file="vendor/google.golang.org/appengine/internal/regen.sh"
desc_init_file="vendor/google.golang.org/protobuf/internal/filedesc/desc_init.go"
cty_conversion_primitive_file="vendor/github.com/hashicorp/go-cty/cty/convert/conversion_primitive.go"
health_server_file="vendor/google.golang.org/grpc/health/server.go"
unicode2ragel_file="vendor/github.com/hashicorp/hcl/v2/hclsyntax/unicode2ragel.rb"
marker='^// no-dd-sa:go-best-practices/context-first-argument$'
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ConfigureStateStore_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ApplyResourceChange_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_GetFunctions_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_PlanResourceChange_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"

perl -0pi -e 's/"io\/ioutil"/"io"/g; s/ioutil\.ReadAll/io.ReadAll/g' "$client_file"
perl -0pi -e 's/\n\t"log"\n/\n/; s/\n\t\t\tlog\.Printf\("%s", err\)//' "$client_file"
# CWE-295: upstream New() sets InsecureSkipVerify when DisableTLSVerification
# is true. Replace that flag with RootCAs, a caller-supplied trust store for a
# private CA or self-signed certificate, so verification is never skipped.
root_cas_field="$(cat <<'EOF'
	// RootCAs, if non-nil, replaces the system roots used to verify the
	// server TLS certificate (e.g. a private CA or a self-signed
	// certificate). Certificate verification cannot be disabled.
	RootCAs *x509.CertPool
EOF
)"
verified_tls_client="$(cat <<'EOF'
	client := http.DefaultClient
	if config.RootCAs != nil {
		// Verify the server against the configured roots instead of the
		// system roots; the certificate chain and hostname are still checked.
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			base = &http.Transport{Proxy: http.ProxyFromEnvironment}
		}
		transport := base.Clone()
		transport.TLSClientConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			RootCAs:    config.RootCAs,
		}
		client = &http.Client{Transport: transport}
	}
EOF
)"
perl -0pi -e 's/^(\t"crypto\/tls"\n)(?!\t"crypto\/x509"\n)/$1\t"crypto\/x509"\n/m' "$client_file"
ROOT_CAS_FIELD="$root_cas_field" perl -pi -e 's/^\tDisableTLSVerification\s+bool$/$ENV{ROOT_CAS_FIELD}/' "$client_file"
VERIFIED_TLS_CLIENT="$verified_tls_client" perl -0pi -e 's/^\tvar client \*http\.Client\n\tif config\.DisableTLSVerification \{\n\t\ttransport := &http\.Transport\{\n\t\t\tTLSClientConfig: &tls\.Config\{InsecureSkipVerify: true\},\n\t\t\}\n\t\tclient = &http\.Client\{Transport: transport\}\n\t\} else \{\n\t\tclient = http\.DefaultClient\n\t\}\n/$ENV{VERIFIED_TLS_CLIENT}\n/m' "$client_file"
# The upstream README usage example sets the removed DisableTLSVerification
# field (and misses the log import), so it no longer compiles against the
# patched client. Swap any Go example that references the field for one that
# trusts a private CA through RootCAs and reads its credentials from the
# environment instead of hard-coding them.
client_readme_example="$(cat <<'EOF'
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
EOF
)"
README_EXAMPLE="$client_readme_example" perl -0pi -e 's{^(```go\n)(.*?)^(```)$}{index($2, "DisableTLSVerification") >= 0 ? "$1$ENV{README_EXAMPLE}\n$3" : $&}gmse' "$client_readme_file"
perl -0pi -e 's/LastActive int(\s+`json:"lastActive,omitempty"`)/LastActive int64$1/g' "$users_file"
perl -0pi -e 's/"xterm-25color"/"xterm-256color"/g' "$connections_file"
perl -0pi -e 's/(for i in \$signals\n\tdo\n\t\t)echo -E \x27\t\{\x27\$i\x27, "\x27\$i\x27" \},\x27\n/${1}printf \x27\\t{%s, "%s" },\\n\x27 "\$i" "\$i"\n/' "$mkerrors_file"
perl -pi -e 's/^(\s*)echo "\$\{!indirect\} \$includes" \| \$CC -x c - -E -dM \$ccflags \|$/${1}read -r -a cc_cmd <<<"\$CC" # split into words without glob expansion\n${1}echo "\${!indirect} \$includes" | "\${cc_cmd[\@]}" -x c - -E -dM "\$\@" |/' "$mkerrors_file"
perl -pi -e 's/^(\s*)for i in \$errors$/${1}# Split the error names on newlines only, without glob expansion.\n${1}IFS=\$\x27\\n\x27 read -r -d \x27\x27 -a error_names <<<"\$errors"\n${1}for i in "\${error_names[\@]}"/' "$mkerrors_file"
# Must run after the signal loop body patch above, which anchors on "for i in $signals".
perl -pi -e 's/^(\s*)for i in \$signals$/${1}# Split the signal names on newlines only, without glob expansion.\n${1}IFS=\$\x27\\n\x27 read -r -d \x27\x27 -a signal_names <<<"\$signals"\n${1}for i in "\${signal_names[\@]}"/' "$mkerrors_file"
perl -0pi -e 's/(for i in "\$\{error_names\[\@\]\}"\n\tdo\n\t\t)echo -E \x27\t\{\x27\$i\x27, "\x27\$i\x27" \},\x27\n/${1}printf \x27\\t{%s, "%s" },\\n\x27 "\$i" "\$i"\n/' "$mkerrors_file"
# Must stay after the signal table echo -E -> printf rule above, which anchors
# on the original `for i in $signals` loop header that this rule replaces.
perl -pi -e 's/^(\s*)for i in \$signals$/${1}# Split the signal names on newlines only, without glob expansion.\n${1}IFS=\$\x27\\n\x27 read -r -d \x27\x27 -a signal_names <<<"\$signals"\n${1}for i in "\${signal_names[\@]}"/' "$mkerrors_file"
perl -pi -e 's/^cat _error\.out \| grep -vf _error\.grep \| grep -vf _signal\.grep$/grep -vf _error.grep _error.out | grep -vf _signal.grep/' "$mkerrors_file"
perl -pi -e 's/^(\s*)\$cmd docker build --tag generate:\$GOOS \$GOOS$/$1\${cmd:+"\$cmd"} docker build --tag "generate:\$GOOS" "\$GOOS"/' "$mkall_file"
perl -pi -e 's/^(\s*)\$cmd docker run --rm --interactive --tty --volume \$\(cd -- "\$\(dirname -- "\$0"\)\/\.\." && pwd\):\/build generate:\$GOOS$/$1\${cmd:+"\$cmd"} docker run --rm --interactive --tty --volume "\$(cd -- "\$(dirname -- "\$0")\/.." && pwd):\/build" "generate:\$GOOS"/' "$mkall_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ImportResourceState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_GetMetadata_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_GetSchema_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Health_Check_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Health_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$health_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_OpenEphemeralResource_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_UpgradeResourceState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ValidateActionConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provisioner_GetSchema_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provisioner_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_MoveResourceState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_PlanAction_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provisioner_Stop_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provisioner_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ReadResource_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ApplyResourceChange_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provisioner_ValidateProvisionerConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provisioner_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ReadDataSource_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ValidateListResourceConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_CallFunction_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ValidateProviderConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ImportResourceState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_PlanResourceChange_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_(?:DeleteState|StopProvider|ConfigureProvider)_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}gm' "$tfplugin6_grpc_file"
perl -0pi -e 's/^(\t*)if val\.True\(\) \{\n\1\treturn stringTrue, nil\n\1\} else \{\n\1\treturn stringFalse, nil\n\1\}\n/${1}if val.True() {\n${1}\treturn stringTrue, nil\n${1}}\n${1}return stringFalse, nil\n/m' "$cty_conversion_primitive_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_GetResourceIdentitySchemas_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ValidateStateStoreConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ValidateResourceConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ReadDataSource_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_MoveResourceState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_UpgradeResourceIdentity_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_UpgradeResourceState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_PlanAction_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_GetProviderSchema_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ValidateDataResourceConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_LockState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_ValidateListResourceConfig_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_Configure_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin5_grpc_file"
perl -pi -e 's/^GUACAMOLE_PASSWORD=.*/GUACAMOLE_PASSWORD=/' "$env_file"
if [[ $(tail -c 1 "$env_file" | wc -l) -eq 0 ]]; then
  printf '\n' >> "$env_file"
fi
perl -pi -e 's/^(\s*)sed 1q \$i \| sed \x27s;\^\/\/ ;;\x27 \| sh > _\$i && gofmt < _\$i > \$i$/${1}sed 1q "\$i" | sed \x27s;^\/\/ ;;\x27 | sh > "_\$i" && gofmt < "_\$i" > "\$i"/' "$mkall_file"
grep -qF "sed 1q \"\$i\" | sed 's;^// ;;' | sh > \"_\$i\" && gofmt < \"_\$i\" > \"\$i\"" "$mkall_file"
perl -pi -e 's/^(\s*)rm _\$i$/${1}rm "_\$i"/' "$mkall_file"
perl -0pi -e 's/^(errors=\$\(\n\s*echo \x27#include <errno\.h>\x27 \| )\$CC -x c - -E -dM \$ccflags \|$/${1}"\$CC" -x c - -E -dM "\$\@" |/m' "$mkerrors_file"
# Signal-name scan: split CC into words without glob expansion and pass the
# compiler flags as the original "$@" list. Anchored on the `signals=$(` block
# so the identical top-level _signal.grep pipeline is left untouched.
perl -0pi -e 's/^(signals=\$\(\n)([ \t]*)(echo \x27#include <signal\.h>\x27 \| )\$CC -x c - -E -dM \$ccflags \|$/${1}${2}read -r -a cc_cmd <<<"\$CC" # split into words without glob expansion\n${2}${3}"\${cc_cmd[\@]}" -x c - -E -dM "\$\@" |/m' "$mkerrors_file"
# Only the unindented _signal.grep pipeline matches; the identical, indented
# line in the signals=$( scan is left untouched.
perl -pi -e 's/^echo \x27#include <signal\.h>\x27 \| \$CC -x c - -E -dM \$ccflags \|$/read -r -a cc_cmd <<<"\$CC" # split into words without glob expansion\necho \x27#include <signal.h>\x27 | "\${cc_cmd[\@]}" -x c - -E -dM "\$\@" |/' "$mkerrors_file"
# google.golang.org/appengine is an indirect dependency: quote $PKG and the
# tool name passed to `which` (no word splitting/globbing), derive the base
# directory with a parameter expansion instead of an unquoted echo/sed
# pipeline, stop if the base is empty or equals the package dir (so protoc
# and sed -i never run from the caller's dir), read the proto package dirs
# line by line, and patch protoc and the .pb.go cleanup only while a vendor
# refresh keeps the file.
if [[ -f "$regen_file" ]]; then
  perl -pi -e 's/^(\s*)protoc --go_out=\. \$dir\/\*\.proto$/${1}protoc --go_out=. "\$dir"\/*.proto/' "$regen_file"
  grep -qF 'protoc --go_out=. "$dir"/*.proto' "$regen_file"
  perl -pi -e 's/^pkgdir=\$\((go list -f \S+) \$PKG\)$/pkgdir="\$($1 "\$PKG")"/' "$regen_file"
  grep -qxF 'pkgdir="$(go list -f '\''{{.Dir}}'\'' "$PKG")"' "$regen_file"
  perl -pi -e 's/^echo 1>&2 \$pkgdir$/echo 1>&2 "\$pkgdir"/' "$regen_file"
  grep -qxF 'echo 1>&2 "$pkgdir"' "$regen_file"
  perl -pi -e 's{^base=\$\(echo \$pkgdir.*$}{base=\${pkgdir%/\"\$PKG\"}}' "$regen_file"
  grep -qxF 'base=${pkgdir%/"$PKG"}' "$regen_file"
  perl -pi -e 's/^cd \$base$/# An empty base or a base equal to the package dir would cd to the wrong place.\n[[ -n "\$base" && "\$base" != "\$pkgdir" ]] || die "could not determine base directory of \$PKG"\ncd -- "\$base" || exit 1/' "$regen_file"
  grep -qxF '[[ -n "$base" && "$base" != "$pkgdir" ]] || die "could not determine base directory of $PKG"' "$regen_file"
  grep -qxF 'cd -- "$base" || exit 1' "$regen_file"
  perl -pi -e 's/^for dir in \$\(find \$PKG\/internal -name \x27\*\.proto\x27 \| xargs dirname \| sort \| uniq\); do$/find "\$PKG\/internal" -name \x27*.proto\x27 -exec dirname {} \\; | sort -u | while IFS= read -r dir; do/' "$regen_file"
  grep -qxF 'find "$PKG/internal" -name '\''*.proto'\'' -exec dirname {} \; | sort -u | while IFS= read -r dir; do' "$regen_file"
  perl -pi -e 's/^(\s*)q=\$\(which \$tool\)( \|\| die "didn\x27t find \$tool")$/${1}q="\$(which "\$tool")"$2/' "$regen_file"
  grep -qF 'q="$(which "$tool")"' "$regen_file"
  perl -0pi -e 's{^for f in \$\(find \$PKG/internal -name \x27\*\.pb\.go\x27\); do\n((?:[ \t]+#.*\n)*)[ \t]+sed -i \x27/proto\.RegisterEnum/d\x27 \$f\ndone\n}{my $c = $1; $c =~ s/^[ \t]+//mg; $c . "find \"\$PKG/internal\" -type f -name \x27*.pb.go\x27 -exec sed -i \x27/proto.RegisterEnum/d\x27 {} +\n"}me' "$regen_file"
  grep -qxF 'find "$PKG/internal" -type f -name '\''*.pb.go'\'' -exec sed -i '\''/proto.RegisterEnum/d'\'' {} +' "$regen_file"
fi
perl -pi -e 's/zsyscall_"\$GOOSARCH"_/zsyscall_\${GOOSARCH}_/g if /^\s*echo "\$mksyscall /' "$mkall_file"
# google.golang.org/protobuf: in (*Message).unmarshalSeed, the nested-extension
# loop declared a block-local cursor b that shadowed the b []byte parameter
# (go-best-practices/modify-parameter); rename that cursor to rawExtensions.
# Anchored on md.L1.Extensions so the look-alike (*File) block is untouched.
perl -0pi -e 's{^(\tif numExtensions > 0 \{\n\t\tb := b0\[posExtensions:\]\n\t\tfor i := range md\.L1\.Extensions\.List \{\n.*?^\t\}\n)}{$1 =~ s/\bb\b/rawExtensions/gr}mse' "$desc_init_file"

# google.golang.org/grpc is an indirect dependency (via hashicorp/go-plugin):
# its health server imports grpc_health_v1 twice, as healthgrpc and healthpb.
# Keep only the healthpb alias (as health/client.go does) while a vendor
# refresh keeps the file.
if [[ -f "$health_server_file" ]]; then
  perl -0pi -e 's{^\thealthgrpc "google\.golang\.org/grpc/health/grpc_health_v1"\n}{}m and s{\bhealthgrpc\.}{healthpb.}g if m{^\thealthpb "google.golang.org/grpc/health/grpc_health_v1"$}m' "$health_server_file"
  [[ "$(grep -cF '"google.golang.org/grpc/health/grpc_health_v1"' "$health_server_file")" -eq 1 ]]
fi
# github.com/hashicorp/hcl/v2 is an indirect dependency: write the ALPHTYPES
# hash in hclsyntax's unicode2ragel.rb with the Ruby 1.9 symbol-key syntax
# (`key: value`) only while a vendor refresh keeps the file.
if [[ -f "$unicode2ragel_file" ]]; then
  perl -pi -e 's/^ALPHTYPES = \{ :utf8 => "byte", :ucs4 => "rune" \}$/ALPHTYPES = { utf8: "byte", ucs4: "rune" }/' "$unicode2ragel_file"
  grep -qxF 'ALPHTYPES = { utf8: "byte", ucs4: "rune" }' "$unicode2ragel_file"
fi
# github.com/hashicorp/hcl/v2 is an indirect dependency: build the UCS-4 range
# end in its unicode2ragel.rb with string interpolation instead of `+`
# concatenation, only while a vendor refresh keeps the file.
if [[ -f "$unicode2ragel_file" ]]; then
  perl -pi -e 's/^(\s*)rangestr << "\.\.0x" \+ to_hex\(range\.end\) if range\.begin != range\.end$/${1}rangestr << "..0x#{to_hex(range.end)}" if range.begin != range.end/' "$unicode2ragel_file"
  grep -qF 'rangestr << "..0x#{to_hex(range.end)}" if range.begin != range.end' "$unicode2ragel_file"
fi

gofmt -w "$client_file" "$users_file" "$connections_file"

grep -q 'io.ReadAll(resp.Body)' "$client_file"
! grep -q 'ioutil.ReadAll' "$client_file"
! grep -q 'log.Printf("%s", err)' "$client_file"
# Fail if an upstream change kept the RootCAs patch from applying; a negated
# `! grep` does not trip `set -e`, so test and exit explicitly.
if grep -Eq 'InsecureSkipVerify|DisableTLSVerification' "$client_file"; then
  echo "error: $client_file can still skip TLS certificate verification; re-port the RootCAs patch" >&2
  exit 1
fi
grep -Eq '^[[:blank:]]+RootCAs:[[:blank:]]+config\.RootCAs,$' "$client_file"
if grep -q 'DisableTLSVerification' "$client_readme_file"; then
  echo "error: $client_readme_file still documents the removed DisableTLSVerification field; re-port the README example" >&2
  exit 1
fi
grep -q 'LastActive int64' "$users_file"
grep -q '"xterm-256color"' "$connections_file"
! grep -q '"xterm-25color"' "$connections_file"
grep -qF '{%s, "%s" },\n' "$mkerrors_file"
grep -B1 -F 'echo "${!indirect} $includes" | "${cc_cmd[@]}" -x c - -E -dM "$@" |' "$mkerrors_file" |
  grep -E '^[[:blank:]]*read -r -a cc_cmd <<<"\$CC"([[:blank:]]+#.*)?$' >/dev/null
grep -qF "IFS=\$'\\n' read -r -d '' -a error_names <<<\"\$errors\"" "$mkerrors_file"
grep -qF 'for i in "${error_names[@]}"' "$mkerrors_file"
grep -qF "IFS=\$'\\n' read -r -d '' -a signal_names <<<\"\$signals\"" "$mkerrors_file"
grep -qF 'for i in "${signal_names[@]}"' "$mkerrors_file"
grep -A2 -F 'for i in "${error_names[@]}"' "$mkerrors_file" |
  grep -F "printf '\\t{%s, \"%s\" },\\n' \"\$i\" \"\$i\"" >/dev/null
grep -A1 -F "IFS=\$'\\n' read -r -d '' -a signal_names <<<\"\$signals\"" "$mkerrors_file" |
  grep -F 'for i in "${signal_names[@]}"' >/dev/null
grep -A2 -F 'for i in "${signal_names[@]}"' "$mkerrors_file" |
  grep -F "printf '\\t{%s, \"%s\" },\\n' \"\$i\" \"\$i\"" >/dev/null
grep -qxF 'grep -vf _error.grep _error.out | grep -vf _signal.grep' "$mkerrors_file"
grep -qF '${cmd:+"$cmd"} docker build --tag "generate:$GOOS" "$GOOS"' "$mkall_file"
grep -qF '${cmd:+"$cmd"} docker run --rm --interactive --tty --volume "$(cd -- "$(dirname -- "$0")/.." && pwd):/build" "generate:$GOOS"' "$mkall_file"
grep -B1 '^func _Provider_ImportResourceState_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_CallFunction_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ValidateProviderConfig_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_UpgradeResourceState_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_OpenEphemeralResource_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Health_Check_Handler(' "$health_grpc_file" | grep -q '^// no-dd-sa:go-best-practices/context-first-argument$'
grep -B1 '^func _Provider_GetMetadata_Handler(' "$tfplugin5_grpc_file" | grep -q '^// no-dd-sa:go-best-practices/context-first-argument$'
grep -B1 '^func _Provider_GetSchema_Handler(' "$tfplugin5_grpc_file" | grep -q '^// no-dd-sa:go-best-practices/context-first-argument$'
grep -B1 '^func _Provider_ValidateActionConfig_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provisioner_GetSchema_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_MoveResourceState_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_PlanAction_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ReadDataSource_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provisioner_Stop_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ReadResource_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ApplyResourceChange_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provisioner_ValidateProvisionerConfig_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ValidateListResourceConfig_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ImportResourceState_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_PlanResourceChange_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_Configure_Handler(' "$tfplugin5_grpc_file" | grep -q "$marker"
for handler in DeleteState StopProvider ConfigureProvider; do
  grep -B1 "^func _Provider_${handler}_Handler(" "$tfplugin6_grpc_file" | grep -q "$marker"
done
perl -0777 -e 'local $_ = <>; exit(defined($_) && /^(\t*)if val\.True\(\) \{\n\1\treturn stringTrue, nil\n\1\}\n\1return stringFalse, nil\n/m ? 0 : 1)' "$cty_conversion_primitive_file"
grep -B1 '^func _Provider_GetResourceIdentitySchemas_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ValidateStateStoreConfig_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ValidateResourceConfig_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ReadDataSource_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_MoveResourceState_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_UpgradeResourceIdentity_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_UpgradeResourceState_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_PlanAction_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_GetProviderSchema_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ValidateDataResourceConfig_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_LockState_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ValidateListResourceConfig_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ConfigureStateStore_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_ApplyResourceChange_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_GetFunctions_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -B1 '^func _Provider_PlanResourceChange_Handler(' "$tfplugin6_grpc_file" | grep -q "$marker"
grep -qF 'rm "_$i"' "$mkall_file"
grep -qF '| "$CC" -x c - -E -dM "$@" |' "$mkerrors_file"
# The indented line is the signals=$( scan, the unindented one _signal.grep.
grep -B1 -xF $'\techo \'#include <signal.h>\' | "${cc_cmd[@]}" -x c - -E -dM "$@" |' "$mkerrors_file" |
  grep -E '^[[:blank:]]+read -r -a cc_cmd <<<"\$CC"([[:blank:]]+#.*)?$' >/dev/null
grep -B1 -xF 'echo '\''#include <signal.h>'\'' | "${cc_cmd[@]}" -x c - -E -dM "$@" |' "$mkerrors_file" |
  grep -E '^read -r -a cc_cmd <<<"\$CC"([[:blank:]]+#.*)?$' >/dev/null
grep -qF 'gofmt -w zsyscall_${GOOSARCH}_gccgo.go && gofmt -w zsyscall_${GOOSARCH}_gc.go' "$mkall_file"
grep -qxF $'\t\trawExtensions := b0[posExtensions:]' "$desc_init_file"
grep -qxF $'\t\t\trawExtensions = rawExtensions[n+m:]' "$desc_init_file"
grep -q '^GUACAMOLE_PASSWORD=$' "$env_file"
! grep -Eq '^GUACAMOLE_PASSWORD=.+' "$env_file"
