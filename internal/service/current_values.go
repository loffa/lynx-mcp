package service

import (
	"fmt"
	"maps"
	"slices"
	"time"

	lynx "github.com/IoTOpen/go-lynx"

	"lynx-mcp/internal/domain"
)

// GetCurrentValues retrieves the latest status for each configured topic on the requested functions.
func (s *Service) GetCurrentValues(installationID int64, functionIDs []int64) (*domain.CurrentValuesResult, error) {
	if installationID <= 0 {
		return nil, fmt.Errorf("installation_id must be greater than zero")
	}

	functions, err := s.loadFunctionTopics(installationID, functionIDs)
	if err != nil {
		return nil, err
	}

	status, err := s.V2Client.Status(installationID, functions.uniqueTopics())
	if err != nil {
		return nil, fmt.Errorf("load current values in installation %d: %w", installationID, err)
	}

	statuses := status.Map()
	result := &domain.CurrentValuesResult{
		Functions: make([]domain.CurrentValueResult, len(functions)),
	}

	now := s.now()

	for i, function := range functions {
		result.Functions[i] = function.currentValueResult(statuses, now)
	}

	return result, nil
}

func (f functionTopics) currentValueResult(statuses map[string]*lynx.LogEntry, now time.Time) domain.CurrentValueResult {
	result := domain.CurrentValueResult{
		Function: f.function,
		Topics:   make([]domain.CurrentValueTopic, len(f.topics)),
	}

	for i, key := range slices.Sorted(maps.Keys(f.topics)) {
		topic := f.topics[key]
		status := statuses[topic]
		result.Topics[i] = domain.CurrentValueTopic{
			Key:    key,
			Topic:  topic,
			Status: status,
		}

		if status == nil {
			continue
		}

		age := max(int64(now.Sub(status.Time()).Seconds()), 0)
		result.Topics[i].Formatted = formatValue(f.function, key, status.Value)
		result.Topics[i].Time = formatTimestamp(status.Timestamp)
		result.Topics[i].AgeSeconds = &age
	}

	return result
}
