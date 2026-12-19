#!/usr/bin/env bash
# Prüft, ob die bekannten Korrekturen im gebündelten Code noch vorhanden sind.
# Das Skript verändert nichts. Wird es nach einem Vendor-Update ausgeführt und
# meldet etwas fehlt, muss der Fix manuell wieder eingetragen werden
# (siehe docs/vendor-patches.md).
set -euo pipefail

client_file="vendor/github.com/techBeck03/guacamole-api-client/client.go"
users_file="vendor/github.com/techBeck03/guacamole-api-client/types/users.go"
connections_file="vendor/github.com/techBeck03/guacamole-api-client/types/connections.go"
env_file="vendor/github.com/techBeck03/guacamole-api-client/.env_example"
mkerrors_file="vendor/golang.org/x/sys/unix/mkerrors.sh"
mkall_file="vendor/golang.org/x/sys/unix/mkall.sh"
tfplugin5_grpc_file="vendor/github.com/hashicorp/terraform-plugin-go/tfprotov5/internal/tfplugin5/tfplugin5_grpc.pb.go"
tfplugin6_grpc_file="vendor/github.com/hashicorp/terraform-plugin-go/tfprotov6/internal/tfplugin6/tfplugin6_grpc.pb.go"
regen_file="vendor/google.golang.org/appengine/internal/regen.sh"
unicode2ragel_file="vendor/github.com/hashicorp/hcl/v2/hclsyntax/unicode2ragel.rb"

missing=0

# has <datei> <beschreibung> <text>: meldet, wenn <text> nicht vorhanden ist
has() {
  if ! grep -qF -- "$3" "$1"; then
    echo "Fehlt: $2 in $1" >&2
    missing=1
  fi
}

has_line() {
  if ! grep -qxF -- "$3" "$1"; then
    echo "Fehlt: $2 in $1" >&2
    missing=1
  fi
}

# has_not <datei> <beschreibung> <text>: meldet, wenn <text> noch vorhanden ist
has_not() {
  if grep -qF -- "$3" "$1"; then
    echo "Noch vorhanden (muss entfernt sein): $2 in $1" >&2
    missing=1
  fi
}

# guacamole-api-client
has "$client_file" "io.ReadAll statt ioutil.ReadAll" 'io.ReadAll(resp.Body)'
has_not "$client_file" "ioutil.ReadAll" 'ioutil.ReadAll'
has_not "$client_file" "altes log.Printf" 'log.Printf("%s", err)'
has "$users_file" "LastActive als 64-Bit-Zahl" 'LastActive int64'
has "$connections_file" "xterm-256color" '"xterm-256color"'
has_not "$connections_file" "xterm-25color" '"xterm-25color"'

# x/sys Build-Skripte
has "$mkerrors_file" "printf statt echo im Fehler-Listing" '{%s, "%s" },\n'
has "$mkerrors_file" "Fehlernamen zeilenweise lesen" "IFS=\$'\\n' read -r -d '' -a error_names <<<\"\$errors\""
has "$mkerrors_file" "Fehlernamen-Schleife" 'for i in "${error_names[@]}"'
has "$mkerrors_file" "Compiler mit vollem Pfad" '| "$CC" -x c - -E -dM "$@" |'
has "$mkall_file" "Docker-Build mit Build-Tag" '${cmd:+"$cmd"} docker build --tag "generate:$GOOS" "$GOOS"'
has "$mkall_file" "Docker-Lauf mit Build-Tag" '${cmd:+"$cmd"} docker run --rm --interactive --tty --volume "$(cd -- "$(dirname -- "$0")/.." && pwd):/build" "generate:$GOOS"'
has "$mkall_file" "Temp-Datei mit Anführungszeichen" 'rm "_$i"'
has "$mkall_file" "zsyscall-Datei ohne Variablen-Teilung" 'gofmt -w zsyscall_${GOOSARCH}_gccgo.go && gofmt -w zsyscall_${GOOSARCH}_gc.go'

# gRPC-Generierungsdateien: Kommentar zur Parameterreihenfolge
for spec in \
  "$tfplugin5_grpc_file:_Provider_UpgradeResourceState_Handler" \
  "$tfplugin5_grpc_file:_Provider_ValidateActionConfig_Handler" \
  "$tfplugin5_grpc_file:_Provisioner_GetSchema_Handler" \
  "$tfplugin5_grpc_file:_Provider_MoveResourceState_Handler" \
  "$tfplugin5_grpc_file:_Provider_PlanResourceChange_Handler" \
  "$tfplugin6_grpc_file:_Provider_ImportResourceState_Handler" \
  "$tfplugin6_grpc_file:_Provider_DeleteState_Handler" \
  "$tfplugin6_grpc_file:_Provider_StopProvider_Handler" \
  "$tfplugin6_grpc_file:_Provider_UpgradeResourceState_Handler" \
  "$tfplugin6_grpc_file:_Provider_PlanAction_Handler" \
  "$tfplugin6_grpc_file:_Provider_GetProviderSchema_Handler" \
  "$tfplugin6_grpc_file:_Provider_ValidateDataResourceConfig_Handler" \
  "$tfplugin6_grpc_file:_Provider_LockState_Handler" \
  "$tfplugin6_grpc_file:_Provider_ValidateListResourceConfig_Handler" \
  "$tfplugin6_grpc_file:_Provider_ConfigureStateStore_Handler" \
  "$tfplugin6_grpc_file:_Provider_PlanResourceChange_Handler"
do
  file="${spec%:*}"
  handler="${spec##*:}"
  if ! grep -B1 "^func ${handler}(" "$file" | grep -q '^// no-dd-sa:go-best-practices/context-first-argument$'; then
    echo "Fehlt: Kommentar zur Parameterreihenfolge vor ${handler} in $file" >&2
    missing=1
  fi
done

# Beispielumgebungsdatei ohne Passwort
has "$env_file" "leerer Passwort-Platzhalter" 'GUACAMOLE_PASSWORD='
if grep -Eq '^GUACAMOLE_PASSWORD=.+' "$env_file"; then
  echo "Noch vorhanden (muss leer sein): ausgefülltes Passwort in $env_file" >&2
  missing=1
fi

# Code-Generierung, nur falls die Dateien vorhanden sind
if [[ -f "$regen_file" ]]; then
  has "$regen_file" "protoc mit Anführungszeichen" 'protoc --go_out=. "$dir"/*.proto'
  has_line "$regen_file" "Paketverzeichnis als Variable" 'pkgdir="$(go list -f '\''{{.Dir}}'\'' "$PKG")"'
  has_line "$regen_file" "Proto-Dateien zeilenweise" 'find "$PKG/internal" -name '\''*.proto'\'' -exec dirname {} \; | sort -u | while IFS= read -r dir; do'
  has_line "$regen_file" "Generierte Dateien mit find -exec bearbeiten" 'find "$PKG/internal" -type f -name '\''*.pb.go'\'' -exec sed -i '\''/proto.RegisterEnum/d'\'' {} +'
fi

if [[ -f "$unicode2ragel_file" ]]; then
  has "$unicode2ragel_file" "UCS-4-Ende per Interpolation" 'rangestr << "..0x#{to_hex(range.end)}" if range.begin != range.end'
fi

if [[ "$missing" -ne 0 ]]; then
  echo ""
  echo "Es fehlen Korrekturen im gebündelten Code."
  echo "Bitte docs/vendor-patches.md lesen und die dort beschriebenen Änderungen"
  echo "manuell erneut einetragen. Ein automatisches Nachtragen gibt es nicht mehr."
  exit 1
fi

echo "Alle geprüften Korrekturen sind vorhanden."