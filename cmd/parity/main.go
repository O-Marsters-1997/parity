package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/commands"
)

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	chromium := &browser.Chromium{}
	err := newRoot(chromium, chromium).Run(ctx, os.Args)
	if closeErr := chromium.Close(); closeErr != nil {
		fmt.Fprintln(os.Stderr, "parity:", closeErr)
	}
	var exit cli.ExitCoder
	switch {
	case errors.As(err, &exit):
		if msg := exit.Error(); msg != "" {
			fmt.Fprintln(os.Stderr, msg)
		}
		stop()
		os.Exit(exit.ExitCode())
	case err != nil:
		fmt.Fprintln(os.Stderr, "parity:", err)
		stop()
		os.Exit(1)
	}
}

func newRoot(m check.Measurer, s check.Shooter) *cli.Command {
	return &cli.Command{
		ExitErrHandler:        func(context.Context, *cli.Command, error) {},
		Name:                  "parity",
		Usage:                 "design parity between the app and its prototype",
		Version:               fmt.Sprintf("%s (%s, %s)", Version, Commit, Date),
		EnableShellCompletion: true,
		Writer:                os.Stdout,
		ErrWriter:             os.Stderr,
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "verbose", Usage: "log progress to stderr"},
		},
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			level := slog.LevelWarn
			if cmd.Bool("verbose") {
				level = slog.LevelDebug
			}
			slog.SetDefault(slog.New(slog.NewTextHandler(cmd.Root().ErrWriter, &slog.HandlerOptions{Level: level})))
			return ctx, nil
		},
		Commands: commands.Router(m, s),
	}
}
