package check_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/O-Marsters-1997/parity/internal/check"
	"github.com/O-Marsters-1997/parity/internal/manifest"
)

func TestRun_appURLOverridesManifest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "design", "prototype"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "url"), []byte(srv.URL+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mf := manifest.Manifest{
		Parity: manifest.Settings{Prototype: "design/prototype", AppURL: "http://127.0.0.1:1", Widths: []int{800}},
		Pairs: []manifest.Pair{{ID: "home", Prototype: "home.html", Elements: []manifest.Element{
			{Name: "btn", Prototype: ".btn", App: `[data-component="Button"]`},
		}}},
	}

	tests := []struct {
		name, appURL string
		wantCode     int
	}{
		{"manifest url is used without the flag", "", check.ExitSetup},
		{"http url overrides the manifest", srv.URL, check.ExitPass},
		{"file url overrides the manifest", "file:url", check.ExitPass},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _ := check.Run(context.Background(), check.Options{
				Root: root, Manifest: mf, AppURL: tt.appURL, Out: io.Discard,
				Measurer: fakeMeasurer{protoButton, protoButton},
			})
			if code != tt.wantCode {
				t.Errorf("Run = %d, want %d", code, tt.wantCode)
			}
		})
	}
}
