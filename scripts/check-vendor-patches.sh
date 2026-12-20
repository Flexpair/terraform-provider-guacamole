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
  local file="$1" description="$2" text="$3"
  if ! grep -qF -- "$text" "$file"; then
    echo "Fehlt: $description in $file" >&2
    missing=1
  fi
}


has_line() {
  local file="$1" description="$2" text="$3"
  if ! grep -qxF -- "$text" "$file"; then
    echo "Fehlt: $description in $file" >&2
    missing=1
  fi
}


# has_not <datei> <beschreibung> <text>: meldet, wenn <text> noch vorhanden ist
has_not() {
  local file="$1" description="$2" text="$3"
  if grep -qF -- "$text" "$file"; then
    echo "Noch vorhanden (muss entfernt sein): $description in $file" >&2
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
# Fehler- und Signal-Tabelle: Format und quoted Argumente auf beiden Zeilen.
printf_format='{%s, "%s" },'
printf_args='"$i" "$i"'
printf_lines=$(grep -F -- "$printf_format" "$mkerrors_file" | grep -cF -- "$printf_args" || true)
if [[ "$printf_lines" -ne 2 ]]; then
  echo "Fehlt: printf-Zeilen mit Format und quoted Argumenten in Fehler- und Signal-Tabelle in $mkerrors_file" >&2
  missing=1
fi
has "$mkerrors_file" "Fehlernamen zeilenweise lesen" "IFS=\$'\\n' read -r -d '' -a error_names <<<\"\$errors\""
has "$mkerrors_file" "Fehlernamen-Schleife" 'for i in "${error_names[@]}"'
has "$mkerrors_file" "cgo-Pipeline mit quoted CC und \$@" 'echo "${!indirect} $includes" | "${cc_cmd[@]}" -x c - -E -dM "$@" |'
has_not "$mkerrors_file" "altes unquoted cgo-Pipeline" 'echo "${!indirect} $includes" | $CC'
has_not "$mkerrors_file" "unquoted errno-Scand oder _error.grep" "echo '#include <errno.h>' | \$CC -x c - -E -dM \$ccflags |"
has_not "$mkerrors_file" "unquoted Signal-Scand" "echo '#include <signal.h>' | \$CC -x c - -E -dM \$ccflags |"
has "$mkall_file" "Docker-Build mit Build-Tag" '${cmd:+"$cmd"} docker build --tag "generate:$GOOS" "$GOOS"'
has "$mkall_file" "Docker-Lauf mit Build-Tag" '${cmd:+"$cmd"} docker run --rm --interactive --tty --volume "$(cd -- "$(dirname -- "$0")/.." && pwd):/build" "generate:$GOOS"'
has "$mkall_file" "Temp-Datei mit Anführungszeichen" 'rm "_$i"'
has "$mkall_file" "zsyscall-Datei ohne Variablen-Teilung" 'gofmt -w zsyscall_${GOOSARCH}_gccgo.go && gofmt -w zsyscall_${GOOSARCH}_gc.go'

# check_grpc_markers <datei>: meldet jede unary-Handler-Funktion, ohne die
# Direktive unmittelbar über der Definition zu stehen.
check_grpc_markers() {
  unmarked=$(
    awk '
      /^func _[A-Za-z0-9_]+_Handler\(srv (interface\{\}|any), ctx context\.Context, dec func\(interface\{\}\) error, interceptor grpc\.UnaryServerInterceptor\)/ {
        if (prev != "// no-dd-sa:go-best-practices/context-first-argument") {
          name = $0
          sub(/^func /, "", name)
          sub(/\(.*/, "", name)
          print name
        }
      }
      { prev = $0 }
    ' "$1"
  )
  if [[ -n "$unmarked" ]]; then
    echo "Fehlt: Kommentar zur Parameterreihenfolge vor:" >&2
    while IFS= read -r handler; do
      echo "  $handler" >&2
    done <<< "$unmarked"
    missing=1
  fi
}

check_grpc_markers "$tfplugin5_grpc_file"
check_grpc_markers "$tfplugin6_grpc_file"

# Beispielumgebungsdatei ohne Passwort
# Genau eine aktive Zeile GUACAMOLE_PASSWORD= mit leerem Wert ist der Platzhalter.
# Kommentierte Zeilen und exportierte oder ausgefüllte Werte zählen nicht.
placeholder='GUACAMOLE_PASSWORD='
has_line "$env_file" "leerer Passwort-Platzhalter" "$placeholder"
if [[ "$(grep -vE '^[[:space:]]*#' "$env_file" | grep -cE '^[[:space:]]*(export[[:space:]]+)?GUACAMOLE_PASSWORD=.*$' || true)" -ne 1 ]]; then
  echo "Fehlt: genau eine aktive Zeile GUACAMOLE_PASSWORD= mit leerem Wert in $env_file" >&2
  missing=1
fi

# Code-Generierung, nur falls die Dateien vorhanden sind
if [[ -f "$regen_file" ]]; then
  has "$regen_file" "protoc mit Anführungszeichen" 'protoc --go_out=. "$dir"/*.proto'
  has_line "$regen_file" "Paketverzeichnis als Variable" 'pkgdir="$(go list -f '\''{{.Dir}}'\'' "$PKG")"'
  has_line "$regen_file" "Proto-Dateien zeilenweise" 'find "$PKG/internal" -name '\''*.proto'\'' -exec dirname {} \; | sort -u | while IFS= read -r dir; do'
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