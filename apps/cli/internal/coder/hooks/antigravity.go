package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// antigravity keeps sync in Antigravity's user hooks, ~/.gemini/config/hooks.json,
// which the app, agy and the IDE all read. That file is not shaped like
// Claude Code's: each top-level key is a named hook of its own, holding its
// events, and an event with no tool to match lists its commands directly.
// So this program owns one name there, pokegosu, and writes or removes it
// whole, leaving the others as they were.
//
// Antigravity has no event for a session closing. SessionStart stands in
// for it, sending what the last session left unsent, and Stop, after every
// turn, keeps an open session reporting every fifteen minutes or so.
//
// Both start the sync in the background of their own shell and return at
// once, as Codex's SessionEnd does: Antigravity waits for a hook before it
// carries on, and has no way to run one in the background itself. Nothing is
// printed, since Antigravity reads a hook's output as instructions.
var antigravity = antigravityAgent{}

type antigravityAgent struct{}

// antigravityName is the hook's name in the file.
const antigravityName = "pokegosu"

func (antigravityAgent) ID() string { return "antigravity" }

func (antigravityAgent) Name() string { return "Antigravity" }

func (antigravityAgent) Events() []string { return []string{"SessionStart", "Stop"} }

func (antigravityAgent) AfterInstall() string { return "" }

// SettingsPath implements Agent.
func (antigravityAgent) SettingsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating the home directory: %w", err)
	}
	return filepath.Join(home, ".gemini", "config", "hooks.json"), nil
}

// LogPath implements Agent.
func (a antigravityAgent) LogPath() (string, error) {
	return settingsAgent{id: a.ID()}.LogPath()
}

// Present says whether any of Antigravity's products has run here.
func (antigravityAgent) Present() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	for _, dir := range []string{"antigravity", "antigravity-cli", "antigravity-ide"} {
		if info, err := os.Stat(filepath.Join(home, ".gemini", dir)); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func antigravityHook(event, executable, log string) hook {
	return hook{Type: "command", Command: syncCommand(event, executable, log) + " 2>/dev/null </dev/null &", Timeout: 10}
}

// Commands implements Agent.
func (a antigravityAgent) Commands() (map[string]string, error) {
	entry, err := a.entry()
	if err != nil || entry == nil {
		return nil, err
	}
	found := map[string]string{}
	for _, event := range a.Events() {
		raw := entry.get(event)
		if raw == nil {
			continue
		}
		var hooks []hook
		if err := json.Unmarshal(raw, &hooks); err != nil {
			return nil, fmt.Errorf("the %q hook's %s is not in the shape Antigravity documents: %w", antigravityName, event, err)
		}
		for _, h := range hooks {
			if (settingsAgent{id: a.ID()}).ours(h.Command) {
				found[event] = h.Command
			}
		}
	}
	return found, nil
}

// Installed implements Agent.
func (a antigravityAgent) Installed() (bool, error) {
	found, err := a.Commands()
	return len(found) > 0, err
}

// Install implements Agent. A pokegosu entry already there is replaced where
// it stands.
func (a antigravityAgent) Install(executable string) (string, error) {
	log, err := a.LogPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(log), 0o700); err != nil {
		return "", fmt.Errorf("creating %s: %w", filepath.Dir(log), err)
	}
	entry := object{}
	entry.set("enabled", mustJSON(true))
	for _, event := range a.Events() {
		encoded, err := marshal([]hook{antigravityHook(event, executable, log)})
		if err != nil {
			return "", err
		}
		entry.set(event, encoded)
	}
	encoded, err := marshal(entry)
	if err != nil {
		return "", err
	}
	return a.edit(func(file *object) { file.set(antigravityName, encoded) })
}

// Uninstall implements Agent.
func (a antigravityAgent) Uninstall() (string, error) {
	return a.edit(func(file *object) { file.remove(antigravityName) })
}

func (a antigravityAgent) edit(change func(*object)) (string, error) {
	path, err := a.SettingsPath()
	if err != nil {
		return "", err
	}
	file, err := readSettings(path)
	if err != nil {
		return "", err
	}
	change(&file)
	return path, writeSettings(path, file)
}

// entry is the pokegosu hook in the file, or nil when there is none.
func (a antigravityAgent) entry() (object, error) {
	path, err := a.SettingsPath()
	if err != nil {
		return nil, err
	}
	file, err := readSettings(path)
	if err != nil {
		return nil, err
	}
	raw := file.get(antigravityName)
	if raw == nil {
		return nil, nil
	}
	var entry object
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, fmt.Errorf("the %q hook in %s is not an object: %w", antigravityName, path, err)
	}
	return entry, nil
}
