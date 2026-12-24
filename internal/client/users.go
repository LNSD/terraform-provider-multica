package client

import (
	"context"
	"fmt"
	"net/http"
)

// userJSON is the part of the token's user the client reads.
//
//upstream:type UserResponse
type userJSON struct {
	ID MemberID `json:"id"`
}

// UsersService is the endpoint that says who the token's user is. Reach it as
// Client.Users.
type UsersService struct {
	client *Client
}

// GetCurrentID returns the user ID of the token's user: the ID other
// objects use to name them as a member.
//
// GET /api/me
//
//upstream:handler GetMe
func (s *UsersService) GetCurrentID(ctx context.Context) (MemberID, error) {
	var user userJSON
	if err := s.client.do(ctx, http.MethodGet, "/api/me", nil, &user); err != nil {
		return "", fmt.Errorf("get the token's user: %w", err)
	}
	return user.ID, nil
}
