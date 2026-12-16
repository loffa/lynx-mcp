package service

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	lynx "github.com/IoTOpen/go-lynx"
)

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}

	return time.Now()
}

// formatTimestamp converts a Lynx Unix timestamp in seconds to RFC 3339 in UTC.
func formatTimestamp(timestamp float64) string {
	return logEntryTime(timestamp).UTC().Format(time.RFC3339)
}

func logEntryTime(timestamp float64) time.Time {
	entry := lynx.LogEntry{Timestamp: timestamp}

	return entry.Time()
}

// formatValue follows the rules of lynx.Function.FormatValue, but prints plain numbers without
// padding zeros, picks matching states deterministically, and ignores broken format strings.
func formatValue(function *lynx.Function, topicKey string, value float64) string {
	key := strings.TrimPrefix(topicKey, "topic_")
	number := strconv.FormatFloat(value, 'f', -1, 64)
	unit := function.Meta["unit"]

	withUnit := number
	if unit != "" {
		withUnit = number + " " + unit
	}

	for _, formatKey := range []string{"format_" + key, "format"} {
		format := function.Meta[formatKey]
		if format == "" {
			continue
		}

		// Customers write format strings by hand; a wrong verb or a missing one yields "%!" errors.
		if formatted := fmt.Sprintf(format, value); !strings.Contains(formatted, "%!") {
			return formatted
		}

		return withUnit
	}

	if unit != "" {
		return withUnit
	}

	for _, metaKey := range slices.Sorted(maps.Keys(function.Meta)) {
		state, ok := strings.CutPrefix(metaKey, "state_")
		if !ok {
			continue
		}

		stateValue, err := strconv.ParseFloat(function.Meta[metaKey], 64)
		if err != nil || stateValue != value {
			continue
		}

		if text := function.Meta["text_"+state]; text != "" {
			return text
		}

		return state
	}

	return number
}
