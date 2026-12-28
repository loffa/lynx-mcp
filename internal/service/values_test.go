package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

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
