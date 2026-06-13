package cmd

import (
	"fmt"
	"net"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/imharjot/oversell/sample"
)

func newServeCmd() *cobra.Command {
	var (
		kind string
		addr string
		qty  int
	)

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run a bundled sample backend to fuzz against",
		Long: `serve starts one of the bundled demo backends so you can try oversell
without standing up your own server.

  buggy    naive check-then-act stock decrement (oversells under load)
  correct  the same backend with the critical section locked`,
		RunE: func(cmd *cobra.Command, args []string) error {
			var h http.Handler
			switch kind {
			case "buggy":
				h = sample.NewBuggyServer(qty).Handler()
			case "correct":
				h = sample.NewCorrectServer(qty).Handler()
			default:
				return fmt.Errorf("--kind must be buggy or correct, got %q", kind)
			}

			ln, err := net.Listen("tcp", addr)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%s backend listening on http://%s (stock=%d)\n",
				kind, ln.Addr(), qty)
			return http.Serve(ln, h)
		},
	}

	cmd.Flags().StringVar(&kind, "kind", "buggy", "which backend: buggy or correct")
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:8080", "address to listen on")
	cmd.Flags().IntVar(&qty, "stock", 1, "starting stock for the item")

	return cmd
}
