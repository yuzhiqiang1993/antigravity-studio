package model

import (
	"strconv"
	"strings"
)

// IsNewer 判断 remote 是否比 current 新（SemVer 宽松比较）。
//
// 按数值段比较，缺省段视为 0，正式版视为比同主版本的预发布版更新。
func IsNewer(remote, current string) bool {
	remoteMain, remotePre := splitSemverPrerelease(remote)
	currentMain, currentPre := splitSemverPrerelease(current)

	remoteParts := parseSemverParts(remoteMain)
	currentParts := parseSemverParts(currentMain)
	length := max(len(remoteParts), len(currentParts))
	for i := 0; i < length; i++ {
		var r, c int
		if i < len(remoteParts) {
			r = remoteParts[i]
		}
		if i < len(currentParts) {
			c = currentParts[i]
		}
		if r != c {
			return r > c
		}
	}
	if remotePre == "" && currentPre != "" {
		return true
	}
	if remotePre != "" && currentPre == "" {
		return false
	}
	return remotePre > currentPre
}

func splitSemverPrerelease(version string) (main, pre string) {
	trimmed := strings.TrimSpace(version)
	trimmed = strings.TrimPrefix(trimmed, "v")
	trimmed = strings.TrimPrefix(trimmed, "V")
	if idx := strings.IndexAny(trimmed, "-+"); idx >= 0 {
		return trimmed[:idx], trimmed[idx+1:]
	}
	return trimmed, ""
}

func parseSemverParts(main string) []int {
	segments := strings.Split(main, ".")
	parts := make([]int, 0, len(segments))
	for _, segment := range segments {
		digits := strings.Builder{}
		for _, ch := range segment {
			if ch < '0' || ch > '9' {
				break
			}
			digits.WriteRune(ch)
		}
		value, _ := strconv.Atoi(digits.String())
		parts = append(parts, value)
	}
	return parts
}
