package domain

import "github.com/IoTOpen/go-lynx"

// CurrentValueResult associates a function with the latest values for its configured topics.
type CurrentValueResult struct {
	Function *lynx.Function      `json:"function"`
	Topics   []CurrentValueTopic `json:"topics"`
}

// CurrentValuesResult contains the current topic values for the requested functions.
type CurrentValuesResult struct {
	Functions []CurrentValueResult `json:"functions"`
}

// CurrentValueTopic identifies a configured topic and its latest status, if available. A topic
// that has never reported has a null status and no formatted, time, or age_seconds.
type CurrentValueTopic struct {
	Key    string         `json:"key"`
	Topic  string         `json:"topic"`
	Status *lynx.LogEntry `json:"status"`
	// Formatted is the value as shown to people, with its unit or state name.
	Formatted string `json:"formatted,omitempty"`
	// Time is the status timestamp in RFC 3339, UTC.
	Time       string `json:"time,omitempty"`
	AgeSeconds *int64 `json:"age_seconds,omitempty"`
}
