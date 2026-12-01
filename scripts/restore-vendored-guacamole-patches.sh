#!/usr/bin/env bash
set -euo pipefail

client_file="vendor/github.com/techBeck03/guacamole-api-client/client.go"
users_file="vendor/github.com/techBeck03/guacamole-api-client/types/users.go"
connections_file="vendor/github.com/techBeck03/guacamole-api-client/types/connections.go"
env_file="vendor/github.com/techBeck03/guacamole-api-client/.env_example"
appengine_regen_file="vendor/google.golang.org/appengine/internal/regen.sh"

perl -0pi -e 's/"io\/ioutil"/"io"/g; s/ioutil\.ReadAll/io.ReadAll/g' "$client_file"
perl -0pi -e 's/\n\t"log"\n/\n/; s/\n\t\t\tlog\.Printf\("%s", err\)//' "$client_file"
perl -0pi -e 's/LastActive int(\s+`json:"lastActive,omitempty"`)/LastActive int64$1/g' "$users_file"
perl -0pi -e 's/"xterm-25color"/"xterm-256color"/g' "$connections_file"
sed -i 's/^GUACAMOLE_PASSWORD=.*/GUACAMOLE_PASSWORD=/' "$env_file"
if [[ $(tail -c 1 "$env_file" | wc -l) -eq 0 ]]; then
  printf '\n' >> "$env_file"
fi

# google.golang.org/appengine is an indirect dependency: quote $PKG in its
# regen.sh (no word splitting/globbing) only while a vendor refresh keeps it.
if [[ -f "$appengine_regen_file" ]]; then
  perl -pi -e 's/^pkgdir=\$\((go list -f \S+) \$PKG\)$/pkgdir="\$($1 "\$PKG")"/' "$appengine_regen_file"
  grep -qxF 'pkgdir="$(go list -f '\''{{.Dir}}'\'' "$PKG")"' "$appengine_regen_file"
fi

gofmt -w "$client_file" "$users_file" "$connections_file"

grep -q 'io.ReadAll(resp.Body)' "$client_file"
! grep -q 'ioutil.ReadAll' "$client_file"
! grep -q 'log.Printf("%s", err)' "$client_file"
grep -q 'LastActive int64' "$users_file"
grep -q '"xterm-256color"' "$connections_file"
! grep -q '"xterm-25color"' "$connections_file"
grep -q '^GUACAMOLE_PASSWORD=$' "$env_file"
! grep -Eq '^GUACAMOLE_PASSWORD=.+' "$env_file"
