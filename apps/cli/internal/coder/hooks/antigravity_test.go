package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// antigravityHome points the home directory and pokegosu's settings at a
// temporary directory, and returns Antigravity's hooks file.
func antigravityHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", filepath.Join(dir, "home"))
	t.Setenv("POKEGOSU_CONFIG_HOME", filepath.Join(dir, "pokegosu"))
	return filepath.Join(dir, "home", ".gemini", "config", "hooks.json")
}

func TestAntigravityInstallBesideOtherHooks(t *testing.T) {
	path := antigravityHome(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	other := `{
  "my-linter": {
    "PostToolUse": [
      {
        "matcher": "run_command",
        "hooks": [
          {
            "type": "command",
            "command": "./lint.sh"
          }
        ]
      }
    ]
  }
}
`
	if err := os.WriteFile(path, []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := antigravity.Install(binary); err != nil {
		t.Fatal(err)
	}
	log, _ := antigravity.LogPath()
	want := strings.TrimSuffix(other, "}\n") + `,
  "pokegosu": {
    "enabled": true,
    "SessionStart": [
      {
        "type": "command",
        "command": "/home/someone/.local/bin/pokegosu coder sync --jsonl --no-fail >> LOG 2>/dev/null </dev/null &",
        "timeout": 10
      }
    ],
    "Stop": [
      {
        "type": "command",
        "command": "/home/someone/.local/bin/pokegosu coder sync --jsonl --no-fail --min-interval 15m >> LOG 2>/dev/null </dev/null &",
        "timeout": 10
      }
    ]
  }
}
`
	want = strings.Replace(want, "  }\n,", "  },", 1)
	want = strings.ReplaceAll(want, "LOG", log)
	if got := read(t, path); got != want {
		t.Errorf("hooks:\n%s\nwant:\n%s", got, want)
	}

	found, err := antigravity.Commands()
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || Executable(found["Stop"]) != binary {
		t.Errorf("commands %v", found)
	}

	// Installing again replaces the entry instead of adding a second.
	if _, err := antigravity.Install("/opt/pokegosu"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); strings.Count(got, `"pokegosu"`) != 1 || !strings.Contains(got, "/opt/pokegosu coder sync") {
		t.Errorf("after a second install:\n%s", got)
	}

	if _, err := antigravity.Uninstall(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, path); got != other {
		t.Errorf("after uninstall:\n%s\nwant:\n%s", got, other)
	}
	if installed, err := antigravity.Installed(); err != nil || installed {
		t.Errorf("installed = %v, %v after uninstall", installed, err)
	}
}

func TestAntigravityPresent(t *testing.T) {
	antigravityHome(t)
	if antigravity.Present() {
		t.Error("present with no Antigravity directory")
	}
	home, _ := os.UserHomeDir()
	if err := os.MkdirAll(filepath.Join(home, ".gemini", "antigravity-cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	if !antigravity.Present() {
		t.Error("not present with agy's directory there")
	}
}
