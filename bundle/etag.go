package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const maxIfNoneMatch = 1 << 10

func ETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func ETagMatches(ifNoneMatch, etag string) bool {
	if len(ifNoneMatch) > maxIfNoneMatch {
		return false
	}
	if strings.TrimSpace(ifNoneMatch) == "*" {
		return true
	}
	for tag := range strings.SplitSeq(ifNoneMatch, ",") {
		if strings.TrimPrefix(strings.TrimSpace(tag), "W/") == etag {
			return true
		}
	}
	return false
}
