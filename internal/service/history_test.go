package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/IoTOpen/go-lynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lynx-mcp/internal/domain"
)

func TestService_GetHistory(t *testing.T) {
	t.Parallel()

	log := &lynx.V3Log{
		Total:    1,
		LastTime: 1_700_000_000,
		Count:    1,
		Data: []lynx.LogEntry{
			{Topic: "sensor/temperature", Value: 21.5, Timestamp: 1_700_000_000},
		},
	}
	options := lynx.LogOptionsV3{
		Limit:        50,
		Offset:       10,
		From:         time.Unix(1_699_000_000, 0).UTC(),
		To:           time.Unix(1_700_000_000, 0).UTC(),
		Order:        lynx.LogOrderAsc,
		TopicFilter:  []string{"existing/topic"},
		AggrMethod:   "mean",
		AggrInterval: time.Hour,
	}
	filteredOptions := options
	unmatched := &domain.HistoryResult{Total: 1, Count: 1, Series: []domain.HistorySeries{{
		Topic: "sensor/temperature", Functions: []domain.HistoryFunction{},
		Entries: []domain.HistoryEntry{{Time: formatTimestamp(1_700_000_000), Value: 21.5, Formatted: "21.5"}},
	}}}
	matched := &domain.HistoryResult{Total: 1, Count: 1, Series: []domain.HistorySeries{{
		Topic: "sensor/temperature",
		Functions: []domain.HistoryFunction{
			{FunctionSummary: domain.FunctionSummary{ID: 1, Name: "Temperature"}, Key: "read"},
			{FunctionSummary: domain.FunctionSummary{ID: 1, Name: "Temperature"}, Key: "write"},
		},
		Entries: []domain.HistoryEntry{{Time: formatTimestamp(1_700_000_000), Value: 21.5, Formatted: "21.500000°C"}},
	}}}
	filteredOptions.TopicFilter = []string{"sensor/humidity", "sensor/temperature"}

	tests := map[string]struct {
		givenInstallationID   int64
		givenFunctionIDs      []int64
		givenOptions          lynx.LogOptionsV3
		givenFunctions        lynx.FunctionList
		givenFunctionsErr     error
		givenLogErr           error
		wantResult            *domain.HistoryResult
		wantOptions           lynx.LogOptionsV3
		wantErr               bool
		wantGetFunctionsCalls int
		wantLogCalls          int
	}{
		"zero installation ID fails before calling clients": {
			givenInstallationID: 0,
			wantErr:             true,
		},
		"negative installation ID fails before calling clients": {
			givenInstallationID: -1,
			wantErr:             true,
		},
		"negative limit fails before calling clients": {
			givenInstallationID: 42,
			givenOptions:        lynx.LogOptionsV3{Limit: -1},
			wantErr:             true,
		},
		"limit above maximum fails before calling clients": {
			givenInstallationID: 42,
			givenOptions:        lynx.LogOptionsV3{Limit: 10_001},
			wantErr:             true,
		},
		"zero options are passed through for client defaults": {
			givenInstallationID:   42,
			wantResult:            unmatched,
			wantGetFunctionsCalls: 1,
			wantLogCalls:          1,
		},
		"maximum limit is accepted": {
			givenInstallationID:   42,
			givenOptions:          lynx.LogOptionsV3{Limit: 10_000},
			wantResult:            unmatched,
			wantOptions:           lynx.LogOptionsV3{Limit: 10_000},
			wantGetFunctionsCalls: 1,
			wantLogCalls:          1,
		},
		"installation history preserves supplied options": {
			givenInstallationID:   42,
			givenOptions:          options,
			wantResult:            unmatched,
			wantOptions:           options,
			wantGetFunctionsCalls: 1,
			wantLogCalls:          1,
		},
		"installation history names functions using each topic": {
			givenInstallationID: 42,
			givenOptions:        options,
			givenFunctions: lynx.FunctionList{
				{ID: 2, Meta: lynx.Meta{"topic_read": "sensor/humidity"}},
				{ID: 1, Meta: lynx.Meta{
					"name": "Temperature", "unit": "°C", "topic_read": "sensor/temperature", "topic_write": "sensor/temperature",
				}},
			},
			wantResult:            matched,
			wantOptions:           options,
			wantGetFunctionsCalls: 1,
			wantLogCalls:          1,
		},
		"installation function loading error prevents loading history": {
			givenInstallationID:   42,
			givenFunctionsErr:     fmt.Errorf("mock error"),
			wantErr:               true,
			wantGetFunctionsCalls: 1,
		},
		"function topics replace the filter and preserve other options": {
			givenInstallationID: 42,
			givenFunctionIDs:    []int64{2, 1, 2},
			givenOptions:        options,
			givenFunctions: lynx.FunctionList{
				{ID: 1, Meta: lynx.Meta{
					"name": "Temperature", "unit": "°C", "topic_read": "sensor/temperature", "topic_write": "sensor/temperature",
				}},
				{ID: 2, Meta: lynx.Meta{"topic_read": "sensor/humidity"}},
				{ID: 3, Meta: lynx.Meta{"topic_read": "unrelated/topic"}},
			},
			wantResult:            matched,
			wantOptions:           filteredOptions,
			wantGetFunctionsCalls: 1,
			wantLogCalls:          1,
		},
		"invalid function ID fails before calling clients": {
			givenInstallationID: 42,
			givenFunctionIDs:    []int64{0},
			wantErr:             true,
		},
		"function loading error prevents loading history": {
			givenInstallationID:   42,
			givenFunctionIDs:      []int64{1},
			givenFunctionsErr:     fmt.Errorf("mock error"),
			wantErr:               true,
			wantGetFunctionsCalls: 1,
		},
		"log client error is returned without a result": {
			givenInstallationID:   42,
			givenOptions:          options,
			givenLogErr:           fmt.Errorf("mock error"),
			wantOptions:           options,
			wantErr:               true,
			wantGetFunctionsCalls: 1,
			wantLogCalls:          1,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			v2 := &v2ClientMock{
				GetFunctionsFunc: func(int64, lynx.Filter) (lynx.FunctionList, error) {
					return tt.givenFunctions, tt.givenFunctionsErr
				},
			}
			v3 := &v3ClientMock{
				LogFunc: func(int64, *lynx.LogOptionsV3) (*lynx.V3Log, error) {
					return log, tt.givenLogErr
				},
			}
			s := &Service{V2Client: v2, V3Client: v3}

			gotResult, err := s.GetHistory(tt.givenInstallationID, tt.givenFunctionIDs, tt.givenOptions)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantResult, gotResult)

			functionCalls := v2.GetFunctionsCalls()
			require.Len(t, functionCalls, tt.wantGetFunctionsCalls)
			for _, call := range functionCalls {
				assert.Equal(t, tt.givenInstallationID, call.InstallationID)
				assert.Equal(t, lynx.Filter{}, call.Filter)
			}

			logCalls := v3.LogCalls()
			require.Len(t, logCalls, tt.wantLogCalls)
			for _, call := range logCalls {
				assert.Equal(t, tt.givenInstallationID, call.InstallationID)
				require.NotNil(t, call.Opts)
				assert.Equal(t, tt.wantOptions, *call.Opts)
			}
		})
	}
}

func TestFunctionTopicList_HistoryResult(t *testing.T) {
	t.Parallel()

	switchFunction := &lynx.Function{ID: 5, Type: "switch", Meta: lynx.Meta{"name": "Lamp", "topic_read": "b/switch", "state_on": "1", "state_off": "0"}}
	temperature := &lynx.Function{ID: 3, Type: "temp", Meta: lynx.Meta{"name": "Temp", "topic_read": "a/temp", "unit": "°C"}}
	functions := functionTopicList{
		{function: switchFunction, topics: allFunctionTopics(switchFunction)},
		{function: temperature, topics: allFunctionTopics(temperature)},
	}
	log := &lynx.V3Log{Total: 9, Data: []lynx.LogEntry{
		{Topic: "b/switch", Value: 1, Timestamp: 1_700_000_200},
		{Topic: "a/temp", Value: 21.5, Timestamp: 1_700_000_100},
		{Topic: "b/switch", Value: 0, Timestamp: 1_700_000_000},
		{Topic: "c/unknown", Value: 2.25, Timestamp: 1_700_000_000},
	}}

	got := functions.historyResult(log)

	assert.Equal(t, &domain.HistoryResult{Total: 9, Count: 4, Series: []domain.HistorySeries{
		{
			Topic:     "a/temp",
			Functions: []domain.HistoryFunction{{FunctionSummary: domain.FunctionSummary{ID: 3, Name: "Temp", ModelType: "temp"}, Key: "read"}},
			Entries:   []domain.HistoryEntry{{Time: "2023-11-14T22:15:00Z", Value: 21.5, Formatted: "21.500000°C"}},
		},
		{
			Topic:     "b/switch",
			Functions: []domain.HistoryFunction{{FunctionSummary: domain.FunctionSummary{ID: 5, Name: "Lamp", ModelType: "switch"}, Key: "read"}},
			Entries: []domain.HistoryEntry{
				{Time: "2023-11-14T22:16:40Z", Value: 1, Formatted: "on"},
				{Time: "2023-11-14T22:13:20Z", Value: 0, Formatted: "off"},
			},
		},
		{
			Topic:     "c/unknown",
			Functions: []domain.HistoryFunction{},
			Entries:   []domain.HistoryEntry{{Time: "2023-11-14T22:13:20Z", Value: 2.25, Formatted: "2.25"}},
		},
	}}, got)
}
