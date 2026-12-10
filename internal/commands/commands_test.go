package commands

import (
	"bytes"
	"context"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestHelloPrintsGreeting(t *testing.T) {
	var out bytes.Buffer
	root := &cli.Command{Name: "app", Writer: &out, Commands: Router()}

	if err := root.Run(context.Background(), []string{"app", "hello"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got, want := out.String(), Greeting+"\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}
