package httpserver

import (
	"fmt"
	"testing"

	"github.com/IoTOpen/go-lynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServer_NewGetUserTool(t *testing.T) {
	t.Parallel()

	user := &lynx.User{ID: 48, FirstName: "Test", Organizations: []int64{7}, Meta: lynx.Meta{"k": "v"}, ProtectedMeta: lynx.Meta{}}

	tests := map[string]struct {
		givenInput  getUserInput
		givenResult *lynx.User
		givenErr    error
		wantOutput  lynx.User
		wantErr     bool
	}{
		"user is forwarded": {
			givenInput:  getUserInput{ID: 48},
			givenResult: user,
			wantOutput:  *user,
		},
		"service error returns an empty output": {
			givenInput: getUserInput{ID: 48},
			givenErr:   fmt.Errorf("mock error"),
			wantErr:    true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			service := &mcpServiceMock{
				GetUserFunc: func(userID int64) (*lynx.User, error) {
					assert.Equal(t, tt.givenInput.ID, userID)
					return tt.givenResult, tt.givenErr
				},
			}
			s := &Server{Service: service}
			tool, handler := s.newGetUserTool()

			gotResult, gotOutput, err := handler(t.Context(), nil, tt.givenInput)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Nil(t, gotResult)
			assert.Equal(t, tt.wantOutput, gotOutput)
			assert.Len(t, service.GetUserCalls(), 1)

			require.NotNil(t, tool)
			assert.Equal(t, "iot_get_user", tool.Name)
			require.NotNil(t, tool.Annotations)
			assert.True(t, tool.Annotations.ReadOnlyHint)
			assert.True(t, tool.Annotations.IdempotentHint)
		})
	}
}
