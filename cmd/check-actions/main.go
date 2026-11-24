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
	var cfg actioncheck.Config

	flag.StringVar(&cfg.SchemaDir, "schemas", "schemas", "Directory with action JSON Schemas")
	flag.StringVar(&cfg.OutputDir, "output", "reports/actions", "Directory for API responses and report.json")
	flag.StringVar(&cfg.Endpoint, "url", "https://toncenter.com/api/v3/actions", "Toncenter actions endpoint")
	flag.IntVar(&cfg.Limit, "limit", 100, "Maximum actions per type (1–1000, one page)")
	flag.DurationVar(&cfg.Interval, "interval", 1100*time.Millisecond, "Minimum interval between API requests")
	flag.DurationVar(&cfg.Timeout, "timeout", 2*time.Second, "Timeout for each API request")
	flag.IntVar(&cfg.Attempts, "attempts", 1, "Maximum request attempts per action type")
	flag.BoolVar(&cfg.Offline, "offline", false, "Validate saved responses without calling the API")
	flag.Parse()

	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments:", flag.Args())
		os.Exit(1)
	}

	cfg.APIKey = os.Getenv("TONCENTER_API_KEY")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := actioncheck.Run(ctx, cfg, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
