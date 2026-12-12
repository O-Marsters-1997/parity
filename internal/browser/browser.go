package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/O-Marsters-1997/parity/internal/compare"
	"github.com/O-Marsters-1997/parity/internal/fixture"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

type Target struct {
	URL       string // app URL + route + query, or http prototype page + query
	Width     int
	Fixture   fixture.Fixture // nil for the prototype side
	Steps     []manifest.Step
	Selectors map[string]string // Element.Name → selector for this side
	App       bool              // true: unmapped = data-component elements; false: classed prototype elements
}

//go:embed measure.js
var measureJS string

const viewportHeight = 900

var measuredProps = []compare.Property{
	compare.PropTop, compare.PropLeft, compare.PropWidth, compare.PropHeight,
	compare.PropPaddingTop, compare.PropPaddingRight, compare.PropPaddingBottom, compare.PropPaddingLeft,
	compare.PropMarginTop, compare.PropMarginRight, compare.PropMarginBottom, compare.PropMarginLeft,
	compare.PropRowGap, compare.PropColumnGap,
	compare.PropFontSize, compare.PropFontWeight, compare.PropLineHeight, compare.PropLetterSpacing,
	compare.PropColor, compare.PropBackground, compare.PropBorderColor,
	compare.PropBorderWidth, compare.PropBorderRadius, compare.PropDisplay,
}

// Chromium measures pages in a headless Chromium it starts on first use. Call Close when done.
type Chromium struct {
	Docker bool

	mu        sync.Mutex
	pw        *playwright.Playwright
	browser   playwright.Browser
	container string
	env       string
}

func (c *Chromium) launch() (playwright.Browser, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.browser != nil {
		return c.browser, nil
	}
	if c.Docker {
		return c.launchDocker()
	}
	pw, err := playwright.Run()
	if err != nil {
		return nil, fmt.Errorf("start playwright (run ./setup.sh to install Chromium): %w", err)
	}
	b, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Args: []string{"--allow-file-access-from-files"},
	})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("launch chromium (run ./setup.sh to install it): %w", err), pw.Stop())
	}
	c.pw, c.browser, c.env = pw, b, "native:"+runtime.GOOS+"/"+b.Version()
	return b, nil
}

func (c *Chromium) launchDocker() (playwright.Browser, error) {
	driver, err := playwright.NewDriver()
	if err != nil {
		return nil, fmt.Errorf("find playwright driver: %w", err)
	}
	pw, err := playwright.Run(&playwright.RunOptions{SkipInstallBrowsers: true})
	if err != nil {
		return nil, fmt.Errorf("start playwright: %w", err)
	}
	id, endpoint, err := startContainer(driver.Version)
	if err != nil {
		return nil, errors.Join(err, pw.Stop())
	}
	b, err := connect(pw, endpoint)
	if err != nil {
		return nil, errors.Join(err, stopContainer(id), pw.Stop())
	}
	c.pw, c.browser, c.container, c.env = pw, b, id, "docker:"+driver.Version+"/amd64"
	return b, nil
}

func startContainer(version string) (id, endpoint string, err error) {
	const port = "3000"
	run := fmt.Sprintf("npx -y playwright@%s run-server --port %s --host 0.0.0.0", version, port)
	out, err := exec.Command("docker", "run", "-d", "--rm", "--init", "--ipc=host", "--platform", "linux/amd64",
		"-p", "127.0.0.1::"+port, "--user", "pwuser", "--workdir", "/home/pwuser",
		"mcr.microsoft.com/playwright:v"+version+"-noble", "/bin/sh", "-c", run).Output()
	if err != nil {
		return "", "", fmt.Errorf("start browser container (is Docker running?): %w", err)
	}
	id = strings.TrimSpace(string(out))
	mapped, err := exec.Command("docker", "port", id, port+"/tcp").Output()
	if err != nil {
		return "", "", errors.Join(fmt.Errorf("find browser container port: %w", err), stopContainer(id))
	}
	hostPort, _, _ := strings.Cut(strings.TrimSpace(string(mapped)), "\n")
	return id, "ws://" + hostPort + "/", nil
}

func connect(pw *playwright.Playwright, endpoint string) (playwright.Browser, error) {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		b, err := pw.Chromium.Connect(endpoint, playwright.BrowserTypeConnectOptions{ExposeNetwork: playwright.String("<loopback>")})
		if err == nil {
			return b, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("connect to browser container: %w", err)
		}
		time.Sleep(time.Second)
	}
}

func stopContainer(id string) error {
	if err := exec.Command("docker", "rm", "-f", id).Run(); err != nil {
		return fmt.Errorf("stop browser container %s: %w", id, err)
	}
	return nil
}

func (c *Chromium) Env() (string, error) {
	if _, err := c.launch(); err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.env, nil
}

func (c *Chromium) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.browser == nil {
		return nil
	}
	err := errors.Join(c.browser.Close(), c.pw.Stop())
	if c.container != "" {
		err = errors.Join(err, stopContainer(c.container))
	}
	c.browser, c.pw, c.container, c.env = nil, nil, "", ""
	return err
}

func (c *Chromium) Measure(ctx context.Context, t Target) (compare.Snapshot, error) {
	var snap compare.Snapshot
	err := c.withPage(ctx, t, func(page playwright.Page, sv *served) error {
		var err error
		if snap, err = measure(page, t); err != nil {
			return err
		}
		if sv != nil {
			snap.Unserved = sv.unserved()
			return sv.err()
		}
		return nil
	})
	return snap, err
}

func (c *Chromium) Screenshot(ctx context.Context, t Target, path string) error {
	return c.withPage(ctx, t, func(page playwright.Page, sv *served) error {
		if _, err := page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(path), FullPage: playwright.Bool(true)}); err != nil {
			return fmt.Errorf("screenshot %s: %w", t.URL, err)
		}
		if sv != nil {
			return sv.err()
		}
		return nil
	})
}

func (c *Chromium) withPage(ctx context.Context, t Target, fn func(playwright.Page, *served) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b, err := c.launch()
	if err != nil {
		return err
	}
	bc, err := b.NewContext(playwright.BrowserNewContextOptions{
		Viewport: &playwright.Size{Width: t.Width, Height: viewportHeight},
	})
	if err != nil {
		return fmt.Errorf("open browser context: %w", err)
	}
	return errors.Join(load(bc, t, fn), bc.Close())
}

func load(bc playwright.BrowserContext, t Target, fn func(playwright.Page, *served) error) error {
	var sv *served
	if t.App {
		var err error
		if sv, err = intercept(bc, t); err != nil {
			return err
		}
	}
	page, err := bc.NewPage()
	if err != nil {
		return fmt.Errorf("open page: %w", err)
	}
	if err := page.AddInitScript(playwright.Script{Content: playwright.String(trackMutationsJS)}); err != nil {
		return fmt.Errorf("track mutations: %w", err)
	}
	if _, err := page.Goto(t.URL, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateNetworkidle}); err != nil {
		return fmt.Errorf("load %s: %w", t.URL, err)
	}
	for _, s := range t.Steps {
		if err := runStep(page, s); err != nil {
			return err
		}
	}
	if err := settle(page, t.URL); err != nil {
		return err
	}
	return fn(page, sv)
}

const (
	settleQuiet = 500 * time.Millisecond
	settleCap   = 10 * time.Second
)

const trackMutationsJS = `(() => {
  window.__parityLastMutation = performance.now();
  new MutationObserver(() => { window.__parityLastMutation = performance.now(); })
    .observe(document, { subtree: true, childList: true, attributes: true, characterData: true });
})()`

const settleJS = `([quiet, cap]) => new Promise((resolve) => {
  const start = performance.now();
  const poll = () => {
    const now = performance.now();
    if (now - window.__parityLastMutation >= quiet) return resolve(true);
    if (now - start >= cap) return resolve(false);
    setTimeout(poll, 50);
  };
  poll();
})`

func settle(page playwright.Page, url string) error {
	ok, err := page.Evaluate(settleJS, []any{settleQuiet.Milliseconds(), settleCap.Milliseconds()})
	if err != nil {
		return fmt.Errorf("settle %s: %w", url, err)
	}
	if settled, _ := ok.(bool); !settled {
		return fmt.Errorf("%s never settled: the DOM kept changing for %s", url, settleCap)
	}
	return nil
}

func measure(page playwright.Page, t Target) (compare.Snapshot, error) {
	var snap compare.Snapshot
	args, err := json.Marshal(map[string]any{"selectors": t.Selectors, "props": measuredProps, "app": t.App})
	if err != nil {
		return snap, fmt.Errorf("encode measurement args: %w", err)
	}
	raw, err := page.Evaluate(measureJS, string(args))
	if err != nil {
		return snap, fmt.Errorf("measure %s: %w", t.URL, err)
	}
	var out struct {
		Nodes     map[string]compare.Node
		Instances map[string][]compare.Node
		Unmapped  []compare.Candidate
		Text      string
	}
	if err := json.Unmarshal([]byte(raw.(string)), &out); err != nil {
		return snap, fmt.Errorf("parse measurement of %s: %w", t.URL, err)
	}
	snap.Nodes, snap.Instances = out.Nodes, out.Instances
	snap.Unmapped, snap.Text = out.Unmapped, out.Text
	return snap, nil
}

func runStep(page playwright.Page, s manifest.Step) error {
	var err error
	switch s.Kind {
	case manifest.StepClick:
		err = page.Locator(s.Selector).First().Click()
	case manifest.StepHover:
		err = page.Locator(s.Selector).First().Hover()
	case manifest.StepLocalStorage:
		if _, err = page.Evaluate("([k, v]) => localStorage.setItem(k, v)", []any{s.Key, s.Value}); err == nil {
			_, err = page.Reload(playwright.PageReloadOptions{WaitUntil: playwright.WaitUntilStateNetworkidle})
		}
	default:
		return fmt.Errorf("unknown step kind %q", s.Kind)
	}
	if err != nil {
		return fmt.Errorf("step %s %q: %w", s.Kind, s.Selector+s.Key, err)
	}
	return nil
}

type served struct {
	mu   sync.Mutex
	miss map[string]bool
	errs []error
}

func (s *served) unserved() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(func(yield func(string) bool) {
		for u := range s.miss {
			if !yield(u) {
				return
			}
		}
	})
}

func (s *served) err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return errors.Join(s.errs...)
}

func intercept(bc playwright.BrowserContext, t Target) (*served, error) {
	s := &served{miss: map[string]bool{}}
	page, err := url.Parse(t.URL)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", t.URL, err)
	}
	if err = bc.AddInitScript(playwright.Script{Content: playwright.String("delete window.SharedWorker")}); err != nil {
		return nil, fmt.Errorf("disable shared workers: %w", err)
	}
	err = bc.Route("**/*", func(r playwright.Route) {
		u, err := url.Parse(r.Request().URL())
		switch {
		case err != nil || u.Host != page.Host:
			err = r.Continue()
		case u.Path == "/stream":
			err = r.Abort()
		case strings.HasPrefix(u.Path, "/api/"):
			key := u.RequestURI()
			body, ok := t.Fixture[key]
			if !ok {
				s.mu.Lock()
				s.miss[key] = true
				s.mu.Unlock()
				err = r.Fulfill(playwright.RouteFulfillOptions{Status: playwright.Int(404)})
				break
			}
			err = r.Fulfill(playwright.RouteFulfillOptions{Status: playwright.Int(200), ContentType: playwright.String("application/json"), Body: []byte(body)})
		default:
			err = r.Continue()
		}
		if err != nil {
			s.mu.Lock()
			s.errs = append(s.errs, err)
			s.mu.Unlock()
		}
	})
	if err != nil {
		return nil, fmt.Errorf("intercept requests: %w", err)
	}
	return s, nil
}
