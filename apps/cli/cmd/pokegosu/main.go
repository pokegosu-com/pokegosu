// Command pokegosu is the command line to pokegosu's services. Each service
// is a word of its own: `pokegosu coder sync` is coder's.
//
// This package is only the shape of the command line — which words there
// are, which flags they take, and what their help says. What each command
// does lives in internal/, one package per service, as plain functions that
// know nothing of cobra, so they are tested as functions.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/pokegosu-com/pokegosu/apps/cli/internal/update"
)

// version is set at build time from the git tag, the same version every app
// in the repository shows. A plain go build says dev.
var version = "dev"

func main() {
	// Ctrl-C cancels whatever is waiting, such as a login waiting for a
	// person to approve it, rather than leaving it to be killed mid-write.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := newRoot().ExecuteContext(ctx); err != nil {
		if !errors.Is(err, errSilent) {
			fmt.Fprintf(os.Stderr, "pokegosu: %v\n", err)
		}
		os.Exit(1)
	}
}

// errSilent fails a command that has already said everything there is to
// say, such as doctor, which has printed what is wrong and how to fix it.
var errSilent = errors.New("failed")

func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "pokegosu",
		Short: "The command line to pokegosu",
		Long: `The command line to pokegosu.

A machine is enrolled once, with the account, and every service speaks with
the key that enrolment leaves behind.

Every command first updates pokegosu to the newest release, checking at most
once an hour. ` + update.Disable + `=1 turns that off.`,
		Version: version,

		// pokegosu mostly runs from an agent's hooks, on machines nobody
		// comes back to just to update it, so it updates itself.
		PersistentPreRun: autoUpdate,

		// Errors are printed once, by main, in one shape; a mistake in the
		// flags already says what was wrong without the whole usage after it.
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetVersionTemplate("{{.Version}}\n")

	root.AddCommand(newAuthCmd(), newCoderCmd(), newVersionCmd())
	return root
}

// autoUpdate brings this binary to the newest release before the command
// runs, and then runs the command as that release, so a fix in it applies
// from the call that found it. Nothing here stops the command: a binary that
// could not update still does what it was asked.
func autoUpdate(cmd *cobra.Command, args []string) {
	if !updates(cmd) {
		return
	}
	to, executable, err := update.Auto(cmd.Context(), version)
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "pokegosu: %v\n", err)
		return
	}
	if to == "" {
		return
	}
	// stderr, since stdout is what a hook appends to its log, one JSON line
	// per sync.
	fmt.Fprintf(cmd.ErrOrStderr(), "updated pokegosu from %s to %s\n", version, to)
	if err := update.Restart(executable); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "pokegosu: %v; this run stays %s\n", err, version)
	}
}

// updates says whether cmd updates pokegosu before it runs. version is asked
// by install-cli.sh and by an update checking the build it downloaded, and
// should say which build this is rather than become another; help and the
// shell's completion are wanted at once, at every Tab.
func updates(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "version", "help", "completion",
			cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
			return false
		}
	}
	return true
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print this build's version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), version)
		},
	}
}
