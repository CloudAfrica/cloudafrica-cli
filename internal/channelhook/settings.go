package channelhook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const command = " channel hook "

// wakeExit is the exit code `ca channel hook wake` gives a real wake. The settings entry turns it into the
// 2 Claude Code acts on. Every other code, a panic's or an old ca's usage error included, becomes 0: a stray
// 2 would block a tool or a prompt.
const WakeExit = 42

func entry(exe, event, matcher string, timeout int) map[string]any {
	shell := fmt.Sprintf("%s%s%s --harness %s", exe, command, event, Harness)
	hook := map[string]any{"type": "command", "timeout": timeout}
	if event == Wake {
		// $PPID is Claude here; ca's own parent is this shell.
		hook["command"] = fmt.Sprintf("CA_HOOK_PARENT=$PPID %s; [ $? -eq %d ] && exit 2; exit 0", shell, WakeExit)
		hook["asyncRewake"] = true
	} else {
		hook["command"] = shell + " || exit 0"
	}
	e := map[string]any{"hooks": []any{hook}}
	if matcher != "" {
		e["matcher"] = matcher
	}
	return e
}

// Install writes the channel's hook entries into the Claude Code settings file at path, replacing its own
// earlier ones and keeping everything else. mcpServer is the name the person gave the CloudAfrica MCP server.
func Install(path, exe, mcpServer string) error {
	settings := map[string]any{}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		d := json.NewDecoder(bytes.NewReader(data))
		d.UseNumber()
		if err := d.Decode(&settings); err != nil {
			return fmt.Errorf("%s is not valid JSON, so nothing was changed: %w", path, err)
		}
		if _, err := d.Token(); !errors.Is(err, io.EOF) {
			return fmt.Errorf("%s holds more than one JSON value, so nothing was changed", path)
		}
		if settings == nil {
			settings = map[string]any{}
		}
	}
	hooks, ok := settings["hooks"].(map[string]any)
	if !ok && settings["hooks"] != nil {
		return fmt.Errorf("%s: hooks is not an object, so nothing was changed", path)
	}
	if hooks == nil {
		hooks = map[string]any{}
	}
	matcher := "mcp__" + regexp.QuoteMeta(mcpServer) + "__channel_.*"
	want := map[string][]map[string]any{
		"SessionStart": {entry(exe, SessionStart, "startup|resume|clear", 5),
			entry(exe, Wake, "startup|resume|clear", 7200)},
		"UserPromptSubmit": {entry(exe, Prompt, "", 5), entry(exe, Wake, "", 7200)},
		"PreToolUse":       {entry(exe, PreTool, matcher, 5)},
		"PostToolUse":      {entry(exe, Tool, "*", 5), entry(exe, Wake, "*", 7200)},
		"Stop":             {entry(exe, Wake, "", 7200)},
		"SessionEnd":       {entry(exe, SessionEnd, "", 5)},
	}
	for event, entries := range want {
		list, ok := hooks[event].([]any)
		if !ok && hooks[event] != nil {
			return fmt.Errorf("%s: hooks.%s is not a list, so nothing was changed", path, event)
		}
		kept := []any{}
		for _, existing := range list {
			if e := withoutOurs(existing); e != nil {
				kept = append(kept, e)
			}
		}
		for _, e := range entries {
			kept = append(kept, e)
		}
		hooks[event] = kept
	}
	settings["hooks"] = hooks
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(settings); err != nil {
		return err
	}
	// A settings file kept in dotfiles is often a link; write through it.
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return writeAtomic(path, out.Bytes())
}

// withoutOurs is a matcher entry without this command's hooks, or nil when nothing else is in it.
func withoutOurs(v any) any {
	e, ok := v.(map[string]any)
	if !ok {
		return v
	}
	list, ok := e["hooks"].([]any)
	if !ok {
		return v
	}
	var kept []any
	for _, h := range list {
		m, _ := h.(map[string]any)
		if s, _ := m["command"].(string); strings.Contains(s, command) && strings.Contains(s, "--harness "+Harness) {
			continue
		}
		kept = append(kept, h)
	}
	if len(kept) == len(list) {
		return v
	}
	if len(kept) == 0 {
		return nil
	}
	e["hooks"] = kept
	return e
}
