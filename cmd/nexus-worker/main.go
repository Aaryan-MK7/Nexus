package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/Aaryan-MK7/Nexus/internal/controller"
	"github.com/Aaryan-MK7/Nexus/internal/telemetry"
	"github.com/Aaryan-MK7/Nexus/internal/worker"
)

func run() error {
	flags := flag.NewFlagSet("nexus-worker", flag.ContinueOnError)
	id := flags.String("id", "local-development", "local configuration ID, not an enrolled identity")
	version := flags.Bool("version", false, "print version")
	validate := flags.Bool("validate", false, "validate configuration only; do not enroll or start")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return errors.New("invalid worker flags; use --help")
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *version {
		fmt.Println(controller.Version)
		return nil
	}
	cfg := worker.Config{ID: *id}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if *validate {
		fmt.Println("worker configuration valid; no enrollment or execution performed")
		return nil
	}
	return worker.Start(context.Background(), cfg)
}

func main() {
	if err := run(); err != nil {
		telemetry.New(os.Stderr).Error("worker failed", "error", err.Error())
		os.Exit(1)
	}
}
