package locate

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/O-Marsters-1997/parity/internal/manifest"
)

var componentRE = regexp.MustCompile(`data-component="([^"]+)"`)

// Location is a 1-based line in a file.
type Location struct {
	File string
	Line int
}

func Component(selector string) (string, bool) {
	sub := componentRE.FindStringSubmatch(selector)
	if sub == nil {
		return "", false
	}
	return sub[1], true
}

func Element(root, protoDir string, e manifest.Element) (app, proto []Location, err error) {
	if component := e.App; component != "" {
		if name, ok := Component(component); ok {
			component = name
		}
		if app, err = App(root, component); err != nil {
			return nil, nil, err
		}
	}
	if class := cmp.Or(e.Class, strings.TrimPrefix(e.Prototype, ".")); class != "" {
		if proto, err = Prototype(protoDir, class); err != nil {
			return nil, nil, err
		}
	}
	return app, proto, nil
}

// App returns every line under root containing data-component="<component>",
// skipping node_modules, dist and dot-directories.
func App(root, component string) ([]Location, error) {
	needle := fmt.Sprintf("data-component=%q", component)
	return scan(root, func(path string) bool { return true }, func(line string) bool {
		return strings.Contains(line, needle)
	}, func(name string) bool {
		return name == "node_modules" || name == "dist"
	})
}

// Prototype returns every selector line in *.css files under dir that names
// .<class>; .<class>-y and .<class>_y do not match.
func Prototype(dir, class string) ([]Location, error) {
	re := regexp.MustCompile(`\.` + regexp.QuoteMeta(class) + `($|[^\w-])`)
	return scan(dir, func(path string) bool { return filepath.Ext(path) == ".css" }, func(line string) bool {
		t := strings.TrimSpace(line)
		if sel, _, ok := strings.Cut(t, "{"); ok {
			return re.MatchString(sel)
		}
		return strings.HasSuffix(t, ",") && re.MatchString(t)
	}, func(string) bool { return false })
}

func scan(root string, wantFile func(string) bool, match func(string) bool, skipDir func(string) bool) ([]Location, error) {
	var hits []Location
	symlinkFollowingRoot := root + string(filepath.Separator)
	err := filepath.WalkDir(symlinkFollowingRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != symlinkFollowingRoot && (strings.HasPrefix(d.Name(), ".") || skipDir(d.Name())) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !wantFile(path) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if match(line) {
				hits = append(hits, Location{File: path, Line: i + 1})
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	return hits, nil
}
