package service

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"lynx-mcp/internal/domain"
)

// ListInstallations lists all installations the API key can access, sorted by name.
func (s *Service) ListInstallations() (*domain.ListInstallationsResult, error) {
	installations, err := s.V2Client.GetInstallations(false)
	if err != nil {
		return nil, fmt.Errorf("list installations: %w", err)
	}

	summaries := make([]domain.InstallationSummary, 0, len(installations))

	for _, installation := range installations {
		if installation == nil {
			continue
		}

		summaries = append(summaries, domain.InstallationSummary{
			ID:             installation.ID,
			Name:           installation.Name,
			Timezone:       installation.Timezone,
			OrganizationID: installation.OrganizationID,
		})
	}

	slices.SortFunc(summaries, func(a, b domain.InstallationSummary) int {
		if result := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); result != 0 {
			return result
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return &domain.ListInstallationsResult{Total: len(summaries), Installations: summaries}, nil
}
