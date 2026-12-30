package domain

// HistoryResult contains historical values grouped by topic.
type HistoryResult struct {
	// Total is the number of matching entries in Lynx; Count is the number returned.
	Total  int64           `json:"total"`
	Count  int             `json:"count"`
	Series []HistorySeries `json:"series"`
}

// HistorySeries contains the entries for one topic and the functions configured with it.
type HistorySeries struct {
	Topic     string            `json:"topic"`
	Functions []HistoryFunction `json:"functions"`
	Entries   []HistoryEntry    `json:"entries"`
}

// HistoryFunction identifies a function and the topic key, such as read, that configures a series topic.
type HistoryFunction struct {
	FunctionSummary

	Key string `json:"key"`
}

// HistoryEntry is one historical or aggregated value. Time is RFC 3339 in UTC.
type HistoryEntry struct {
	Time      string  `json:"time"`
	Value     float64 `json:"value"`
	Formatted string  `json:"formatted"`
}
