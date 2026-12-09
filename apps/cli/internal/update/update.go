// Package update keeps the pokegosu binary at the newest release by itself.
//
// pokegosu mostly runs from a coding agent's hooks, in the background, on
// machines nobody comes back to just to run the installer again: a container,
// a server, a laptop. So the binary updates itself when it runs, the way
// install-cli.sh would: it asks GitHub which release is the newest, downloads
// the build for this machine, checks it against the release's checksums, and
// moves it over itself.
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pokegosu-com/pokegosu/apps/cli/internal/config"
)

// Disable is the environment variable that turns updating off, for a machine
// kept at one release, such as one installed with POKEGOSU_VERSION.
const Disable = "POKEGOSU_NO_AUTO_UPDATE"

// Every is how long a check waits after the last one. The hooks run pokegosu
// at every turn of a session, and asking GitHub that often would only ask the
// same question again.
const Every = time.Hour

// timeout bounds a whole update: the check, the download and the swap. Some
// hooks wait on pokegosu, such as Claude Code's SessionEnd, which gives the
// sync after it 30 seconds in all.
const timeout = 20 * time.Second

// limit is the most a download may be. A release's build is a few megabytes;
// this only stops a response that never ends.
const limit = 128 << 20

// releases is where the releases are; tests serve their own.
var releases = "https://github.com/pokegosu-com/pokegosu/releases"

// Options says which binary to update, and where the last check is kept.
type Options struct {
	// Current is the version of the build that is running.
	Current string

	// Executable is the binary to replace.
	Executable string

	// Checked is a file whose modification time is when the last check
	// started.
	Checked string
}

// Auto updates the binary this process runs from, as Run does, unless
// Disable is set. It returns the version it installed, or "" when it left
// the binary alone, and the binary's path.
func Auto(ctx context.Context, current string) (string, string, error) {
	if os.Getenv(Disable) != "" {
		return "", "", nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", "", nil
	}
	// A symlink on the PATH points at the binary that is replaced; the link
	// itself is left as it is.
	if resolved, err := filepath.EvalSymlinks(executable); err == nil {
		executable = resolved
	}
	settings, err := config.Path()
	if err != nil {
		return "", "", nil
	}
	to, err := Run(ctx, Options{
		Current:    current,
		Executable: executable,
		Checked:    filepath.Join(filepath.Dir(settings), "update.last-check"),
	})
	return to, executable, err
}

// Run replaces the binary with the newest release when that is newer than
// Current, and returns the version it installed, or "" when it left the
// binary alone.
//
// Until a newer release is known, nothing that goes wrong is reported: the
// machine may be offline, nobody could do anything about it, and the next
// check tries again. Once one is known, a failure keeps this machine behind,
// so it is.
func Run(ctx context.Context, opts Options) (string, error) {
	// A build from source says dev, and one built past a tag says how far
	// past; neither is a release to replace with one.
	current, ok := parse(opts.Current)
	if !ok {
		return "", nil
	}
	if info, err := os.Stat(opts.Checked); err == nil && time.Since(info.ModTime()) < Every {
		return "", nil
	}
	// Recorded before checking, so that a check that fails waits as long as
	// one that worked, and a pokegosu starting meanwhile does not check too.
	touch(opts.Checked)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tag, err := latest(ctx)
	if err != nil {
		return "", nil
	}
	newest, ok := parse(tag)
	if !ok || slices.Compare(newest[:], current[:]) <= 0 {
		return "", nil
	}

	if err := install(ctx, opts.Executable, tag); err != nil {
		return "", fmt.Errorf("could not update to %s: %w (%s=1 turns updating off)", tag, err, Disable)
	}
	return tag, nil
}

// Restart runs executable in place of this process, with the same arguments
// and environment, so the command that updated runs as the new release.
func Restart(executable string) error {
	return syscall.Exec(executable, os.Args, os.Environ())
}

var version = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// parse reads a release tag such as v0.17.0 into numbers, so that v0.10.0
// comes after v0.9.0.
func parse(tag string) ([3]int, bool) {
	var v [3]int
	m := version.FindStringSubmatch(tag)
	if m == nil {
		return v, false
	}
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func touch(path string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		return
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
}

// latest is the newest release's tag, from where releases/latest redirects,
// as install-cli.sh finds it. The API would say the same but limits calls
// without a token.
func latest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, releases+"/latest", nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()

	_, tag, ok := strings.Cut(resp.Header.Get("Location"), "/releases/tag/")
	if !ok || tag == "" {
		return "", fmt.Errorf("releases/latest answered %s with no release", resp.Status)
	}
	return tag, nil
}

// install downloads the release tagged tag for this machine, checks it, and
// moves it over executable.
func install(ctx context.Context, executable, tag string) error {
	// Downloaded by tag rather than from releases/latest, so the build and
	// its checksums come from the same release even if a new one lands
	// meanwhile.
	name := fmt.Sprintf("pokegosu_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	base := releases + "/download/" + tag + "/"

	archive, err := download(ctx, base+name)
	if err != nil {
		return err
	}
	sums, err := download(ctx, base+"checksums.txt")
	if err != nil {
		return err
	}
	if err := verify(archive, sums, name); err != nil {
		return err
	}
	binary, err := extract(archive)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	// Written beside the binary and moved over it, rather than written over
	// it, so a pokegosu that is running, such as a sync, keeps the file it
	// started with, and an update cut short leaves the old one whole.
	temp, err := os.CreateTemp(filepath.Dir(executable), ".pokegosu-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(binary); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temp.Name(), 0o755); err != nil {
		return err
	}

	// The next pokegosu runs whatever is put in place, so a build that will
	// not run here, or that is not the release it was downloaded as, is not.
	out, err := exec.CommandContext(ctx, temp.Name(), "version").Output()
	if err != nil {
		return fmt.Errorf("the new build will not run here: %w", err)
	}
	if got := strings.TrimSpace(string(out)); got != tag {
		return fmt.Errorf("the build released as %s says it is %q", tag, got)
	}
	return os.Rename(temp.Name(), executable)
}

func download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", url, err)
	}
	if len(data) > limit {
		return nil, fmt.Errorf("downloading %s: larger than %d bytes", url, limit)
	}
	return data, nil
}

// verify checks archive against its line in sums, which sha256sum wrote.
func verify(archive, sums []byte, name string) error {
	got := sha256.Sum256(archive)
	for line := range strings.Lines(string(sums)) {
		fields := strings.Fields(line)
		// sha256sum marks a file it read as binary with a *.
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			want, err := hex.DecodeString(fields[0])
			if err != nil || !bytes.Equal(want, got[:]) {
				return fmt.Errorf("%s does not match the release's checksums", name)
			}
			return nil
		}
	}
	return fmt.Errorf("the release's checksums do not list %s", name)
}

// extract returns the pokegosu inside a release's archive.
func extract(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("no pokegosu inside")
		}
		if err != nil {
			return nil, err
		}
		if header.Name == "pokegosu" && header.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(tr, limit))
		}
	}
}
