package cereal

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"pfeifer.dev/mapd/settings"
)

var installedQueueSizes = sync.OnceValue(func() queueSizes {
	return detectQueueSizes("/data/openpilot/cereal")
})

type queueSizes map[string]int64

func (sizes queueSizes) segmentSize(name string) int64 {
	if size := sizes[name]; size > 0 {
		return size
	}
	return settings.GetSegmentSize(name)
}

var (
	// Require both decimation and queue size: legacy headers end at decimation.
	headerService = regexp.MustCompile(`(?m)^\s*\{\s*"(\w+)"\s*,\s*\{\s*"(\w+)"\s*,\s*(?:true|false)\s*,\s*[\d.]+\s*,\s*-?\d+\s*,\s*(\d+)\s*\}\s*\}`)
	queueClass    = regexp.MustCompile(`(?m)^class QueueSize\b[^\n]*:\s*\n((?:[ \t]+[^\n]*\n|\n)*)`)
	queueMember   = regexp.MustCompile(`(?m)^[ \t]+(\w+)\s*=\s*([^#\n]+)`)
	queueDefault  = regexp.MustCompile(`\bqueue_size\s*(?::\s*QueueSize)?\s*=\s*([^,)\n]+)`)
	pythonService = regexp.MustCompile(`(?m)^\s*["'](\w+)["']\s*:\s*\(\s*(?:True|False)\s*,\s*([^()#]+)\)\s*,?\s*$`)
)

func detectQueueSizes(dir string) queueSizes {
	sizes := make(queueSizes)
	if data, err := os.ReadFile(filepath.Join(dir, "services.py")); err == nil {
		parseServiceTuples(string(data), sizes)
	}
	// Prefer the resolved byte counts compiled into openpilot's native clients.
	if data, err := os.ReadFile(filepath.Join(dir, "services.h")); err == nil {
		for _, m := range headerService.FindAllStringSubmatch(string(data), -1) {
			if size := sizeProduct(m[3]); m[1] == m[2] && size > 0 {
				sizes[m[1]] = size
			}
		}
	}
	return sizes
}

func parseServiceTuples(source string, sizes queueSizes) {
	source = regexp.MustCompile(`#[^\n]*`).ReplaceAllString(source, "") + "\n"
	members := make(map[string]int64)
	if class := queueClass.FindStringSubmatch(source); class != nil {
		for _, m := range queueMember.FindAllStringSubmatch(class[1], -1) {
			members["QueueSize."+m[1]] = sizeProduct(m[2])
		}
	}
	var defaultExpr string
	if m := queueDefault.FindStringSubmatch(source); m != nil {
		defaultExpr = m[1]
	}
	for _, m := range pythonService.FindAllStringSubmatch(source, -1) {
		// After should_log: frequency, optional decimation, optional queue size.
		fields := strings.Split(strings.TrimSuffix(strings.TrimSpace(m[2]), ","), ",")
		expr := defaultExpr
		switch len(fields) {
		case 1, 2:
		case 3:
			expr = fields[2]
		default:
			continue
		}
		size, ok := members[strings.TrimSpace(expr)]
		if !ok {
			size = sizeProduct(expr)
		}
		if size > 0 {
			sizes[m[1]] = size
		}
	}
}

// Accept integer byte counts and products like 250 * 1024 without running Python.
func sizeProduct(expr string) int64 {
	size := int64(1)
	for factor := range strings.SplitSeq(expr, "*") {
		n, err := strconv.ParseInt(strings.TrimSpace(factor), 10, 64)
		if err != nil || n <= 0 || size > math.MaxInt64/n {
			return 0
		}
		size *= n
	}
	return size
}
