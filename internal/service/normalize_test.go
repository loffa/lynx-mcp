package service

import (
	"encoding/json"
	"testing"

	"github.com/IoTOpen/go-lynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Tool output schemas reject null where they expect objects or arrays, and Lynx omits metadata
// on some objects, such as installations in search results.
func TestService_SearchObjects_MissingMetadataIsNotNull(t *testing.T) {
	t.Parallel()

	v3 := &v3ClientMock{SearchFunc: func(*lynx.SearchOptions) (*lynx.SearchResult, error) {
		return &lynx.SearchResult{Total: 1, Results: []lynx.SearchEntry{{Type: "installation", ID: 42, Name: "Example Site"}}}, nil
	}}
	v2 := &v2ClientMock{GetInstallationRowFunc: func(int64) (*lynx.InstallationRow, error) {
		return &lynx.InstallationRow{ID: 42, Users: []int64{}, Meta: lynx.Meta{}, ProtectedMeta: lynx.Meta{}}, nil
	}}
	s := &Service{V2Client: v2, V3Client: v3}

	got, err := s.SearchObjects(0, lynx.SearchOptions{Query: "*", Types: []string{"installation"}})
	require.NoError(t, err)

	encoded, err := json.Marshal(got.Results)
	require.NoError(t, err)
	assert.JSONEq(t, `[{
		"type": "installation", "id": 42, "installation_id": 0, "name": "Example Site", "description": "",
		"created": 0, "updated": 0, "meta_matches": null, "metadata": {}, "model_type": "",
		"installation": {
			"id": 42, "name": "", "client_id": 0, "created": 0, "organization_id": 0, "notes": "",
			"users": [], "meta": {}, "protected_meta": {}
		}
	}]`, string(encoded))
}
