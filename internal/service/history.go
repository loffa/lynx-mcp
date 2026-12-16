package service

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/IoTOpen/go-lynx"

	"lynx-mcp/internal/domain"
)

// GetHistory retrieves history for the requested functions, or the installation when no IDs are supplied.
func (s *Service) GetHistory(installationID int64, functionIDs []int64, options lynx.LogOptionsV3) (*domain.HistoryResult, error) {
	if installationID <= 0 {
		return nil, fmt.Errorf("installation_id must be greater than zero")
	}

	if options.Limit < 0 || options.Limit > 10_000 {
		return nil, fmt.Errorf("limit must be between 1 and %d", 10_000)
	}

	var functions functionTopicList

	if len(functionIDs) > 0 {
		var err error

		functions, err = s.loadFunctionTopics(installationID, functionIDs)
		if err != nil {
			return nil, err
		}

		options.TopicFilter = functions.uniqueTopics()
	} else {
		// All functions are loaded to name the functions behind each topic in the installation.
		all, err := s.V2Client.GetFunctions(installationID, lynx.Filter{})
		if err != nil {
			return nil, fmt.Errorf("load functions in installation %d: %w", installationID, err)
		}

		for _, function := range all {
			functions = append(functions, functionTopics{function: function, topics: allFunctionTopics(function)})
		}
	}

	log, err := s.V3Client.Log(installationID, &options)
	if err != nil {
		return nil, fmt.Errorf("load history in installation %d: %w", installationID, err)
	}

	return functions.historyResult(log), nil
}

type historyTopicFunction struct {
	function *lynx.Function
	topicKey string
}

// historyResult groups entries by topic, keeping the Lynx order within each topic.
func (functions functionTopicList) historyResult(log *lynx.V3Log) *domain.HistoryResult {
	byTopic := make(map[string][]historyTopicFunction)

	for _, function := range functions {
		for _, key := range slices.Sorted(maps.Keys(function.topics)) {
			topic := function.topics[key]
			byTopic[topic] = append(byTopic[topic], historyTopicFunction{function: function.function, topicKey: key})
		}
	}

	for _, matches := range byTopic {
		slices.SortStableFunc(matches, func(a, b historyTopicFunction) int {
			return cmp.Compare(a.function.ID, b.function.ID)
		})
	}

	result := &domain.HistoryResult{Total: log.Total, Count: len(log.Data), Series: make([]domain.HistorySeries, 0)}
	seriesIndex := make(map[string]int)

	for _, entry := range log.Data {
		index, ok := seriesIndex[entry.Topic]
		if !ok {
			index = len(result.Series)
			seriesIndex[entry.Topic] = index
			result.Series = append(result.Series, newHistorySeries(entry.Topic, byTopic[entry.Topic]))
		}

		// The first function using the topic decides formatting; a topic without one is a plain number.
		formatted := strconv.FormatFloat(entry.Value, 'f', -1, 64)
		if matches := byTopic[entry.Topic]; len(matches) > 0 {
			formatted = formatValue(matches[0].function, matches[0].topicKey, entry.Value)
		}

		result.Series[index].Entries = append(result.Series[index].Entries, domain.HistoryEntry{
			Time:      formatTimestamp(entry.Timestamp),
			Value:     entry.Value,
			Formatted: formatted,
		})
	}

	slices.SortFunc(result.Series, func(a, b domain.HistorySeries) int {
		return strings.Compare(a.Topic, b.Topic)
	})

	return result
}

func newHistorySeries(topic string, matches []historyTopicFunction) domain.HistorySeries {
	series := domain.HistorySeries{
		Topic:     topic,
		Functions: make([]domain.HistoryFunction, len(matches)),
		Entries:   make([]domain.HistoryEntry, 0),
	}

	for i, match := range matches {
		series.Functions[i] = domain.HistoryFunction{
			FunctionSummary: summarizeFunction(match.function),
			Key:             match.topicKey,
		}
	}

	return series
}
