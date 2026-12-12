package commands

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/O-Marsters-1997/parity/internal/browser"
	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/direction"
	"github.com/O-Marsters-1997/parity/internal/draft"
	"github.com/O-Marsters-1997/parity/internal/manifest"
	"github.com/O-Marsters-1997/parity/internal/tokens"
)

var browserFlag = &cli.StringFlag{Name: "browser", Usage: "native (default) or docker"}

func useBrowser(cmd *cli.Command, backends ...any) error {
	switch mode := cmd.String("browser"); mode {
	case "", "native":
		return nil
	case "docker":
		for _, b := range backends {
			if c, ok := b.(*browser.Chromium); ok {
				c.Docker = true
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown --browser %q: want native or docker", mode)
	}
}

func Router(m check.Measurer, s check.Shooter) []*cli.Command {
	return []*cli.Command{{
		Name:  "check",
		Usage: "compare the app with its prototype and print mismatch lines",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "root", Value: ".", Usage: "repo root holding design/manifest.toml"},
			&cli.StringFlag{Name: "pair", Usage: "check only this pair id"},
			&cli.StringFlag{Name: "app-url", Usage: "app URL, overriding the manifest's app_url"},
			&cli.IntFlag{Name: "width", Usage: "check only this width, in px"},
			&cli.BoolFlag{Name: "summary", Usage: "print each pair's counts by element and property, then its causes, instead of every line"},
			&cli.StringFlag{Name: "write-baseline", Usage: "write this run's lines and causes to this JSON file"},
			&cli.StringFlag{Name: "baseline", Usage: "after the report, print each pair's verdict against a --write-baseline file"},
			&cli.BoolFlag{Name: "fail-on-regression", Usage: "exit 1 only for a regressed pair, a data-mismatch or a failing pair with no baseline; needs --baseline"},
			&cli.BoolFlag{Name: "json", Usage: "print one JSON report (exit code, and per pair its counts, causes, lines and baseline verdict) instead of text"},
			browserFlag,
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			root, mf, err := load(cmd)
			if err != nil {
				return cli.Exit(err.Error(), check.ExitSetup)
			}
			if err := useBrowser(cmd, m, s); err != nil {
				return cli.Exit(err.Error(), check.ExitSetup)
			}
			var env string
			for _, b := range []any{m, s} {
				if c, ok := b.(*browser.Chromium); ok {
					if env, err = c.Env(); err != nil {
						return cli.Exit(err.Error(), check.ExitSetup)
					}
					break
				}
			}
			code, err := check.Run(ctx, check.Options{
				Summary:          cmd.Bool("summary"),
				Version:          cmd.Root().Version,
				Env:              env,
				Baseline:         cmd.String("baseline"),
				WriteBaseline:    cmd.String("write-baseline"),
				FailOnRegression: cmd.Bool("fail-on-regression"),
				JSON:             cmd.Bool("json"),
				Root:             root,
				Manifest:         mf,
				Pair:             cmd.String("pair"),
				AppURL:           cmd.String("app-url"),
				Width:            int(cmd.Int("width")),
				Measurer:         m,
				Out:              cmd.Root().Writer,
			})
			switch {
			case err != nil:
				return cli.Exit(err.Error(), code)
			case code != check.ExitPass:
				return cli.Exit("", code)
			}
			return nil
		},
	}, {
		Name:  "shots",
		Usage: "screenshot both sides of each pair into design/shots",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "root", Value: ".", Usage: "repo root holding design/manifest.toml"},
			&cli.StringFlag{Name: "pair", Usage: "shoot only this pair id"},
			&cli.StringFlag{Name: "app-url", Usage: "app URL, overriding the manifest's app_url"},
			&cli.StringFlag{Name: "state", Usage: "shoot only this state"},
			&cli.IntFlag{Name: "width", Usage: "shoot only this width, in px"},
			browserFlag,
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			root, mf, err := load(cmd)
			if err != nil {
				return cli.Exit(err.Error(), check.ExitSetup)
			}
			if err := useBrowser(cmd, m, s); err != nil {
				return cli.Exit(err.Error(), check.ExitSetup)
			}
			code, err := check.Shots(ctx, check.Options{
				Root:     root,
				Manifest: mf,
				Pair:     cmd.String("pair"),
				AppURL:   cmd.String("app-url"),
				State:    cmd.String("state"),
				Width:    int(cmd.Int("width")),
				Shooter:  s,
			})
			if err != nil {
				return cli.Exit(err.Error(), code)
			}
			return nil
		},
	}, {
		Name:  "direction",
		Usage: "report which side of each pair is behind the prototype ref",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "root", Value: ".", Usage: "repo root holding design/manifest.toml"},
		},
		Action: directionReport,
	}, {
		Name:  "tokens",
		Usage: "run tokens_command, write <prototype>/tokens.css and print the token changes",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "root", Value: ".", Usage: "repo root holding design/manifest.toml"},
		},
		Action: writeTokens,
	}, {
		Name:  "map",
		Usage: "print [[pair.element]] TOML drafted from unmapped elements with matching text",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "root", Value: ".", Usage: "repo root holding design/manifest.toml"},
			&cli.StringFlag{Name: "pair", Usage: "pair id to draft elements for", Required: true},
			browserFlag,
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return mapPair(ctx, cmd, m)
		},
	}}
}

func load(cmd *cli.Command) (string, manifest.Manifest, error) {
	root, err := filepath.Abs(cmd.String("root"))
	if err != nil {
		return "", manifest.Manifest{}, fmt.Errorf("resolve root: %w", err)
	}
	m, err := manifest.Load(root)
	return root, m, err
}

func mapPair(ctx context.Context, cmd *cli.Command, m check.Measurer) error {
	root, mf, err := load(cmd)
	if err != nil {
		return cli.Exit(err.Error(), check.ExitSetup)
	}
	if err := useBrowser(cmd, m); err != nil {
		return cli.Exit(err.Error(), check.ExitSetup)
	}
	app, proto, err := check.MeasureDefault(ctx, check.Options{Root: root, Manifest: mf, Pair: cmd.String("pair"), Measurer: m})
	if err != nil {
		return cli.Exit(err.Error(), check.ExitSetup)
	}
	for _, e := range draft.Draft(app.Unmapped, proto.Unmapped) {
		if _, err := fmt.Fprintf(cmd.Root().Writer, "[[pair.element]]\nname = %s\nprototype = %s\napp = %s\n\n", strconv.Quote(e.Name), strconv.Quote(e.Prototype), strconv.Quote(e.App)); err != nil {
			return fmt.Errorf("write draft: %w", err)
		}
	}
	return nil
}

func directionReport(ctx context.Context, cmd *cli.Command) error {
	root, m, err := load(cmd)
	if err != nil {
		return cli.Exit(err.Error(), check.ExitSetup)
	}
	reports, err := direction.Pairs(ctx, root, m)
	if err != nil {
		return cli.Exit(err.Error(), check.ExitSetup)
	}
	for _, r := range reports {
		if _, err := fmt.Fprintf(cmd.Root().Writer, "%s\t%s\tapp: %s\tprototype: %s\n", r.Pair, r.Status, strings.Join(r.AppFiles, ", "), strings.Join(r.PrototypeFiles, ", ")); err != nil {
			return fmt.Errorf("write direction: %w", err)
		}
	}
	return nil
}

func writeTokens(ctx context.Context, cmd *cli.Command) error {
	root, m, err := load(cmd)
	if err != nil {
		return cli.Exit(err.Error(), check.ExitSetup)
	}
	changes, err := tokens.Write(ctx, root, m.Parity)
	if err != nil {
		return cli.Exit(err.Error(), check.ExitSetup)
	}
	for _, c := range changes {
		if _, err := fmt.Fprintf(cmd.Root().Writer, "%s: %q -> %q\n", c.Token, c.Old, c.New); err != nil {
			return fmt.Errorf("write token change: %w", err)
		}
	}
	return nil
}
