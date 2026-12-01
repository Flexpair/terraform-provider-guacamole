#!/usr/bin/env bash
set -euo pipefail

client_file="vendor/github.com/techBeck03/guacamole-api-client/client.go"
users_file="vendor/github.com/techBeck03/guacamole-api-client/types/users.go"
connections_file="vendor/github.com/techBeck03/guacamole-api-client/types/connections.go"
mkerrors_file="vendor/golang.org/x/sys/unix/mkerrors.sh"
env_file="vendor/github.com/techBeck03/guacamole-api-client/.env_example"

perl -0pi -e 's/"io\/ioutil"/"io"/g; s/ioutil\.ReadAll/io.ReadAll/g' "$client_file"
perl -0pi -e 's/\n\t"log"\n/\n/; s/\n\t\t\tlog\.Printf\("%s", err\)//' "$client_file"
perl -0pi -e 's/LastActive int(\s+`json:"lastActive,omitempty"`)/LastActive int64$1/g' "$users_file"
perl -0pi -e 's/"xterm-25color"/"xterm-256color"/g' "$connections_file"
perl -0pi -e 's/(for i in \$signals\n\tdo\n\t\t)echo -E \x27\t\{\x27\$i\x27, "\x27\$i\x27" \},\x27\n/${1}printf \x27\\t{%s, "%s" },\\n\x27 "\$i" "\$i"\n/' "$mkerrors_file"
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
grep -qF '{%s, "%s" },\n' "$mkerrors_file"
grep -q '^GUACAMOLE_PASSWORD=$' "$env_file"
! grep -Eq '^GUACAMOLE_PASSWORD=.+' "$env_file"
