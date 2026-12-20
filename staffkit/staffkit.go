// Package staffkit builds CloudAfrica's staff edition of ca: the public commands, inside a binary built elsewhere
// that adds its own `ops` commands. It is not a public API and has no compatibility promise.
package staffkit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/CloudAfrica/cloudafrica-cli/internal/cli"
)

// Options is what the staff binary supplies. Every field but Args is required; a nil Args is an empty command line.
type Options struct {
	// Version is the version of this module the binary was built with. A leading v is dropped.
	Version string
	// Args is the command line without the program name. A leading "ops" is the caller's to handle.
	Args        []string
	OpenBrowser func(url string) error
	// Update replaces `ca update` and returns its exit code. It gets every argument but the word `update`, flags
	// written before it included, so that it can refuse the ones it does not support.
	Update func(ctx context.Context, args []string) int
	// Executable is the path this binary runs as `ca`. `ca channel setup` writes it into hooks, unless PATH finds this
	// binary under the name it was run as; then hooks use that name, so the caller must run `ca` under it too.
	Executable func() (string, error)
}

// Run executes Args and returns the process exit code.
func Run(ctx context.Context, o Options) int {
	app, err := newApp(o)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return cli.ExitAPI
	}
	if o.Args == nil {
		o.Args = []string{} // cobra reads a nil slice as os.Args[1:]
	}
	return app.Run(ctx, o.Args)
}

func newApp(o Options) (*cli.App, error) {
	// A nil Update would leave the public `ca update`, which replaces this binary with one that has no `ops`.
	if o.Version == "" || o.OpenBrowser == nil || o.Update == nil || o.Executable == nil {
		return nil, errors.New("staffkit: Version, OpenBrowser, Update and Executable are required")
	}
	tty := term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
	app, err := cli.NewFromOS(strings.TrimPrefix(o.Version, "v"), tty, o.OpenBrowser)
	if err != nil {
		return nil, err
	}
	app.StaffUpdate = o.Update
	app.Executable = o.Executable
	return app, nil
}
