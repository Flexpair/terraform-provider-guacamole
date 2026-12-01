#!/usr/bin/env bash
set -euo pipefail

client_file="vendor/github.com/techBeck03/guacamole-api-client/client.go"
users_file="vendor/github.com/techBeck03/guacamole-api-client/types/users.go"
connections_file="vendor/github.com/techBeck03/guacamole-api-client/types/connections.go"
env_file="vendor/github.com/techBeck03/guacamole-api-client/.env_example"
mkall_file="vendor/golang.org/x/sys/unix/mkall.sh"
mkerrors_file="vendor/golang.org/x/sys/unix/mkerrors.sh"

perl -0pi -e 's/"io\/ioutil"/"io"/g; s/ioutil\.ReadAll/io.ReadAll/g' "$client_file"
perl -0pi -e 's/\n\t"log"\n/\n/; s/\n\t\t\tlog\.Printf\("%s", err\)//' "$client_file"
perl -0pi -e 's/LastActive int(\s+`json:"lastActive,omitempty"`)/LastActive int64$1/g' "$users_file"
perl -0pi -e 's/"xterm-25color"/"xterm-256color"/g' "$connections_file"
sed -i 's/^GUACAMOLE_PASSWORD=.*/GUACAMOLE_PASSWORD=/' "$env_file"
if [[ $(tail -c 1 "$env_file" | wc -l) -eq 0 ]]; then
  printf '\n' >> "$env_file"
fi
perl -pi -e 's/^(\s*)rm _\$i$/${1}rm "_\$i"/' "$mkall_file"
perl -0pi -e 's/^(errors=\$\(\n\s*echo \x27#include <errno\.h>\x27 \| )\$CC -x c - -E -dM \$ccflags \|$/${1}"\$CC" -x c - -E -dM "\$\@" |/m' "$mkerrors_file"

gofmt -w "$client_file" "$users_file" "$connections_file"

grep -q 'io.ReadAll(resp.Body)' "$client_file"
! grep -q 'ioutil.ReadAll' "$client_file"
! grep -q 'log.Printf("%s", err)' "$client_file"
grep -q 'LastActive int64' "$users_file"
grep -q '"xterm-256color"' "$connections_file"
! grep -q '"xterm-25color"' "$connections_file"
grep -qF 'rm "_$i"' "$mkall_file"
grep -qF '| "$CC" -x c - -E -dM "$@" |' "$mkerrors_file"
grep -q '^GUACAMOLE_PASSWORD=$' "$env_file"
! grep -Eq '^GUACAMOLE_PASSWORD=.+' "$env_file"
