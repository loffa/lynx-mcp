package service

import (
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
