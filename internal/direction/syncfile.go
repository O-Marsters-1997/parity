package direction

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const SyncTrailer = "Design-Sync"

type SyncFile struct {
	AppRepo string `toml:"app_repo"`
	AppPath string `toml:"app_path"`
	AppRef  string `toml:"app_ref"`
	Label   string `toml:"label"`
}

func ReadSyncFile(protoDir string) (f SyncFile, ok bool, err error) {
	path := filepath.Join(protoDir, "design-sync.toml")
	if _, err := toml.DecodeFile(path, &f); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return SyncFile{}, false, nil
		}
		return SyncFile{}, false, fmt.Errorf("read sync file %s: %w", path, err)
	}
	return f, true, nil
}
