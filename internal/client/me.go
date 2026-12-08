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

// CurrentUserID returns the user ID of the token's user: the ID other
// objects use to name them as a member.
//
// GET /api/me
//
//upstream:handler GetMe
func (c *Client) CurrentUserID(ctx context.Context) (MemberID, error) {
	var user userJSON
	if err := c.do(ctx, http.MethodGet, "/api/me", nil, &user); err != nil {
		return "", fmt.Errorf("get the token's user: %w", err)
	}
	return user.ID, nil
}
