// Package expiry parses the --expiry flag value accepted by drctl subcommands.
package expiry

import (
	"fmt"
	"strconv"
	"time"
)

// Parse accepts either a Go duration string (e.g. "30m", "1h", "2h30m") or a
// Unix timestamp integer string (e.g. "1735689600") and returns the
// corresponding Unix timestamp.
//
// Detection order:
//  1. Try time.ParseDuration — succeeds for strings like "30m".
//  2. Fall through to strconv.ParseInt for bare integers.
//
// A numeric value below 1_000_000_000 is rejected with a hint, because it
// is too small to be a valid Unix timestamp and the user likely intended a
// duration string (e.g. "3600" → should be "1h").
func Parse(s string) (int64, error) {
	if d, err := time.ParseDuration(s); err == nil {
		if d <= 0 {
			return 0, fmt.Errorf("expiry duration %q must be positive", s)
		}
		return time.Now().Add(d).Unix(), nil
	}

	ts, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("expiry %q: not a valid Go duration (e.g. \"30m\") or Unix timestamp", s)
	}
	if ts < 1_000_000_000 {
		return 0, fmt.Errorf("expiry %q looks like a raw integer but is too small to be a Unix timestamp; use a duration like \"30m\" or a timestamp >= 2001", s)
	}
	return ts, nil
}
