package check

import (
	"cmp"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	gocmp "github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/parity/internal/compare"
)

func writeBlank(t *testing.T, path string, w, h int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWriteOverlay(t *testing.T) {
	dir := t.TempDir()
	app, proto, out := filepath.Join(dir, "a.png"), filepath.Join(dir, "p.png"), filepath.Join(dir, "o.png")
	writeBlank(t, app, 40, 30)
	writeBlank(t, proto, 40, 20)
	if err := writeOverlay(app, proto, out, []image.Rectangle{image.Rect(2, 2, 20, 20)}, []image.Rectangle{image.Rect(2, 2, 20, 10)}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.Bounds(), image.Rect(0, 0, 40+overlayGap+40, 30); got != want {
		t.Errorf("overlay bounds = %v, want %v", got, want)
	}
	for name, at := range map[string]image.Point{"app outline": {2, 5}, "prototype outline": {40 + overlayGap + 2, 5}} {
		if got := color.NRGBAModel.Convert(img.At(at.X, at.Y)); got != color.Color(color.NRGBA{R: 255, A: 255}) {
			t.Errorf("%s pixel %v = %v, want %v", name, at, got, overlayColour)
		}
	}
	if got := color.NRGBAModel.Convert(img.At(10, 10)); got == color.Color(color.NRGBA{R: 255, A: 255}) {
		t.Errorf("pixel inside the box = %v, want it left unmarked", got)
	}
}

func TestFlaggedBoxes(t *testing.T) {
	box := func(top, left, w, h string) compare.Node {
		return compare.Node{Found: true, Props: map[compare.Property]string{
			compare.PropTop: top, compare.PropLeft: left, compare.PropWidth: w, compare.PropHeight: h,
		}}
	}
	snap := compare.Snapshot{
		Nodes:     map[string]compare.Node{"a": box("1px", "2px", "3px", "4px"), "b": box("9px", "9px", "9px", "9px")},
		Instances: map[string][]compare.Node{"c": {box("0px", "0px", "5px", "5px"), box("10px", "0px", "5px", "5px")}},
	}
	got := flaggedBoxes(snap, map[string]bool{"a": true, "c": true})
	slices.SortFunc(got, func(x, y image.Rectangle) int { return cmp.Compare(x.Min.Y, y.Min.Y) })
	want := []image.Rectangle{image.Rect(0, 0, 5, 5), image.Rect(2, 1, 5, 5), image.Rect(0, 10, 5, 15)}
	if diff := gocmp.Diff(want, got); diff != "" {
		t.Errorf("flaggedBoxes (-want +got):\n%s", diff)
	}
}
