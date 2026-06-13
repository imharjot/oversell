package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// errViolation signals a detected invariant breach, as opposed to a usage or
// transport error. The CLI maps it to a non-zero exit without printing a
// stack-y error line, since the run command already reported the details.
var errViolation = errors.New("invariant violation detected")

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "oversell",
		Short: "Fire simultaneous requests at a checkout to hunt oversell races",
		Long: `oversell is a correctness fuzzer for checkout/inventory races.

It releases N requests at a target's critical section at the same instant,
then checks business invariants (e.g. you never sell more units than existed)
against the target's observable state. Every run prints a seed so a violation
can be replayed.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newRunCmd())
	root.AddCommand(newServeCmd())
	return root
}

// Execute runs the CLI and returns a process exit code. A detected violation
// exits 1 so CI can gate on it; other errors exit 2.
func Execute() int {
	err := newRootCmd().Execute()
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errViolation):
		return 1
	default:
		fmt.Fprintln(os.Stderr, "error:", err)
		return 2
	}
}
