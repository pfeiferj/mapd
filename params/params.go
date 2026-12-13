// Package params reads and atomically replaces openpilot parameter files.
package params

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/pkg/errors"

	"github.com/gofrs/flock"
)

// ParamsPath is the directory containing persistent openpilot parameters.
var ParamsPath = "/data/params/d"

// GetBaseOpPath selects device map storage when available, otherwise the working directory.
func GetBaseOpPath() string {
	exists, err := Exists("/data/media/0")
	if err != nil {
		slog.Warn("could not check if /data/media/0 exists", "error", err)
	}
	if exists {
		return "/data/media/0/osm"
	}
	return "."
}

// Params
var (
	// MapdSettings is the path of the persistent settings parameter.
	MapdSettings = ParamPath("MapdSettings")
)

// Exists returns whether the given file or directory exists
func Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, errors.Wrap(err, "could not check param file stats")
}

// ParamPath resolves a parameter name relative to ParamsPath.
func ParamPath(name string) string {
	return filepath.Join(ParamsPath, name)
}

// GetParam reads the raw parameter bytes at path.
func GetParam(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// PutParam atomically replaces a parameter and syncs the containing directory.
func PutParam(path string, data []byte) error {
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".tmp_value_"+filepath.Base(path))
	if err != nil {
		return errors.Wrap(err, "could not create temp param file")
	}
	tmpName := file.Name()
	defer func() {
		if tmpName != "" {
			cleanupTempParam(file, tmpName)
		}
	}()

	_, err = file.Write(data)
	if err != nil {
		return errors.Wrap(err, "could not write data to temp param file")
	}

	err = file.Sync()
	if err != nil {
		return errors.Wrap(err, "could not fsync temp param file")
	}
	err = file.Close()
	file = nil
	if err != nil {
		return errors.Wrap(err, "could not close temp param file")
	}

	unlock, err := lockParams(dir)
	if err != nil {
		return err
	}
	defer unlock()

	err = os.Rename(tmpName, path)
	if err != nil {
		return errors.Wrap(err, "could not move temp param file to persistent location")
	}

	tmpName = ""
	return syncDirectory(dir)
}

func cleanupTempParam(file *os.File, path string) {
	if file != nil {
		if err := file.Close(); err != nil {
			slog.Warn("Failed to close temp param file", "error", err)
		}
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		slog.Warn("Failed to remove temp param file", "error", err)
	}
}

// RemoveParam removes a parameter, treating an absent file as already removed.
func RemoveParam(path string) error {
	dir := filepath.Dir(path)
	unlock, err := lockParams(dir)
	if err != nil {
		return err
	}
	defer unlock()

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return errors.Wrap(err, "could not remove param file")
	}

	return syncDirectory(dir)
}

func lockParams(dir string) (func(), error) {
	fileLock := flock.New(filepath.Join(filepath.Dir(dir), ".lock"), flock.SetPermissions(0o775))
	err := fileLock.Lock()
	if err != nil {
		return nil, errors.Wrap(err, "could not lock params directory")
	}

	unlock := func() {
		if err := fileLock.Unlock(); err != nil {
			slog.Error("could not unlock params directory", "error", err)
		}
	}
	return unlock, nil
}

func syncDirectory(dir string) error {
	directory, err := os.Open(dir)
	if err != nil {
		return errors.Wrap(err, "could not open params directory")
	}
	err = directory.Sync()
	closeErr := directory.Close()
	if err != nil {
		return errors.Wrap(err, "could not fsync params directory")
	}
	if closeErr != nil {
		return errors.Wrap(closeErr, "could not close params directory")
	}

	return nil
}
