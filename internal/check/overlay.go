package check

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/O-Marsters-1997/parity/internal/compare"
)

const (
	overlayGap     = 16
	overlayOutline = 3
)

var overlayColour = color.RGBA{R: 255, A: 255}

func flaggedBoxes(s compare.Snapshot, names map[string]bool) []image.Rectangle {
	var out []image.Rectangle
	for name := range names {
		ns := s.Instances[name]
		if len(ns) == 0 && s.Nodes[name].Found {
			ns = []compare.Node{s.Nodes[name]}
		}
		for _, n := range ns {
			top, l1 := px(n.Props[compare.PropTop])
			left, l2 := px(n.Props[compare.PropLeft])
			w, l3 := px(n.Props[compare.PropWidth])
			h, l4 := px(n.Props[compare.PropHeight])
			if l1 && l2 && l3 && l4 {
				out = append(out, image.Rect(int(math.Round(left)), int(math.Round(top)), int(math.Round(left+w)), int(math.Round(top+h))))
			}
		}
	}
	return out
}

func px(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 64)
	return f, err == nil
}

func flaggedNames(res compare.Result) map[string]bool {
	names := map[string]bool{}
	for _, m := range res.Mismatches {
		names[m.Element] = true
	}
	for _, m := range res.Missing {
		names[m.Element] = true
	}
	return names
}

func writeOverlay(appPath, protoPath, outPath string, appBoxes, protoBoxes []image.Rectangle) (err error) {
	app, err := readPNG(appPath)
	if err != nil {
		return err
	}
	proto, err := readPNG(protoPath)
	if err != nil {
		return err
	}
	ab, pb := app.Bounds(), proto.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, ab.Dx()+overlayGap+pb.Dx(), max(ab.Dy(), pb.Dy())))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(0, 0, ab.Dx(), ab.Dy()), app, ab.Min, draw.Src)
	protoOrigin := image.Pt(ab.Dx()+overlayGap, 0)
	draw.Draw(canvas, image.Rectangle{Min: protoOrigin, Max: protoOrigin.Add(pb.Size())}, proto, pb.Min, draw.Src)
	for _, b := range appBoxes {
		outline(canvas, b)
	}
	for _, b := range protoBoxes {
		outline(canvas, b.Add(protoOrigin))
	}
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create overlay: %w", err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close overlay: %w", cerr))
		}
	}()
	if err := png.Encode(f, canvas); err != nil {
		return fmt.Errorf("encode overlay: %w", err)
	}
	return nil
}

func outline(dst draw.Image, b image.Rectangle) {
	t := overlayOutline
	for _, edge := range []image.Rectangle{
		{Min: b.Min, Max: image.Pt(b.Max.X, b.Min.Y+t)},
		{Min: image.Pt(b.Min.X, b.Max.Y-t), Max: b.Max},
		{Min: b.Min, Max: image.Pt(b.Min.X+t, b.Max.Y)},
		{Min: image.Pt(b.Max.X-t, b.Min.Y), Max: b.Max},
	} {
		draw.Draw(dst, edge.Intersect(dst.Bounds()), image.NewUniform(overlayColour), image.Point{}, draw.Src)
	}
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open screenshot: %w", err)
	}
	img, err := png.Decode(f)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("decode %s: %w", path, err), f.Close())
	}
	return img, f.Close()
}
