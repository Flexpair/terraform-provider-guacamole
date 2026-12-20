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
		t.Fatalf("read %s: %v (see docs/vendor-patches.md if a vendor refresh dropped our patches)", path, err)
	}
	return string(content)
}

// TestVendoredGuacamoleClientPatches guards the local modifications documented
// in docs/vendor-patches.md. It fails when a `go mod vendor` refresh silently
// drops them, or when the vendored client's error format changes out from under
// isNotFoundError.
func TestVendoredGuacamoleClientPatches(t *testing.T) {
	clientSrc := readVendorFile(t, "../vendor/github.com/techBeck03/guacamole-api-client/client.go")
	usersSrc := readVendorFile(t, "../vendor/github.com/techBeck03/guacamole-api-client/types/users.go")
	connectionsSrc := readVendorFile(t, "../vendor/github.com/techBeck03/guacamole-api-client/types/connections.go")

	// isNotFoundError matches "status code 404" against the Call error format.
	if !strings.Contains(clientSrc, "failed with status code %d") {
		t.Error("vendored client error format changed; update isNotFoundError and TestIsNotFoundError")
	}
	if strings.Contains(clientSrc, "ioutil.ReadAll") || !strings.Contains(clientSrc, "io.ReadAll(resp.Body)") {
		t.Error("vendored client is missing the io.ReadAll patch (see docs/vendor-patches.md)")
	}
	if strings.Contains(clientSrc, `log.Printf("%s", err)`) {
		t.Error("vendored client logs raw authentication errors (see docs/vendor-patches.md)")
	}
	if !strings.Contains(usersSrc, "LastActive int64") {
		t.Error("vendored users type is missing the LastActive int64 patch (see docs/vendor-patches.md)")
	}
	if !strings.Contains(connectionsSrc, "xterm-256color") || strings.Contains(connectionsSrc, `"xterm-25color"`) {
		t.Error("vendored connections type is missing the xterm-256color patch (see docs/vendor-patches.md)")
	}
}

// TestVendoredUnixMkerrorsPatch guards the quoted expansions in the vendored
// golang.org/x/sys/unix mkerrors.sh: the error and signal table loops, the
// printf calls for both tables, and the cgo -godefs preprocessor pipeline
// (see docs/vendor-patches.md). It fails when a `go mod vendor` refresh
// silently drops them.
func TestVendoredUnixMkerrorsPatch(t *testing.T) {
	mkerrorsSrc := readVendorFile(t, "../vendor/golang.org/x/sys/unix/mkerrors.sh")

	if !strings.Contains(mkerrorsSrc, `IFS=$'\n' read -r -d '' -a error_names <<<"$errors"`) || !strings.Contains(mkerrorsSrc, `for i in "${error_names[@]}"`) || strings.Contains(mkerrorsSrc, "for i in $errors\n") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted error table patch (see docs/vendor-patches.md)")
	}
	printfFormat := `{%s, "%s" },`
	printfArgs := `"$i" "$i"`
	printfCount := 0
	for _, line := range strings.Split(mkerrorsSrc, string(byte(10))) {
		if strings.Contains(line, printfFormat) && strings.Contains(line, printfArgs) {
			printfCount++
		}
	}
	if printfCount != 2 {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted printf patch for the error and signal tables (see docs/vendor-patches.md)")
	}
	signalLoopPatch := "\t" + `IFS=$'\n' read -r -d '' -a signal_names <<<"$signals"` + "\n" +
		"\tfor i in \"${signal_names[@]}\"\n\tdo\n\t\t" + `printf '\t{%s, "%s" },\n' "$i" "$i"` + "\n"
	if !strings.Contains(mkerrorsSrc, signalLoopPatch) || strings.Contains(mkerrorsSrc, "for i in $signals\n") {
		t.Error("vendored x/sys mkerrors.sh is missing the split signal names patch (see scripts/restore-vendored-guacamole-patches.sh)")
	}
	if !strings.Contains(mkerrorsSrc, `echo "${!indirect} $includes" | "${cc_cmd[@]}" -x c - -E -dM "$@" |`) || strings.Contains(mkerrorsSrc, `echo "${!indirect} $includes" | $CC`) {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted cgo -godefs preprocessor patch (see docs/vendor-patches.md)")
	}

	if !strings.Contains(mkerrorsSrc, `	echo '#include <errno.h>' | "${cc_cmd[@]}" -x c - -E -dM "$@" |`) {
		t.Error("vendored x/sys mkerrors.sh is missing the split-CC errno-name scan patch (see docs/vendor-patches.md)")
	}
	if !strings.Contains(mkerrorsSrc, `	echo '#include <signal.h>' | "${cc_cmd[@]}" -x c - -E -dM "$@" |`) {
		t.Error("vendored x/sys mkerrors.sh is missing the split-CC signal-name scan patch (see docs/vendor-patches.md)")
	}
	if !strings.Contains(mkerrorsSrc, "echo '#include <errno.h>' | \"${cc_cmd[@]}\" -x c - -E -dM \"$@\" |") || strings.Contains(mkerrorsSrc, "echo '#include <errno.h>' | $CC") {
		t.Error("vendored x/sys mkerrors.sh is missing the quoted _error.grep preprocessor patch (see docs/vendor-patches.md)")
	}
}
