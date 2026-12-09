package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// release serves a GitHub whose newest release is tag, with a build whose
// version command prints says, and counts the downloads.
type release struct {
	tag, says string
	sums      func(archive []byte, name string) string
	downloads atomic.Int32
}

func (r *release) serve(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake build is a shell script")
	}

	name := fmt.Sprintf("pokegosu_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	archive := tarball(t, "#!/bin/sh\necho "+r.says+"\n")
	sums := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), name)
	if r.sums != nil {
		sums = r.sums(archive, name)
	}

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/latest":
			http.Redirect(w, req, server.URL+"/releases/tag/"+r.tag, http.StatusFound)
		case "/download/" + r.tag + "/" + name:
			r.downloads.Add(1)
			w.Write(archive)
		case "/download/" + r.tag + "/checksums.txt":
			w.Write([]byte(sums))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(server.Close)

	old := releases
	releases = server.URL
	t.Cleanup(func() { releases = old })
}

func tarball(t *testing.T, script string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ name, body string }{{"LICENSE", "licence"}, {"pokegosu", script}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// installed is a binary at version current, and where its checks are kept.
func installed(t *testing.T, current string) Options {
	t.Helper()
	dir := t.TempDir()
	executable := filepath.Join(dir, "pokegosu")
	if err := os.WriteFile(executable, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Options{
		Current:    current,
		Executable: executable,
		Checked:    filepath.Join(t.TempDir(), "update.last-check"),
	}
}

func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// leftovers is what is beside the binary other than the binary.
func leftovers(t *testing.T, executable string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(executable))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.Name() != filepath.Base(executable) {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestRunInstallsANewerRelease(t *testing.T) {
	r := &release{tag: "v0.10.0", says: "v0.10.0"}
	r.serve(t)
	opts := installed(t, "v0.9.3")

	to, err := Run(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if to != "v0.10.0" {
		t.Errorf("installed %q, want v0.10.0", to)
	}
	if got := contents(t, opts.Executable); !strings.Contains(got, "echo v0.10.0") {
		t.Errorf("the binary is %q, want the release's build", got)
	}
	if info, err := os.Stat(opts.Executable); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("the binary's mode is %v (%v), want 0755", info.Mode(), err)
	}
	if left := leftovers(t, opts.Executable); len(left) > 0 {
		t.Errorf("left %v beside the binary", left)
	}
	if _, err := os.Stat(opts.Checked); err != nil {
		t.Errorf("the check was not recorded: %v", err)
	}
}

func TestRunLeavesTheNewestAlone(t *testing.T) {
	for _, current := range []string{"v0.10.0", "v0.11.0"} {
		t.Run(current, func(t *testing.T) {
			r := &release{tag: "v0.10.0", says: "v0.10.0"}
			r.serve(t)
			opts := installed(t, current)

			to, err := Run(context.Background(), opts)
			if err != nil || to != "" {
				t.Errorf("Run = %q, %v; want nothing done", to, err)
			}
			if r.downloads.Load() != 0 {
				t.Error("downloaded a release that is not newer")
			}
		})
	}
}

func TestRunLeavesBuildsThatAreNotReleases(t *testing.T) {
	for _, current := range []string{"dev", "v0.9.0-3-gabc1234", "v0.9.0-dirty", "0.9.0"} {
		t.Run(current, func(t *testing.T) {
			r := &release{tag: "v0.10.0", says: "v0.10.0"}
			r.serve(t)
			opts := installed(t, current)

			if to, err := Run(context.Background(), opts); err != nil || to != "" {
				t.Errorf("Run = %q, %v; want nothing done", to, err)
			}
			if contents(t, opts.Executable) != "old" {
				t.Error("replaced a build that is not a release")
			}
		})
	}
}

func TestRunChecksAtMostEveryHour(t *testing.T) {
	r := &release{tag: "v0.10.0", says: "v0.10.0"}
	r.serve(t)
	opts := installed(t, "v0.9.0")
	touch(opts.Checked)
	recent := time.Now().Add(-Every + time.Minute)
	if err := os.Chtimes(opts.Checked, recent, recent); err != nil {
		t.Fatal(err)
	}

	if to, err := Run(context.Background(), opts); err != nil || to != "" {
		t.Errorf("Run = %q, %v; want no check within the hour", to, err)
	}

	past := time.Now().Add(-Every - time.Minute)
	if err := os.Chtimes(opts.Checked, past, past); err != nil {
		t.Fatal(err)
	}
	if to, err := Run(context.Background(), opts); err != nil || to != "v0.10.0" {
		t.Errorf("Run = %q, %v; want v0.10.0 once the hour is up", to, err)
	}
}

func TestRunRefusesABuildThatDoesNotMatchItsChecksum(t *testing.T) {
	r := &release{tag: "v0.10.0", says: "v0.10.0", sums: func(archive []byte, name string) string {
		return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("something else")), name)
	}}
	r.serve(t)
	opts := installed(t, "v0.9.0")

	to, err := Run(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Errorf("Run = %q, %v; want a checksum mismatch", to, err)
	}
	if contents(t, opts.Executable) != "old" {
		t.Error("replaced the binary with a build that failed its checksum")
	}
}

func TestRunRefusesABuildMissingFromTheChecksums(t *testing.T) {
	r := &release{tag: "v0.10.0", says: "v0.10.0", sums: func([]byte, string) string {
		return "0000  pokegosu_plan9_mips.tar.gz\n"
	}}
	r.serve(t)
	opts := installed(t, "v0.9.0")

	if _, err := Run(context.Background(), opts); err == nil || !strings.Contains(err.Error(), "do not list") {
		t.Errorf("Run err = %v; want the checksums not listing the build", err)
	}
	if contents(t, opts.Executable) != "old" {
		t.Error("replaced the binary with a build nobody vouched for")
	}
}

func TestRunRefusesABuildOfAnotherVersion(t *testing.T) {
	r := &release{tag: "v0.10.0", says: "v0.9.0"}
	r.serve(t)
	opts := installed(t, "v0.9.0")

	if _, err := Run(context.Background(), opts); err == nil || !strings.Contains(err.Error(), `says it is "v0.9.0"`) {
		t.Errorf("Run err = %v; want the build's version questioned", err)
	}
	if contents(t, opts.Executable) != "old" {
		t.Error("put a build in place that is not the release")
	}
	if left := leftovers(t, opts.Executable); len(left) > 0 {
		t.Errorf("left %v beside the binary", left)
	}
}

func TestRunSaysNothingWhenGitHubCannotBeReached(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	old := releases
	releases = server.URL
	t.Cleanup(func() { releases = old })
	opts := installed(t, "v0.9.0")

	if to, err := Run(context.Background(), opts); err != nil || to != "" {
		t.Errorf("Run = %q, %v; want nothing said", to, err)
	}
}

func TestAutoIsOffWhenDisabled(t *testing.T) {
	r := &release{tag: "v0.10.0", says: "v0.10.0"}
	r.serve(t)
	t.Setenv("POKEGOSU_CONFIG_HOME", t.TempDir())
	t.Setenv(Disable, "1")

	if to, _, err := Auto(context.Background(), "v0.9.0"); err != nil || to != "" {
		t.Errorf("Auto = %q, %v; want nothing done", to, err)
	}
	if r.downloads.Load() != 0 {
		t.Error("downloaded a release with updating turned off")
	}
}

func TestParse(t *testing.T) {
	for tag, want := range map[string][3]int{"v0.9.0": {0, 9, 0}, "v0.10.0": {0, 10, 0}, "v12.0.3": {12, 0, 3}} {
		if got, ok := parse(tag); !ok || got != want {
			t.Errorf("parse(%q) = %v, %v; want %v", tag, got, ok, want)
		}
	}
	for _, tag := range []string{"", "dev", "v1.2", "v1.2.3-rc.1", "1.2.3", "v1.2.3\n"} {
		if _, ok := parse(tag); ok {
			t.Errorf("parse(%q) took it for a release", tag)
		}
	}
}
