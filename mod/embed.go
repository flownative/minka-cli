// Package mod carries the Claude Code mod that reports from inside the running
// Claude Code process and runs minka at the end of a turn, as a marketplace of
// one plugin. minka writes it out beside its configuration, and Claude Code
// loads it from there in place, so the mod a machine runs is the one of the
// minka that wrote it.
package mod

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"github.com/flownative/minka-cli/internal/shellword"
)

// Marketplace is the name the marketplace goes by in Claude Code.
const Marketplace = "minka-cli"

// Plugin is how Claude Code names the mod when it installs and lists it.
const Plugin = "minka-heartbeat@" + Marketplace

// The tests of the mod stay out of what is written: Claude Code needs none of
// them to run it.
//
//go:embed marketplace/.claude-plugin/marketplace.json
//go:embed marketplace/minka-heartbeat/.claude-plugin/plugin.json
//go:embed marketplace/minka-heartbeat/hooks/hooks.json
//go:embed marketplace/minka-heartbeat/hooks/register.js
var marketplace embed.FS

// programLine is where the module names the minka it runs. As it stands in
// the repository it names the minka on the PATH.
var programLine = []byte("const minka = 'minka'\n")

// mirrorLine is where the hooks name the command line they run at the end of
// a turn. As it stands in the repository it runs the minka on the PATH.
var mirrorLine = []byte(`"command": ` + asJSON(MirrorCommand("minka")))

// MirrorCommand is the command line that runs the mirror of a minka at the
// end of a turn, for the shell that runs a command hook. It runs nothing and
// succeeds where the program is not there: a minka that was removed while its
// mod stayed would otherwise be a failed hook at the end of every turn of
// every session.
//
// What the shell finds is asked again whether it is a file that may be run.
// The shells differ in what they find: some name a file nobody may run, or a
// directory, and running that is a failure with a message.
func MirrorCommand(program string) string {
	word := shellword.Quote(program)
	return "p=$(command -v " + word + ` 2>/dev/null) && [ -f "$p" ] && [ -x "$p" ] || exit 0; ` + word + " boards console mirror"
}

// asJSON writes a command line as a string of JSON that reads as it is
// written, without the escapes that keep a text safe inside HTML.
func asJSON(text string) string {
	var written bytes.Buffer
	encoder := json.NewEncoder(&written)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(text)
	return strings.TrimSuffix(written.String(), "\n")
}

// Files are the files of the marketplace by their path below its directory,
// with the module made to run the minka at program.
func Files(program string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(marketplace, "marketplace", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := marketplace.ReadFile(path)
		if err != nil {
			return err
		}
		files[path[len("marketplace/"):]] = content
		return nil
	})
	if err != nil {
		return nil, err
	}

	const module = "minka-heartbeat/hooks/register.js"
	if bytes.Count(files[module], programLine) != 1 {
		return nil, fmt.Errorf("%s does not name the minka it runs in one line of its own", module)
	}
	named, err := json.Marshal(program)
	if err != nil {
		return nil, err
	}
	files[module] = bytes.Replace(files[module], programLine, []byte("const minka = "+string(named)+"\n"), 1)

	const hooks = "minka-heartbeat/hooks/hooks.json"
	if bytes.Count(files[hooks], mirrorLine) != 1 {
		return nil, fmt.Errorf("%s does not name the minka it runs at the end of a turn in one command of its own", hooks)
	}
	files[hooks] = bytes.Replace(files[hooks], mirrorLine, []byte(`"command": `+asJSON(MirrorCommand(program))), 1)
	return files, nil
}
