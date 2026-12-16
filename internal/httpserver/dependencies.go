package httpserver

import (
	"context"

	"github.com/IoTOpen/go-lynx"

	"lynx-mcp/internal/domain"
	"lynx-mcp/internal/service"
)

// Service is the Lynx service that the MCP tools call.
type Service = mcpService

//go:generate go tool moq -out service_mock_test.go . mcpService
type mcpService interface {
	ListInstallations() (*domain.ListInstallationsResult, error)
	SearchObjects(installationID int64, options lynx.SearchOptions) (*domain.SearchObjectsResult, error)
	GetObject(objectType string, objectID, installationID int64, includeRelated bool) (*domain.GetObjectResult, error)
	ListSchedules(installationID int64, options service.ScheduleOptions) (*domain.ListSchedulesResult, error)
	ListAutomations(installationID int64, options service.AutomationOptions) (*domain.ListAutomationsResult, error)
	ControlFunction(ctx context.Context, installationID, functionID int64, writes []domain.ControlWrite) (*domain.ControlFunctionResult, error)
	GetHistory(installationID int64, functionIDs []int64, options lynx.LogOptionsV3) (*domain.HistoryResult, error)
	GetCurrentValues(installationID int64, functionIDs []int64) (*domain.CurrentValuesResult, error)
	GetUser(userID int64) (*lynx.User, error)
}
