#!/usr/bin/env bash
set -euo pipefail

client_file="vendor/github.com/techBeck03/guacamole-api-client/client.go"
users_file="vendor/github.com/techBeck03/guacamole-api-client/types/users.go"
connections_file="vendor/github.com/techBeck03/guacamole-api-client/types/connections.go"
env_file="vendor/github.com/techBeck03/guacamole-api-client/.env_example"
tfplugin6_grpc_file="vendor/github.com/hashicorp/terraform-plugin-go/tfprotov6/internal/tfplugin6/tfplugin6_grpc.pb.go"

perl -0pi -e 's/"io\/ioutil"/"io"/g; s/ioutil\.ReadAll/io.ReadAll/g' "$client_file"
perl -0pi -e 's/\n\t"log"\n/\n/; s/\n\t\t\tlog\.Printf\("%s", err\)//' "$client_file"
perl -0pi -e 's/LastActive int(\s+`json:"lastActive,omitempty"`)/LastActive int64$1/g' "$users_file"
perl -0pi -e 's/"xterm-25color"/"xterm-256color"/g' "$connections_file"
perl -0pi -e 's{(?<!// no-dd-sa:go-best-practices/context-first-argument\n)^(func _Provider_DeleteState_Handler\()}{// The (srv, ctx, dec, interceptor) parameter order is fixed by\n// grpc.MethodHandler, which Provider_ServiceDesc requires for this handler.\n// no-dd-sa:go-best-practices/context-first-argument\n$1}m' "$tfplugin6_grpc_file"
sed -i 's/^GUACAMOLE_PASSWORD=.*/GUACAMOLE_PASSWORD=/' "$env_file"
if [[ $(tail -c 1 "$env_file" | wc -l) -eq 0 ]]; then
  printf '\n' >> "$env_file"
fi

gofmt -w "$client_file" "$users_file" "$connections_file"

grep -q 'io.ReadAll(resp.Body)' "$client_file"
! grep -q 'ioutil.ReadAll' "$client_file"
! grep -q 'log.Printf("%s", err)' "$client_file"
grep -q 'LastActive int64' "$users_file"
grep -q '"xterm-256color"' "$connections_file"
! grep -q '"xterm-25color"' "$connections_file"
grep -B1 '^func _Provider_DeleteState_Handler(' "$tfplugin6_grpc_file" | grep -q '^// no-dd-sa:go-best-practices/context-first-argument$'
grep -q '^GUACAMOLE_PASSWORD=$' "$env_file"
! grep -Eq '^GUACAMOLE_PASSWORD=.+' "$env_file"
