package service

import (
	"testing"
	"time"

	"github.com/IoTOpen/go-lynx"
	"github.com/stretchr/testify/assert"
)

func TestFormatValue(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		givenMeta     lynx.Meta
		givenTopicKey string
		givenValue    float64
		want          string
	}{
		"topic-specific format wins": {
			givenMeta:     lynx.Meta{"format_read": "%.1f°C", "format": "%.3f", "unit": "W"},
			givenTopicKey: "read", givenValue: 21.54, want: "21.5°C",
		},
		"topic_ prefix is accepted": {
			givenMeta:     lynx.Meta{"format_read": "%.0f%%"},
			givenTopicKey: "topic_read", givenValue: 54.6, want: "55%",
		},
		"function format": {
			givenMeta:     lynx.Meta{"format": "%.2f kWh", "unit": "W"},
			givenTopicKey: "read", givenValue: 1.5, want: "1.50 kWh",
		},
		"unit without padding zeros": {
			givenMeta:     lynx.Meta{"unit": "°C", "state_on": "1"},
			givenTopicKey: "read", givenValue: 6.12, want: "6.12 °C",
		},
		"state text": {
			givenMeta:     lynx.Meta{"state_on": "255", "state_off": "0", "text_on": "Lit"},
			givenTopicKey: "read", givenValue: 255, want: "Lit",
		},
		"state name": {
			givenMeta:     lynx.Meta{"state_on": "255", "state_off": "0"},
			givenTopicKey: "read", givenValue: 0, want: "off",
		},
		"shared state values pick the first key": {
			givenMeta:     lynx.Meta{"state_open": "1", "state_active": "1"},
			givenTopicKey: "read", givenValue: 1, want: "active",
		},
		"unmatched state is a plain number": {
			givenMeta:     lynx.Meta{"state_on": "255", "state_bad": "x"},
			givenTopicKey: "read", givenValue: 12.25, want: "12.25",
		},
		"format without a verb falls back to the number with unit": {
			givenMeta:     lynx.Meta{"format": "°C", "unit": "°C"},
			givenTopicKey: "read", givenValue: 21.5, want: "21.5 °C",
		},
		"format with a wrong verb falls back to the number": {
			givenMeta:     lynx.Meta{"format_read": "%d W"},
			givenTopicKey: "read", givenValue: 21.5, want: "21.5",
		},
		"broken topic format does not fall through to the function format": {
			givenMeta:     lynx.Meta{"format_read": "%s", "format": "%.1f", "state_on": "21.5"},
			givenTopicKey: "read", givenValue: 21.5, want: "21.5",
		},
		"no metadata": {
			givenMeta:     lynx.Meta{},
			givenTopicKey: "read", givenValue: 3, want: "3",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			function := &lynx.Function{Meta: tt.givenMeta}
			assert.Equal(t, tt.want, formatValue(function, tt.givenTopicKey, tt.givenValue))
		})
	}
}

func TestFormatTimestamp(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "2023-11-14T22:13:20Z", formatTimestamp(1_700_000_000.75))
}

func TestService_Now(t *testing.T) {
	t.Parallel()

	fixed := time.Unix(1_700_000_000, 0)

	assert.Equal(t, fixed, (&Service{Clock: func() time.Time { return fixed }}).now())
	assert.WithinDuration(t, time.Now(), (&Service{}).now(), time.Minute)
}
