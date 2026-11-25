package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/tolk-labs/toncenter-action-type/internal/actioncheck"
)

func main() {
	var cfg actioncheck.TraceConfig
	flag.StringVar(&cfg.IndexerDir, "indexer", "../../toncenter/ton-indexer", "Path to the ton-indexer checkout")
	flag.StringVar(&cfg.Group, "group", "", "Check only the named fixture group")
	flag.StringVar(&cfg.SchemaDir, "schemas", "schemas", "Directory with action JSON Schemas")
	flag.StringVar(&cfg.OutputDir, "output", "reports/action-traces", "Directory for saved responses and reports")
	flag.StringVar(&cfg.Endpoint, "url", actioncheck.DefaultActionsEndpoint, "Primary actions endpoint")
	flag.StringVar(&cfg.TestnetEndpoint, "testnet-url", "", "Fallback when a trace is empty (defaults to Toncenter Testnet with the default -url)")
	flag.IntVar(&cfg.Limit, "limit", 100, "Maximum actions per page (1–1000)")
	flag.DurationVar(&cfg.Interval, "interval", 1100*time.Millisecond, "Minimum interval between API requests")
	flag.DurationVar(&cfg.Timeout, "timeout", 8*time.Second, "Timeout for each API request")
	flag.IntVar(&cfg.Attempts, "attempts", 3, "Maximum attempts per page")
	flag.BoolVar(&cfg.Offline, "offline", false, "Validate saved responses without calling the API")
	flag.Parse()

	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments:", flag.Args())
		os.Exit(1)
	}
	cfg.APIKey = os.Getenv("TONCENTER_API_KEY")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := actioncheck.RunTraces(ctx, cfg, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
