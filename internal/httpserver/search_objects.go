package httpserver

import (
	"context"

	lynx "github.com/IoTOpen/go-lynx"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lynx-mcp/internal/domain"
)

type searchObjectsInput struct {
	InstallationID int64             `json:"installation_id,omitempty"`
	Query          string            `json:"query,omitempty"`
	Types          []string          `json:"types,omitempty"`
	Limit          int               `json:"limit,omitempty"`
	Offset         int               `json:"offset,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

func (i searchObjectsInput) searchOptions() lynx.SearchOptions {
	return lynx.SearchOptions{
		Query:    i.Query,
		Types:    i.Types,
		Limit:    i.Limit,
		Offset:   i.Offset,
		Metadata: i.Metadata,
	}
}

func newSearchObjectsTool(s serviceProvider) (*mcp.Tool, mcp.ToolHandlerFor[searchObjectsInput, domain.SearchObjectsResult]) {
	return &mcp.Tool{
		Name:        "iot_search_objects",
		Title:       "Search IoT Open Lynx objects",
		Description: "Search accessible Lynx installations, devices, and functions by name and metadata values, for example query bedroom or temperature. Supply query, installation_id, or both. With installation_id, only that installation's devices and functions are searched, and without query all of them are listed. Results use type for the object kind (installation, device, or function) and model_type for the Lynx model type; model_type is empty for installations.",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				domain.InstallationIDProperty: map[string]any{
					"type":        "integer",
					"minimum":     1,
					"description": "Installation ID from iot_list_installations. Limits results to that installation's devices and functions. Omit query to list all of them.",
				},
				"query": map[string]any{
					"type":        "string",
					"minLength":   1,
					"description": "Text to find in names and metadata values, for example bedroom. It matches anywhere in a value. Add '*' yourself only for other patterns, such as bed* for a prefix match. Use '*' alone to search all accessible objects. Required when installation_id is omitted.",
				},
				"types": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "string",
						"enum": []string{domain.ObjectTypeInstallation, domain.ObjectTypeDevice, domain.ObjectTypeFunction},
					},
					"description": "Optional entity types to search: installation, device, or function. Installation-scoped searches support only device and function.",
				},
				domain.LimitProperty: map[string]any{
					"type":        "integer",
					"minimum":     1,
					"maximum":     10_000,
					"default":     100,
					"description": "Maximum number of results to return, from 1 to 10000. Defaults to 100.",
				},
				domain.OffsetProperty: map[string]any{
					"type":        "integer",
					"minimum":     0,
					"default":     0,
					"description": "Number of matching results to skip. Defaults to 0.",
				},
				"metadata": map[string]any{
					"type":                 "object",
					"additionalProperties": map[string]any{"type": "string"},
					"description":          "Metadata key-value filters. Values may use the '*' wildcard.",
				},
			},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, req *mcp.CallToolRequest, input searchObjectsInput) (*mcp.CallToolResult, domain.SearchObjectsResult, error) {
		svc, err := s.service(req)
		if err != nil {
			return nil, domain.SearchObjectsResult{}, err
		}

		output, err := svc.SearchObjects(input.InstallationID, input.searchOptions())
		if err != nil {
			return nil, domain.SearchObjectsResult{}, err
		}

		return nil, *output, nil
	}
}
