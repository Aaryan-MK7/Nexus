package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/Aaryan-MK7/Nexus/internal/config"
	"github.com/Aaryan-MK7/Nexus/internal/controller"
	"github.com/Aaryan-MK7/Nexus/internal/telemetry"
)

func run() error {
	cfg := config.Default()
	flags := flag.NewFlagSet("nexus-controller", flag.ContinueOnError)
	flags.StringVar(&cfg.Listen, "listen", cfg.Listen, "literal-loopback HTTP listener")
	flags.DurationVar(&cfg.ShutdownTimeout, "shutdown-timeout", cfg.ShutdownTimeout, "shutdown grace, max 30s")
	version := flags.Bool("version", false, "print version")
	validate := flags.Bool("validate", false, "validate flags without listening")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return errors.New("invalid controller flags; use --help")
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	if *version {
		fmt.Println(controller.Version)
		return nil
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if *validate {
		fmt.Println("controller configuration valid; product functionality remains unavailable")
		return nil
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return errors.New("could not bind controller listener")
	}
	return controller.Serve(ctx, listener, cfg, telemetry.New(os.Stderr))
}

func main() {
	if err := run(); err != nil {
		telemetry.New(os.Stderr).Error("controller failed", "error", err.Error())
		os.Exit(1)
	}
}
