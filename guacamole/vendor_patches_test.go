package guacamole

import (
	"os"
	"strings"
	"testing"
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
	if !strings.Contains(usersSrc, "LastActive int64") {
		t.Error("vendored users type is missing the LastActive int64 patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(connectionsSrc, "xterm-256color") || strings.Contains(connectionsSrc, `"xterm-25color"`) {
		t.Error("vendored connections type is missing the xterm-256color patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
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
	if !strings.Contains(mkerrorsSrc, `printf '\t{%s, "%s" },\n' "$i" "$i"`) || strings.Contains(mkerrorsSrc, "for i in $signals\n\tdo\n\t\techo") {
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
	// The errno-name scan must split CC into words too: a quoted "$CC" makes
	// a multi-word CC (e.g. "ccache gcc") an unknown command, and the failed
	// scan silently empties the generated error table.
	if !strings.Contains(mkerrorsSrc, "\nerrors=$(\n\tread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\n\techo '#include <errno.h>' | \"${cc_cmd[@]}\" -x c - -E -dM \"$@\" |\n") || strings.Contains(mkerrorsSrc, `| "$CC" -x c`) {
		t.Error("vendored x/sys mkerrors.sh is missing the split-CC errno-name scan patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	// The top-level _error.grep pipeline runs outside the cgo -godefs
	// subshell, so it needs its own cc_cmd split directly before it.
	if !strings.Contains(mkerrorsSrc, "\nread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\necho '#include <errno.h>' | \"${cc_cmd[@]}\" -x c - -E -dM \"$@\" |\n") || strings.Contains(mkerrorsSrc, "\necho '#include <errno.h>' | $CC") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted _error.grep preprocessor patch (see scripts/restore-vendored-guacamole-patches.sh)")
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
