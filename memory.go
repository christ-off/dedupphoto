package main

import (
	"io/fs"
	"strconv"
	"strings"
)

// readMemoryCap returns the memory cap in bytes of the container, from its
// cgroup folder (v2, then v1), or zero when there is none or it can't be read.
func readMemoryCap(cgroup fs.FS) int64 {
	for _, name := range []string{"memory.max", "memory/memory.limit_in_bytes"} {
		data, err := fs.ReadFile(cgroup, name)
		if err != nil {
			continue
		}
		limit, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
		if err != nil || limit < 0 {
			return 0 // "max" in v2
		}
		return limit
	}
	return 0
}
