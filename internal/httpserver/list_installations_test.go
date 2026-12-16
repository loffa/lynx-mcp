package httpserver

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lynx-mcp/internal/domain"
)

func TestServer_NewListInstallationsTool(t *testing.T) {
	t.Parallel()

	output := &domain.ListInstallationsResult{Total: 1, Installations: []domain.InstallationSummary{{ID: 42, Name: "Home"}}}
	tests := map[string]struct {
		givenOutput *domain.ListInstallationsResult
		givenErr    error
		wantOutput  domain.ListInstallationsResult
		wantErr     bool
	}{
		"installations are returned": {givenOutput: output, wantOutput: *output},
		"service error":              {givenErr: fmt.Errorf("mock error"), wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			service := &mcpServiceMock{ListInstallationsFunc: func() (*domain.ListInstallationsResult, error) {
				return tt.givenOutput, tt.givenErr
			}}
			s := &Server{Service: service}
			tool, handler := s.newListInstallationsTool()

			gotResult, gotOutput, err := handler(t.Context(), nil, listInstallationsInput{})
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			assert.Nil(t, gotResult)
			assert.Equal(t, tt.wantOutput, gotOutput)
			assert.Len(t, service.ListInstallationsCalls(), 1)
			require.NotNil(t, tool)
			assert.Equal(t, "iot_list_installations", tool.Name)
			require.NotNil(t, tool.Annotations)
			assert.True(t, tool.Annotations.ReadOnlyHint)
			assert.True(t, tool.Annotations.IdempotentHint)
		})
	}
}
