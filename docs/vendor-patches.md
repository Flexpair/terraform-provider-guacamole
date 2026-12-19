# Korrekturen im gebündelten Code

Der Provider bringt einen Ordner `vendor/` mit, in dem der Code von fremden
Bibliotheken liegt. Diese Bibliotheken werden nicht mehr weiterentwickelt. Einige
Stellen in diesem Code waren fehlerhaft oder passten nicht zu unserem Anwendungsfall.
Diese Stellen sind einmalig korrigiert und liegen jetzt in `vendor/` fest.

Wichtig: `vendor/` ist keine echte Kopie der Originalbibliothek, sondern die
Originalbibliothek plus diese Korrekturen. Wenn `vendor/` neu erzeugt wird
(bei einem Update der Bibliotheken), sind die Korrekturen weg.

## Was geprüft wird

`scripts/check-vendor-patches.sh` prüft, ob alle Korrekturen noch vorhanden sind.
Das Skript verändert nichts. Läuft es fehlschlagend, ist eine Korrektur verloren
gegangen – meist weil `vendor/` neu erzeugt wurde.

## Die Korrekturen

### guacamole-API-Client (`vendor/github.com/techBeck03/guacamole-api-client`)

- `client.go`: `io/ioutil` durch `io` ersetzt, `ioutil.ReadAll` durch `io.ReadAll`.
  `ioutil` ist in neueren Go-Versionen veraltet.
- `client.go`: ein zusätzliches Loggen im Fehlerpfad entfernt.
- `types/users.go`: Feld `LastActive` von `int` auf `int64`. Die IDs aus der API
  können 64-Bit-Werte haben, mit `int` würden große Werte abgeschnitten.
- `types/connections.go`: `xterm-25color` durch `xterm-256color`. Terminals mit
  256 Farben werden sonst nicht richtig angegeben.
- `.env_example`: das Feld `GUACAMOLE_PASSWORD` bleibt leer, damit kein Passwort
  in die Beispieldatei rutscht.

### x/sys (`vendor/golang.org/x/sys/unix`)

Diese Dateien sind Skripte, mit denen andere Teile des Codes erzeugt werden.
Sie laufen normalerweise nicht beim Bauen, nur wenn jemand Code erzeugt.

- `mkerrors.sh`: die Liste der Fehlernamen wird zeilenweise statt wortweise gelesen,
  und der Compiler wird mit vollem Pfad aufgerufen. Sonst kann eine Fehlernamen
  in Verdacht geraten, mehrere Namen zu sein.
- `mkerrors.sh`: in der Fehler- und in der Signal-Tabelle steht `printf '\t{%s, "%s" },\n' "$i" "$i"`
  statt `echo -E ...` mit unquoted `$i`. Die Namen werden als Argumente übergeben,
  damit Leerzeichen sie nicht auseinanderreißen.
- `mkall.sh`: Docker-Aufruf mit Build-Tag, `rm "_$i"` mit Anführungszeichen
  (Sonst könnte ein Dateiname mit Leerzeichen falsch zusammengesetzt werden) und
  die `zsyscall`-Dateinamen ohne unbemerkte Trennung von Variablen.

### Terraform-Plugin-Go (gRPC-Generierungsdateien)

In den Dateien `tfprotov5/.../tfplugin5_grpc.pb.go` und
`tfprotov6/.../tfplugin6_grpc.pb.go` steht vor jeder Handler-Funktion mit der
gRPC-Signatur `(srv, ctx, dec, interceptor)` ein Kommentarblock. Der erste
Satz erklärt die von gRPC vorgegebene Parameterreihenfolge
`(srv, ctx, dec, interceptor)`. Direkt über der Funktionsdefinition muss
unmittelbar die folgende exakte Zeile stehen, ohne andere Zeile dazwischen:

    // no-dd-sa:go-best-practices/context-first-argument

Diese Direktive unterdrückt den Sicherheits-Check, der sonst einen Fehler
meldet, obwohl der Code korrekt ist. Das sind reine Kommentare, keine
Verhaltensänderung. Wenn der Sicherheits-Check so eingestellt wird, dass er
diesen Fall nicht mehr meldet, können die Kommentare weg.

### Weitere Code-Erzeugung, nur falls die Dateien vorhanden sind

- `vendor/google.golang.org/appengine/internal/regen.sh`: Aufruf von `protoc` mit
  Anführungszeichen, Paketverzeichnis als Variable, Proto-Dateien zeilenweise und
  Bearbeitung generierter Dateien mit `find -exec`.
- `vendor/github.com/hashicorp/hcl/v2/hclsyntax/unicode2ragel.rb`: das Ende des
  UCS-4-Bereichs wird per Variableninsertion gebildet statt per Textverkettung.

## Wenn der Check rot ist

1. Grund finden: Meist wurde `vendor/` neu erzeugt (`go mod vendor`) oder eine
   Bibliothek wurde aktualisiert.
2. Die betroffene Datei an dieser Liste vergleichen und die dort beschriebene
   Änderung erneut einetragen.
3. `scripts/check-vendor-patches.sh` laufen lassen – er muss grün sein.
4. Änderung committen und pushen.

Es gibt kein Skript mehr, das die Korrekturen automatisch wieder einfügt. Bewusst:
Ein automatisches Einfügen verdeckt, dass eine Bibliothek sich geändert hat. Der
Check macht den Verlust sichtbar, und die Änderung wird bewusst nachgetragen.