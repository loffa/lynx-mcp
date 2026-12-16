package domain

// ListInstallationsResult lists the installations the API key can access.
type ListInstallationsResult struct {
	Total         int                   `json:"total"`
	Installations []InstallationSummary `json:"installations"`
}

// InstallationSummary is a compact description of an installation.
type InstallationSummary struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Timezone       string `json:"timezone"`
	OrganizationID int64  `json:"organization_id"`
}
