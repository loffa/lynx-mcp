package httpserver

import (
	"context"

	lynx "github.com/IoTOpen/go-lynx"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type getUserInput struct {
	ID int64 `json:"id"`
}

func newGetUserTool(s serviceProvider) (*mcp.Tool, mcp.ToolHandlerFor[getUserInput, lynx.User]) {
	return &mcp.Tool{
		Name:        "iot_get_user",
		Title:       "Get an IoT Open Lynx user",
		Description: "Get a Lynx user by its known ID, for example an ID from an installation's users list. Returns name, email, mobile, address, role, organization IDs, and metadata. Users outside the caller's organization tree, or if the caller lacks permission for the user, or where the permission to list users is lacking, are reported as not found.",
		InputSchema: map[string]any{
			"type":                 "object",
			"required":             []string{"id"},
			"additionalProperties": false,
			"properties": map[string]any{
				"id": map[string]any{
					"type":        "integer",
					"minimum":     1,
					"description": "Lynx ID of the user to retrieve.",
				},
			},
		},
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:   true,
			IdempotentHint: true,
		},
	}, func(_ context.Context, req *mcp.CallToolRequest, input getUserInput) (*mcp.CallToolResult, lynx.User, error) {
		svc, err := s.service(req)
		if err != nil {
			return nil, lynx.User{}, err
		}

		output, err := svc.GetUser(input.ID)
		if err != nil {
			return nil, lynx.User{}, err
		}

		return nil, *output, nil
	}
}
