package cmd

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/imharjot/oversell/internal/rng"
	"github.com/imharjot/oversell/internal/runner"
)

func newRunCmd() *cobra.Command {
	var (
		target      string
		scenario    string
		concurrency int
		seed        int64
		jitterMS    int
	)

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run a scenario against a target and check its invariants",
		RunE: func(cmd *cobra.Command, args []string) error {
			if target == "" {
				return fmt.Errorf("--target is required")
			}
			target = strings.TrimRight(target, "/")
			if concurrency < 1 {
				return fmt.Errorf("--concurrency must be >= 1")
			}
			if seed == 0 {
				seed = rng.NewSeed()
			}

			cfg := runner.Config{
				Target:      target,
				Scenario:    scenario,
				Concurrency: concurrency,
				Seed:        seed,
				MaxJitter:   time.Duration(jitterMS) * time.Millisecond,
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "seed %d | scenario %s | concurrency %d | target %s\n",
				cfg.Seed, cfg.Scenario, cfg.Concurrency, cfg.Target)

			res, err := runner.Run(context.Background(), cfg)
			if err != nil {
				return err
			}

			if res.Passed() {
				fmt.Fprintf(out, "PASS  final state: %+v\n", res.FinalState)
				return nil
			}
			fmt.Fprintf(out, "VIOLATION  %s\n", res.Violation.Detail)
			return errViolation
		},
	}

	cmd.Flags().StringVar(&target, "target", "", "base URL of the target backend")
	cmd.Flags().StringVar(&scenario, "scenario", "checkout-last-item", "scenario to run")
	cmd.Flags().IntVar(&concurrency, "concurrency", 50, "number of simultaneous requests")
	cmd.Flags().Int64Var(&seed, "seed", 0, "PRNG seed; 0 picks one and prints it")
	cmd.Flags().IntVar(&jitterMS, "jitter-ms", 0, "per-request jitter ceiling in milliseconds")

	return cmd
}
