package history

import (
	"sort"
	"strconv"
)

type CommandUsageSnapshot struct {
	Entries map[string]CommandUsage
	Order   []string
}

func jsObjectOrder(keys []string) []string {
	keys = append([]string(nil), keys...)
	index := func(key string) (uint64, bool) {
		n, err := strconv.ParseUint(key, 10, 32)
		return n, err == nil && n < 4294967295 && strconv.FormatUint(n, 10) == key
	}
	sort.SliceStable(keys, func(i, j int) bool {
		a, aIndex := index(keys[i])
		b, bIndex := index(keys[j])
		if aIndex != bIndex {
			return aIndex
		}
		return aIndex && a < b
	})
	return keys
}
