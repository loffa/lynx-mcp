package httpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lynx-mcp/internal/domain"
)

type listInstallationsInput struct{}

func newListInstallationsTool(s serviceProvider) (*mcp.Tool, mcp.ToolHandlerFor[listInstallationsInput, domain.ListInstallationsResult]) {
	return &mcp.Tool{
		Name:        "iot_list_installations",
		Title:       "List IoT Open Lynx installations",
		Description: "List all installations (sites, such as homes, buildings or other logical groupings) you can access, with id and name. Takes no arguments. Start here to get an installation_id for the other tools.",
		InputSchema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties":           map[string]any{},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, req *mcp.CallToolRequest, _ listInstallationsInput) (*mcp.CallToolResult, domain.ListInstallationsResult, error) {
		svc, err := s.service(req)
		if err != nil {
			return nil, domain.ListInstallationsResult{}, err
		}

		output, err := svc.ListInstallations()
		if err != nil {
			return nil, domain.ListInstallationsResult{}, err
		}

		return nil, *output, nil
	}
}
