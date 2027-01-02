package main

import (
	"testing"
	"testing/fstest"
)

func TestReadMemoryCap(t *testing.T) {
	const v2, v1 = "memory.max", "memory/memory.limit_in_bytes"
	for name, tc := range map[string]struct {
		files map[string]string
		want  int64
	}{
		"cgroup v2":         {map[string]string{v2: "536870912\n"}, 536870912},
		"cgroup v2, no cap": {map[string]string{v2: "max\n"}, 0},
		"cgroup v1":         {map[string]string{v1: "2147483648\n"}, 2147483648},
		// What v1 reports when there is no cap.
		"cgroup v1, no cap": {map[string]string{v1: "9223372036854771712\n"}, 0},
		"unreadable value":  {map[string]string{v2: "lots\n"}, 0},
		"missing files":     {nil, 0},
	} {
		t.Run(name, func(t *testing.T) {
			cgroup := fstest.MapFS{}
			for path, content := range tc.files {
				cgroup[path] = &fstest.MapFile{Data: []byte(content)}
			}

			if got := readMemoryCap(cgroup); got != tc.want {
				t.Errorf("readMemoryCap = %d, want %d", got, tc.want)
			}
		})
	}
}
