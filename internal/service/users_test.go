package service

import (
	"fmt"
	"testing"

	"github.com/IoTOpen/go-lynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_GetUser(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		givenID    int64
		givenUsers []*lynx.User
		givenErr   error
		wantUser   *lynx.User
		wantErr    bool
		wantCalls  int
	}{
		"zero ID":     {givenID: 0, wantErr: true},
		"negative ID": {givenID: -1, wantErr: true},
		"matching user is returned with normalized metadata": {
			givenID:    48,
			givenUsers: []*lynx.User{{ID: 48, FirstName: "Test", Meta: lynx.Meta{"k": "v"}}},
			wantUser:   &lynx.User{ID: 48, FirstName: "Test", Meta: lynx.Meta{"k": "v"}, ProtectedMeta: lynx.Meta{}},
			wantCalls:  1,
		},
		"caller returned instead of requested user is not found": {
			givenID:    48,
			givenUsers: []*lynx.User{{ID: 1}},
			wantErr:    true,
			wantCalls:  1,
		},
		"nil entries are skipped": {
			givenID:    48,
			givenUsers: []*lynx.User{nil, {ID: 48}},
			wantUser:   &lynx.User{ID: 48, Meta: lynx.Meta{}, ProtectedMeta: lynx.Meta{}},
			wantCalls:  1,
		},
		"empty result is not found": {givenID: 48, givenUsers: []*lynx.User{}, wantErr: true, wantCalls: 1},
		"client error":              {givenID: 48, givenErr: fmt.Errorf("mock error"), wantErr: true, wantCalls: 1},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := &v2ClientMock{
				GetUsersFunc: func(filter lynx.Filter) ([]*lynx.User, error) {
					assert.Equal(t, lynx.Filter{"id": fmt.Sprintf("%d", tt.givenID)}, filter)
					return tt.givenUsers, tt.givenErr
				},
			}
			s := &Service{V2Client: client}

			gotUser, err := s.GetUser(tt.givenID)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantUser, gotUser)
			assert.Len(t, client.GetUsersCalls(), tt.wantCalls)
		})
	}
}
