package commands

import (
	"strconv"
	"strings"
)

func fuzzySearch(arr []string, searchStr string) []string {
	var result []string
	for _, str := range arr {
		if strings.Contains(str, searchStr) {
			result = append(result, str)
		}
	}
	return result
}

func compactCount(n int64) string {
	if n < 1000 {
		return strconv.FormatInt(n, 10)
	}
	value := float64(n)
	unit := 0
	for value >= 999.995 && unit < 3 {
		value /= 1000
		unit++
	}
	return strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(value, 'f', 2, 64), "0"), ".") + []string{"", "K", "M", "B"}[unit]
}

func withStats(text, stats string) string {
	stats = "`" + stats + "`"
	text = strings.TrimSpace(text)
	if text == "" {
		return stats
	}
	if len(text) > 4000 {
		text = strings.ToValidUTF8(text[:3997], "") + "…"
	}
	return text + "\n\n" + stats
}
