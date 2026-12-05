package bundle

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"

	"github.com/popcan-app/contracts/id"
)

const CohortBuckets = 10000

func Cohort(popID, flagKey string) int {
	h := sha256.New()
	if pub, err := id.DecodeID(popID); err == nil {
		h.Write(pub)
	} else {
		h.Write([]byte(strings.ToLower(popID)))
	}
	h.Write([]byte{'\n'})
	h.Write([]byte(flagKey))
	sum := h.Sum(nil)
	return int(binary.BigEndian.Uint64(sum[:8]) % CohortBuckets)
}

func (f Flag) Enabled(popID string) bool {
	c := Cohort(popID, f.Key)
	if c < f.Rollout*(CohortBuckets/100) {
		return true
	}
	for _, r := range f.Cohorts {
		if c >= r.From && c <= r.To {
			return true
		}
	}
	return false
}
