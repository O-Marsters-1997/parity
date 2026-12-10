package commands

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"
)

// Greeting is what hello prints; the e2e build swaps it through e2e/register.
var Greeting = "hello"

func Router() []*cli.Command {
	return []*cli.Command{helloCommand()}
}

func helloCommand() *cli.Command {
	return &cli.Command{
		Name:  "hello",
		Usage: "print a greeting",
		Action: func(_ context.Context, cmd *cli.Command) error {
			_, err := fmt.Fprintln(cmd.Root().Writer, Greeting)
			return err
		},
	}
}
