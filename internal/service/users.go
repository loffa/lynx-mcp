package service

import (
	"fmt"
	"strconv"

	lynx "github.com/IoTOpen/go-lynx"
)

// GetUser loads a user by ID through the filtered user list, since go-lynx has no single-user lookup.
func (s *Service) GetUser(userID int64) (*lynx.User, error) {
	if userID <= 0 {
		return nil, fmt.Errorf("id must be greater than zero")
	}

	users, err := s.V2Client.GetUsers(lynx.Filter{"id": strconv.FormatInt(userID, 10)})
	if err != nil {
		return nil, fmt.Errorf("load user %d: %w", userID, err)
	}

	// Without user list permission, Lynx ignores the filter and returns only the caller.
	for _, user := range users {
		if user == nil || user.ID != userID {
			continue
		}

		normalized := *user
		if normalized.Meta == nil {
			normalized.Meta = lynx.Meta{}
		}

		if normalized.ProtectedMeta == nil {
			normalized.ProtectedMeta = lynx.Meta{}
		}

		return &normalized, nil
	}

	return nil, fmt.Errorf("user %d not found or not accessible", userID)
}
