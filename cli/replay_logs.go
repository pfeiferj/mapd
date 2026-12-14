package cli

import (
	"bufio"
	"cmp"
	"compress/bzip2"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"capnproto.org/go/capnp/v3"
	"github.com/klauspost/compress/zstd"
	"pfeifer.dev/mapd/cereal/log"
)

// Device directories are <route>--<number>; exported routes use <route>/<number>.
func segmentID(dir string) (string, int, bool) {
	name := filepath.Base(dir)
	route := filepath.Dir(dir)
	if i := strings.LastIndex(name, "--"); i >= 0 {
		route, name = filepath.Join(route, name[:i]), name[i+2:]
	}
	n, err := strconv.Atoi(name)
	return route, n, err == nil && n >= 0
}

func segmentLog(dir, kind string) string {
	for _, name := range []string{"rlog", "qlog"} {
		if kind != autoLog && name != kind {
			continue
		}
		for _, suffix := range []string{".zst", ".bz2", ""} {
			path := filepath.Join(dir, name+suffix)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				return path
			}
		}
	}
	return ""
}

func replayFiles(paths []string, kind string) ([]string, error) {
	if kind != autoLog && kind != "rlog" && kind != "qlog" {
		return nil, fmt.Errorf("expected --log auto, rlog or qlog")
	}
	var files []string
	for _, path := range paths {
		found, err := logsAt(path, kind)
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("provide a route directory, segment directories or log files")
	}
	return files, orderSegments(files)
}

func logsAt(path, kind string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode().IsRegular() {
		return []string{path}, nil
	}
	if file := segmentLog(path, kind); file != "" {
		return []string{file}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		dir := filepath.Join(path, entry.Name())
		if _, _, ok := segmentID(dir); ok && entry.IsDir() {
			if file := segmentLog(dir, kind); file != "" {
				files = append(files, file)
			}
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s: no matching logs", path)
	}
	return files, nil
}

func orderSegments(files []string) error {
	segments := make(map[int]string)
	var route string
	for _, file := range files {
		r, n, ok := segmentID(filepath.Dir(file))
		if !ok {
			continue
		}
		if route != "" && r != route {
			return fmt.Errorf("multiple routes: select one with <route>--*")
		}
		if segments[n] != "" {
			return fmt.Errorf("multiple logs selected for segment %d", n)
		}
		route, segments[n] = r, file
	}
	if len(segments) == len(files) {
		slices.SortFunc(files, func(a, b string) int {
			_, i, _ := segmentID(filepath.Dir(a))
			_, j, _ := segmentID(filepath.Dir(b))
			return cmp.Compare(i, j)
		})
	}
	return nil
}

func readSegment(ctx context.Context, path string) ([]log.Event, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	buf := bufio.NewReader(file)
	magic, _ := buf.Peek(4)
	var src io.Reader = buf
	switch {
	case string(magic) == "\x28\xb5\x2f\xfd" || strings.HasSuffix(path, ".zst"):
		z, err := zstd.NewReader(buf, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(128<<20))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		src = z
	case strings.HasPrefix(string(magic), "BZh") || strings.HasSuffix(path, ".bz2"):
		src = bzip2.NewReader(buf)
	}
	return decodeEvents(ctx, src)
}

func decodeEvents(ctx context.Context, src io.Reader) ([]log.Event, error) {
	decoder := capnp.NewDecoder(src)
	var events []log.Event
	for ctx.Err() == nil {
		msg, err := decoder.Decode()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		e, err := log.ReadRootEvent(msg)
		if err != nil {
			return nil, err
		}
		switch e.Which() {
		case log.Event_Which_carState, log.Event_Which_gpsLocation, log.Event_Which_gpsLocationExternal,
			log.Event_Which_modelV2, log.Event_Which_selfdriveState, log.Event_Which_mapdOut, log.Event_Which_mapdExtendedOut:
			if e.Valid() {
				events = append(events, e)
				continue
			}
		}
		msg.Release()
	}
	// loggerd drains different services in batches, not timestamp order.
	slices.SortStableFunc(events, func(a, b log.Event) int { return cmp.Compare(a.LogMonoTime(), b.LogMonoTime()) })
	return events, ctx.Err()
}
