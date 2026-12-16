package service

import (
	"fmt"
	"testing"

	"github.com/IoTOpen/go-lynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"lynx-mcp/internal/domain"
)

func TestService_ListInstallations(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		givenInstallations []*lynx.Installation
		givenErr           error
		wantResult         *domain.ListInstallationsResult
		wantErr            bool
	}{
		"installations are summarized and sorted by name, then ID": {
			givenInstallations: []*lynx.Installation{
				{ID: 3, Name: "office", Timezone: "Europe/Stockholm", OrganizationID: 9, Capabilities: []string{"x"}},
				nil,
				{ID: 2, Name: "Home", OrganizationID: 9},
				{ID: 1, Name: "home", OrganizationID: 8},
			},
			wantResult: &domain.ListInstallationsResult{Total: 3, Installations: []domain.InstallationSummary{
				{ID: 1, Name: "home", OrganizationID: 8},
				{ID: 2, Name: "Home", OrganizationID: 9},
				{ID: 3, Name: "office", Timezone: "Europe/Stockholm", OrganizationID: 9},
			}},
		},
		"no installations is an empty list": {
			givenInstallations: []*lynx.Installation{},
			wantResult:         &domain.ListInstallationsResult{Installations: []domain.InstallationSummary{}},
		},
		"client error": {givenErr: fmt.Errorf("mock error"), wantErr: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			v2 := &v2ClientMock{GetInstallationsFunc: func(assignedOnly bool) ([]*lynx.Installation, error) {
				assert.False(t, assignedOnly)
				return tt.givenInstallations, tt.givenErr
			}}
			s := &Service{V2Client: v2}

			gotResult, err := s.ListInstallations()
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, gotResult)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.wantResult, gotResult)
			}
			assert.Len(t, v2.GetInstallationsCalls(), 1)
		})
	}
}
