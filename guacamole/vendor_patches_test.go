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

// mkerrorsPatch describes one local fix in the vendored x/sys mkerrors.sh:
// every want snippet must be present, and no reject snippet (the unpatched
// form) may remain.
type mkerrorsPatch struct {
	name   string
	want   []string
	reject []string
}

// TestVendoredUnixMkerrorsPatch guards the local fixes in the vendored
// golang.org/x/sys/unix mkerrors.sh: the quoted expansions in the error and
// signal table loops, $CC and compiler flags in the cgo -godefs, errno-name,
// signal-name, _error.grep and _signal.grep preprocessor pipelines, and grep
// reading _error.out directly instead of through a redundant cat (see
// scripts/restore-vendored-guacamole-patches.sh). It fails when a
// `go mod vendor` refresh silently drops them.
func TestVendoredUnixMkerrorsPatch(t *testing.T) {
	mkerrorsSrc := readVendorFile(t, "../vendor/golang.org/x/sys/unix/mkerrors.sh")

	// The error and signal table loops print each entry with a fixed format
	// string and quoted arguments.
	const tableEntry = `printf '\t{%s, "%s" },\n' "$i" "$i"`

	patches := []mkerrorsPatch{
		{
			name:   "direct _error.out read",
			want:   []string{"\ngrep -vf _error.grep _error.out | grep -vf _signal.grep\n"},
			reject: []string{"cat _error.out | grep -vf _error.grep"},
		},
		{
			name: "quoted error table",
			want: []string{
				`IFS=$'\n' read -r -d '' -a error_names <<<"$errors"`,
				`for i in "${error_names[@]}"`,
			},
			reject: []string{"for i in $errors\n"},
		},
		{
			name: "quoted error table entry",
			want: []string{"for i in \"${error_names[@]}\"\n\tdo\n\t\t" + tableEntry + "\n"},
		},
		{
			name: "quoted signal table",
			want: []string{
				`IFS=$'\n' read -r -d '' -a signal_names <<<"$signals"`,
				"for i in \"${signal_names[@]}\"\n\tdo\n\t\t" + tableEntry + "\n",
			},
			reject: []string{"for i in $signals\n"},
		},
		{
			name: "split signal names",
			want: []string{"\t" + `IFS=$'\n' read -r -d '' -a signal_names <<<"$signals"` + "\n" +
				"\tfor i in \"${signal_names[@]}\"\n\tdo\n\t\t" + tableEntry + "\n"},
			reject: []string{"for i in $signals\n"},
		},
		{
			name:   "quoted cgo -godefs preprocessor",
			want:   []string{`echo "${!indirect} $includes" | "${cc_cmd[@]}" -x c - -E -dM "$@" |`},
			reject: []string{`echo "${!indirect} $includes" | $CC`},
		},
		{
			// The errno-name scan must split CC into words too: a quoted
			// "$CC" makes a multi-word CC (e.g. "ccache gcc") an unknown
			// command, and the failed scan silently empties the generated
			// error table.
			name:   "split-CC errno-name scan",
			want:   []string{"\nerrors=$(\n\tread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\n\techo '#include <errno.h>' | \"${cc_cmd[@]}\" -x c - -E -dM \"$@\" |\n"},
			reject: []string{`| "$CC" -x c`},
		},
		{
			// The top-level _error.grep pipeline runs outside the cgo -godefs
			// subshell, so it needs its own cc_cmd split directly before it.
			name:   "quoted _error.grep preprocessor",
			want:   []string{"\nread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\necho '#include <errno.h>' | \"${cc_cmd[@]}\" -x c - -E -dM \"$@\" |\n"},
			reject: []string{"\necho '#include <errno.h>' | $CC"},
		},
		{
			name:   "quoted signal-name preprocessor",
			want:   []string{"signals=$(\n\tread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\n\techo '#include <signal.h>' | \"${cc_cmd[@]}\" -x c - -E -dM \"$@\" |\n"},
			reject: []string{"signals=$(\n\techo '#include <signal.h>' | $CC"},
		},
		{
			// cc_cmd from the cgo -godefs pipeline lives in a subshell, so the
			// top-level _signal.grep pipeline must split $CC itself.
			name: "quoted _signal.grep preprocessor",
			want: []string{"\nread -r -a cc_cmd <<<\"$CC\" # split into words without glob expansion\n" +
				`echo '#include <signal.h>' | "${cc_cmd[@]}" -x c - -E -dM "$@" |` + "\n"},
			reject: []string{"\necho '#include <signal.h>' | $CC"},
		},
	}

	for _, p := range patches {
		t.Run(p.name, func(t *testing.T) {
			if !containsAll(mkerrorsSrc, p.want) || containsAny(mkerrorsSrc, p.reject) {
				t.Errorf("vendored x/sys mkerrors.sh is missing the %s patch (see scripts/restore-vendored-guacamole-patches.sh)", p.name)
			}
		})
	}
}

// containsAll reports whether s contains every substring in subs.
func containsAll(s string, subs []string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

// containsAny reports whether s contains at least one substring in subs.
func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
