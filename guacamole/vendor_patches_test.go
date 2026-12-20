package guacamole

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strings"
	"testing"

	guac "github.com/techBeck03/guacamole-api-client"
)

// readVendorFile reads a file from the repository's vendor directory. Go
// tests run with the package source directory as working directory, so the
// vendor directory is one level up.
func readVendorFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (run scripts/restore-vendored-guacamole-patches.sh if a vendor refresh dropped our patches)", path, err)
	}
	return string(content)
}

// TestVendoredGuacamoleClientPatches guards the local modifications documented
// in the README (see scripts/restore-vendored-guacamole-patches.sh). It fails
// when a `go mod vendor` refresh silently drops them, or when the vendored
// client's error format changes out from under isNotFoundError.
func TestVendoredGuacamoleClientPatches(t *testing.T) {
	clientSrc := readVendorFile(t, "../vendor/github.com/techBeck03/guacamole-api-client/client.go")
	usersSrc := readVendorFile(t, "../vendor/github.com/techBeck03/guacamole-api-client/types/users.go")
	connectionsSrc := readVendorFile(t, "../vendor/github.com/techBeck03/guacamole-api-client/types/connections.go")

	// isNotFoundError matches "status code 404" against the Call error format.
	if !strings.Contains(clientSrc, "failed with status code %d") {
		t.Error("vendored client error format changed; update isNotFoundError and TestIsNotFoundError")
	}
	if strings.Contains(clientSrc, "ioutil.ReadAll") || !strings.Contains(clientSrc, "io.ReadAll(resp.Body)") {
		t.Error("vendored client is missing the io.ReadAll patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if strings.Contains(clientSrc, `log.Printf("%s", err)`) {
		t.Error("vendored client logs raw authentication errors (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if strings.Contains(clientSrc, "InsecureSkipVerify") || strings.Contains(clientSrc, "DisableTLSVerification") {
		t.Error("vendored client can skip TLS certificate verification; re-apply the RootCAs patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(usersSrc, "LastActive int64") {
		t.Error("vendored users type is missing the LastActive int64 patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(connectionsSrc, "xterm-256color") || strings.Contains(connectionsSrc, `"xterm-25color"`) {
		t.Error("vendored connections type is missing the xterm-256color patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
}

// TestVendoredGuacamoleReadmeExamplesMatchConfig keeps the Go examples in the
// vendored client README in step with the patched guac.Config, so a patch that
// removes or renames a field (as RootCAs replaced DisableTLSVerification)
// cannot leave a usage example that silently no longer compiles.
func TestVendoredGuacamoleReadmeExamplesMatchConfig(t *testing.T) {
	readme := readVendorFile(t, "../vendor/github.com/techBeck03/guacamole-api-client/README.md")

	for i, example := range goCodeBlocks(t, readme) {
		file, err := parseGoExample(example)
		if err != nil {
			t.Fatalf("Go example %d in the vendored README does not parse: %v", i+1, err)
		}
		for _, field := range unknownGuacConfigFields(file) {
			t.Errorf("Go example %d in the vendored README sets guac.Config.%s, which does not exist (see scripts/restore-vendored-guacamole-patches.sh)", i+1, field)
		}
	}
}

// goCodeBlocks returns the contents of the ```go fenced code blocks in a
// markdown document.
func goCodeBlocks(t *testing.T, markdown string) []string {
	t.Helper()
	var blocks []string
	for i, block := range strings.Split(markdown, "```go\n")[1:] {
		end := strings.Index(block, "```")
		if end < 0 {
			t.Fatalf("Go example %d in the vendored README is not closed", i+1)
		}
		blocks = append(blocks, block[:end])
	}
	return blocks
}

// unknownGuacConfigFields returns the keys of guac.Config composite literals in
// file that are not exported fields of guac.Config.
func unknownGuacConfigFields(file *ast.File) []string {
	configType := reflect.TypeOf(guac.Config{})
	var unknown []string
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok || !isGuacConfigType(lit.Type) {
			return true
		}
		for _, name := range compositeLiteralKeys(lit) {
			if field, found := configType.FieldByName(name); !found || !field.IsExported() {
				unknown = append(unknown, name)
			}
		}
		return true
	})
	return unknown
}

// compositeLiteralKeys returns the identifier keys of a keyed composite
// literal.
func compositeLiteralKeys(lit *ast.CompositeLit) []string {
	var keys []string
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, ok := kv.Key.(*ast.Ident); ok {
			keys = append(keys, key.Name)
		}
	}
	return keys
}

// parseGoExample parses a README code block that is either a complete Go file
// or a fragment of statements.
func parseGoExample(src string) (*ast.File, error) {
	fset := token.NewFileSet()
	if file, err := parser.ParseFile(fset, "example.go", src, 0); err == nil {
		return file, nil
	}
	return parser.ParseFile(fset, "example.go", "package example\n\nfunc _() {\n"+src+"\n}\n", 0)
}

// isGuacConfigType reports whether expr is guac.Config, the README's import
// alias for the vendored client package.
func isGuacConfigType(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Config" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "guac"
}

// TestVendoredUnixMkerrorsPatch guards the local fixes in the vendored
// golang.org/x/sys/unix mkerrors.sh: the quoted expansions in the error and
// signal table loops, $CC and compiler flags in the cgo -godefs, signal-name
// and _signal.grep preprocessor pipelines, and grep reading _error.out
// directly instead of through a redundant cat (see
// scripts/restore-vendored-guacamole-patches.sh). It fails when a
// `go mod vendor` refresh silently drops them.
func TestVendoredUnixMkerrorsPatch(t *testing.T) {
	mkerrorsSrc := readVendorFile(t, "../vendor/golang.org/x/sys/unix/mkerrors.sh")

	if !strings.Contains(mkerrorsSrc, "\ngrep -vf _error.grep _error.out | grep -vf _signal.grep\n") || strings.Contains(mkerrorsSrc, "cat _error.out | grep -vf _error.grep") {
		t.Error("vendored x/sys mkerrors.sh is missing the direct _error.out read patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}

	if !strings.Contains(mkerrorsSrc, `IFS=$'\n' read -r -d '' -a error_names <<<"$errors"`) || !strings.Contains(mkerrorsSrc, `for i in "${error_names[@]}"`) || strings.Contains(mkerrorsSrc, "for i in $errors\n") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted error table patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(mkerrorsSrc, "for i in \"${error_names[@]}\"\n\tdo\n\t\t"+`printf '\t{%s, "%s" },\n' "$i" "$i"`+"\n") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted error table entry patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(mkerrorsSrc, `IFS=$'\n' read -r -d '' -a signal_names <<<"$signals"`) || strings.Contains(mkerrorsSrc, "for i in $signals\n") || !strings.Contains(mkerrorsSrc, "for i in \"${signal_names[@]}\"\n\tdo\n\t\t"+`printf '\t{%s, "%s" },\n' "$i" "$i"`+"\n") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted signal table patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	signalLoopPatch := "\t" + `IFS=$'\n' read -r -d '' -a signal_names <<<"$signals"` + "\n" +
		"\tfor i in \"${signal_names[@]}\"\n\tdo\n\t\t" + `printf '\t{%s, "%s" },\n' "$i" "$i"` + "\n"
	if !strings.Contains(mkerrorsSrc, signalLoopPatch) || strings.Contains(mkerrorsSrc, "for i in $signals\n") {
		t.Error("vendored x/sys mkerrors.sh is missing the split signal names patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(mkerrorsSrc, `echo "${!indirect} $includes" | "${cc_cmd[@]}" -x c - -E -dM "$@" |`) || strings.Contains(mkerrorsSrc, `echo "${!indirect} $includes" | $CC`) {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted cgo -godefs preprocessor patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(mkerrorsSrc, "signals=$(\n\tread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\n\techo '#include <signal.h>' | \"${cc_cmd[@]}\" -x c - -E -dM \"$@\" |\n") || strings.Contains(mkerrorsSrc, "signals=$(\n\techo '#include <signal.h>' | $CC") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted signal-name preprocessor patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	// cc_cmd from the cgo -godefs pipeline lives in a subshell, so the
	// top-level _signal.grep pipeline must split $CC itself.
	signalGrepPatch := "\nread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\n" +
		`echo '#include <signal.h>' | "${cc_cmd[@]}" -x c - -E -dM "$@" |` + "\n"
	if !strings.Contains(mkerrorsSrc, signalGrepPatch) || strings.Contains(mkerrorsSrc, "\necho '#include <signal.h>' | $CC") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted _signal.grep preprocessor patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
}
