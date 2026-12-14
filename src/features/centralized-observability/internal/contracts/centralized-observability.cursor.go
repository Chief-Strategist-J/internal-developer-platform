/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY LOG CURSOR (AP-50, API-INV-29)

 1. Role:
    - Position of the last delivered log row: the fixed window, its (timestamp, entry key) sort key and how many rows of that timestamp were already delivered.
 2. Invariants:
    - Rows sort by (timestamp, key) descending; the key is a hash of stream labels, timestamp and line, so rows with equal timestamps keep a total order.
    - The position travels inside the signed middleware cursor, which also binds tenant and filters.
    - Zero inline comments below this header.
*/
package contracts

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const positionParts = 5

func (p LogPosition) Encode() string {
	return fmt.Sprintf("%d.%d.%d.%s.%d", p.FromNanos, p.ToNanos, p.LastNanos, p.LastKey, p.Skip)
}

func parseNanos(raw string) (int64, bool) {
	n, err := strconv.ParseInt(raw, 10, 64)
	return n, err == nil && n >= 0
}

func ParseLogPosition(raw string) (LogPosition, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != positionParts {
		return LogPosition{}, ErrCursor
	}
	from, okFrom := parseNanos(parts[0])
	to, okTo := parseNanos(parts[1])
	last, okLast := parseNanos(parts[2])
	skip, okSkip := parseNanos(parts[4])
	pos := LogPosition{FromNanos: from, ToNanos: to, LastNanos: last, LastKey: parts[3], Skip: int(skip)}
	if !okFrom || !okTo || !okLast || !okSkip || skip > math.MaxInt32 || from >= to || last < from || last >= to || !isLowerHex(pos.LastKey, RecordKeyLength) {
		return LogPosition{}, ErrCursor
	}
	return pos, nil
}

func (p LogPosition) Before(nanos int64, key string) bool {
	return nanos < p.LastNanos || (nanos == p.LastNanos && key < p.LastKey)
}
