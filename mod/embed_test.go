package mod

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// What is written is what lies in the repository, but for the two places that
// name the minka to run: a mod that drifted from its tests here would be
// tested by nothing.
func TestTheFilesAreTheOnesInTheRepositoryRunningTheMinkaNamed(t *testing.T) {
	files, err := Files("/opt/homebrew/bin/minka")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		".claude-plugin/marketplace.json",
		"minka-heartbeat/.claude-plugin/plugin.json",
		"minka-heartbeat/hooks/hooks.json",
		"minka-heartbeat/hooks/register.js",
	}
	if len(files) != len(want) {
		t.Fatalf("%d files, want %v", len(files), want)
	}
	for _, name := range want {
		inTheRepository, err := os.ReadFile(filepath.Join("marketplace", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if name == "minka-heartbeat/hooks/register.js" {
			inTheRepository = bytes.Replace(inTheRepository, programLine, []byte("const minka = \"/opt/homebrew/bin/minka\"\n"), 1)
		}
		if name == "minka-heartbeat/hooks/hooks.json" {
			inTheRepository = bytes.Replace(inTheRepository, mirrorLine, []byte(`"command": "command -v /opt/homebrew/bin/minka >/dev/null 2>&1 || exit 0; /opt/homebrew/bin/minka boards console mirror"`), 1)
		}
		if !bytes.Equal(files[name], inTheRepository) {
			t.Errorf("%s is not what the repository holds:\n%s", name, files[name])
		}
	}
}

// A path is written as a string the module reads as that path, whatever it
// holds.
func TestTheProgramIsWrittenAsAStringOfJavaScript(t *testing.T) {
	files, err := Files(`/Users/o'brien/bin/"minka"`)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(files["minka-heartbeat/hooks/register.js"], []byte(`const minka = "/Users/o'brien/bin/\"minka\""`+"\n")) {
		t.Errorf("the module names the program as:\n%s", files["minka-heartbeat/hooks/register.js"])
	}
}

// stopHooks are the commands the hooks of the mod run at the end of a turn,
// as Claude Code reads them from the file.
func stopHooks(t *testing.T, files map[string][]byte) []struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Timeout int      `json:"timeout"`
	Async   bool     `json:"async"`
} {
	t.Helper()
	var hooks struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type    string   `json:"type"`
				Command string   `json:"command"`
				Args    []string `json:"args"`
				Timeout int      `json:"timeout"`
				Async   bool     `json:"async"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(files["minka-heartbeat/hooks/hooks.json"], &hooks); err != nil {
		t.Fatal(err)
	}
	if len(hooks.Hooks) != 1 || len(hooks.Hooks["Stop"]) != 1 || hooks.Hooks["Stop"][0].Matcher != "" {
		t.Fatalf("the hooks are %+v, want one group at the end of a turn", hooks.Hooks)
	}
	return hooks.Hooks["Stop"][0].Hooks
}

// The end of a turn runs the mirror of the minka that wrote the mod, as one
// command a shell reads, which Claude Code waits for and gives up on after a
// moment: the closing message of a run that ends with its last turn would be
// lost to a command left running behind it.
func TestTheEndOfATurnRunsTheMirror(t *testing.T) {
	files, err := Files("/opt/homebrew/bin/minka")
	if err != nil {
		t.Fatal(err)
	}
	stop := stopHooks(t, files)
	if len(stop) != 1 {
		t.Fatalf("%d commands run at the end of a turn", len(stop))
	}
	hook := stop[0]
	if hook.Type != "command" || hook.Command != "command -v /opt/homebrew/bin/minka >/dev/null 2>&1 || exit 0; /opt/homebrew/bin/minka boards console mirror" || hook.Args != nil {
		t.Errorf("the end of a turn runs %+v", hook)
	}
	if hook.Async || hook.Timeout < 1 || hook.Timeout > 30 {
		t.Errorf("the hook is waited for %d seconds, in the background: %t", hook.Timeout, hook.Async)
	}
}

// A path is written as one word of the shell that runs the hook, whatever it
// holds, inside a string of JSON.
func TestTheProgramOfTheMirrorIsWrittenAsAWordOfTheShell(t *testing.T) {
	for program, word := range map[string]string{
		"minka":                       "minka",
		"/Users/a b/bin/minka":        "'/Users/a b/bin/minka'",
		`/Users/o'brien/bin/"minka"`:  `'/Users/o'\''brien/bin/"minka"'`,
		"/opt/$(touch x)/minka;rm -r": "'/opt/$(touch x)/minka;rm -r'",
	} {
		files, err := Files(program)
		if err != nil {
			t.Fatal(err)
		}
		want := "command -v " + word + " >/dev/null 2>&1 || exit 0; " + word + " boards console mirror"
		if stop := stopHooks(t, files); len(stop) != 1 || stop[0].Command != want {
			t.Errorf("%s is run as %q, want %q", program, stop[0].Command, want)
		}
	}
}

// The safeguard: the command of the hook runs the program it names with the
// input of the hook, whatever its path holds, and where that program is gone
// it runs nothing, prints nothing and succeeds: a minka that was removed is
// not a failed hook at the end of every turn of every session.
func TestTheCommandOfTheHookIsSilentWhereTheProgramIsGone(t *testing.T) {
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("there is no sh to run the command of a hook")
	}
	dir := filepath.Join(t.TempDir(), "o'brien's $(bin)")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "minka")
	ran := filepath.Join(dir, "ran")
	run := func() (string, error) {
		files, err := Files(program)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command(shell, "-c", stopHooks(t, files)[0].Command)
		command.Stdin = strings.NewReader("the input of the hook")
		output, err := command.CombinedOutput()
		return string(output), err
	}

	if output, err := run(); err != nil || output != "" {
		t.Errorf("with the program gone the command answers %v and prints %q", err, output)
	}

	script := "#!/bin/sh\nprintf '%s|' \"$@\" > '" + strings.ReplaceAll(ran, "'", `'\''`) + "'\ncat >> '" + strings.ReplaceAll(ran, "'", `'\''`) + "'\n"
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if output, err := run(); err != nil || output != "" {
		t.Fatalf("with the program there the command answers %v and prints %q", err, output)
	}
	if told, err := os.ReadFile(ran); err != nil || string(told) != "boards|console|mirror|the input of the hook" {
		t.Errorf("the program was told %q, %v", told, err)
	}

	// A program that is there and may not be run is as good as gone.
	if err := os.Remove(ran); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(program, 0o600); err != nil {
		t.Fatal(err)
	}
	if output, err := run(); err != nil || output != "" {
		t.Errorf("with a program that may not be run the command answers %v and prints %q", err, output)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a program that may not be run was run")
	}
}

// The names Claude Code installs the mod by are the names its files declare.
func TestThePluginIsNamedAsTheMarketplaceDeclaresIt(t *testing.T) {
	files, err := Files("minka")
	if err != nil {
		t.Fatal(err)
	}
	var marketplace struct {
		Name    string `json:"name"`
		Plugins []struct {
			Name   string `json:"name"`
			Source string `json:"source"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(files[".claude-plugin/marketplace.json"], &marketplace); err != nil {
		t.Fatal(err)
	}
	var plugin struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(files["minka-heartbeat/.claude-plugin/plugin.json"], &plugin); err != nil {
		t.Fatal(err)
	}
	if len(marketplace.Plugins) != 1 {
		t.Fatalf("the marketplace lists %d plugins", len(marketplace.Plugins))
	}
	listed := marketplace.Plugins[0]
	if got := listed.Name + "@" + marketplace.Name; got != Plugin || plugin.Name != listed.Name || listed.Source != "./minka-heartbeat" {
		t.Errorf("the marketplace lists %s from %s, the plugin calls itself %s; want %s", got, listed.Source, plugin.Name, Plugin)
	}
}

// What the module runs is what the heartbeat takes: the session named, and the
// marks of a beat of the mod.
func TestTheModuleRunsTheHeartbeatOfItsSession(t *testing.T) {
	files, err := Files("minka")
	if err != nil {
		t.Fatal(err)
	}
	module := string(files["minka-heartbeat/hooks/register.js"])
	for _, argv := range []string{
		`[minka, 'heartbeat', '--session', session, '--from-mod']`,
		`[minka, 'heartbeat', '--session', session, '--from-mod', '--idle']`,
	} {
		if !strings.Contains(module, argv) {
			t.Errorf("the module does not run %s", argv)
		}
	}
	var hooks struct {
		Modules []string `json:"modules"`
	}
	if err := json.Unmarshal(files["minka-heartbeat/hooks/hooks.json"], &hooks); err != nil {
		t.Fatal(err)
	}
	if len(hooks.Modules) != 1 || hooks.Modules[0] != "./register.js" {
		t.Errorf("hooks.json loads %v", hooks.Modules)
	}
}

// The mod runs its own tests where Claude Code is there to run them, on the
// files as minka writes them. Claude Code is no tool of the build, so where it
// is missing, or will not load mods in the shell that runs the tests, the test
// says so and passes over it.
func TestTheModPassesClaudeCodesChecks(t *testing.T) {
	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Skip("claude is not on the PATH")
	}
	files, err := Files("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tests, err := os.ReadFile(filepath.Join("marketplace", "minka-heartbeat", "tests", "heartbeat.test.ts"))
	if err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(dir, "minka-heartbeat")
	if err := os.MkdirAll(filepath.Join(plugin, "tests"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plugin, "tests", "heartbeat.test.ts"), tests, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"plugin", "validate", "--strict", dir},
		{"plugin", "validate", "--strict", plugin},
		{"plugin", "test", plugin},
	} {
		output, err := exec.Command(claude, args...).CombinedOutput()
		if strings.Contains(string(output), "hooks modules are turned off") {
			t.Skip("Claude Code loads no mods in this shell: " + strings.TrimSpace(string(output)))
		}
		if err != nil {
			t.Errorf("claude %s: %v\n%s", strings.Join(args, " "), err, output)
		}
	}
}
