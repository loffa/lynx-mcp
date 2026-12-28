package httpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lynx-mcp/internal/domain"
)

type getCurrentValuesInput struct {
	InstallationID int64   `json:"installation_id" jsonschema:"Lynx installation ID containing the functions."`
	FunctionIDs    []int64 `json:"function_ids" jsonschema:"Lynx function IDs whose current topic values to retrieve."`
}

func newGetCurrentValuesTool(s serviceProvider) (*mcp.Tool, mcp.ToolHandlerFor[getCurrentValuesInput, domain.CurrentValuesResult]) {
	return &mcp.Tool{
		Name:        "iot_get_current_values",
		Title:       "Get current function values",
		Description: "Get the latest known values for every topic configured on the specified Lynx functions, for example the current temperature. Each reported topic has status (the raw Lynx value), formatted (the value with unit or state name, for example 21.5 °C or on), time (RFC 3339, UTC), and age_seconds (how long ago it was reported). Configured topics with no reported value are returned with null status.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, req *mcp.CallToolRequest, input getCurrentValuesInput) (*mcp.CallToolResult, domain.CurrentValuesResult, error) {
		svc, err := s.service(req)
		if err != nil {
			return nil, domain.CurrentValuesResult{}, err
		}

		output, err := svc.GetCurrentValues(input.InstallationID, input.FunctionIDs)
		if err != nil {
			return nil, domain.CurrentValuesResult{}, err
		}

		return nil, *output, nil
	}
}
