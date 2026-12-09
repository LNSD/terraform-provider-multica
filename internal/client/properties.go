package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// PropertyType is the type of the values a property holds.
//
// Upstream: validPropertyTypes in server/internal/handler/property.go.
type PropertyType string

const (
	// PropertyText holds one line of text.
	PropertyText PropertyType = "text"
	// PropertyNumber holds a number.
	PropertyNumber PropertyType = "number"
	// PropertySelect holds one of the property's options.
	PropertySelect PropertyType = "select"
	// PropertyMultiSelect holds any of the property's options.
	PropertyMultiSelect PropertyType = "multi_select"
	// PropertyDate holds a calendar day.
	PropertyDate PropertyType = "date"
	// PropertyCheckbox holds a boolean.
	PropertyCheckbox PropertyType = "checkbox"
	// PropertyURL holds a URL.
	PropertyURL PropertyType = "url"
	// PropertyActor holds one member or agent.
	PropertyActor PropertyType = "actor"
	// PropertyMultiActor holds members and agents.
	PropertyMultiActor PropertyType = "multi_actor"
	// PropertyMultiText holds several lines of text.
	PropertyMultiText PropertyType = "multi_text"
	// PropertyMultiURL holds several URLs.
	PropertyMultiURL PropertyType = "multi_url"
)

// Property is a custom issue property definition, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type PropertyResponse
type Property struct {
	// ID is the property's UUID.
	ID PropertyID `json:"id"`
	// Name is unique in the workspace, compared case-insensitively, archived
	// properties included. At most 32 characters.
	Name string `json:"name"`
	// Type is the value type. It cannot change after creation.
	Type PropertyType `json:"type"`
	// Description is a free-text summary, "" when unset.
	Description string `json:"description"`
	// Icon is an icon key from the server's catalog, "" when unset.
	Icon string `json:"icon"`
	// Config holds the options of a select or multi_select property.
	Config PropertyConfig `json:"config"`
	// Archived is true once the property is retired. An archived property
	// can still be read and keeps the values issues hold.
	Archived bool `json:"archived"`
}

// PropertyConfig is the type-specific configuration of a property.
//
//upstream:type PropertyConfig
type PropertyConfig struct {
	// Options are the choices of a select or multi_select property, empty for
	// any other type.
	Options []PropertyOption `json:"options,omitempty"`
}

// PropertyOption is one choice of a select or multi_select property.
//
//upstream:type PropertyOption
type PropertyOption struct {
	// ID is the option's UUID. The server makes one when it is empty, and
	// issue values refer to it, so an option keeps it for life.
	ID PropertyOptionID `json:"id,omitempty"`
	// Name is unique among the property's options, compared
	// case-insensitively. At most 32 characters.
	Name string `json:"name"`
	// Color is a hex color, normalised by the server to lower-case "#rrggbb".
	Color string `json:"color"`
}

// CreatePropertyRequest is the body of POST /api/properties. Fields mean the
// same as on Property. Config must be nil unless Type has options.
//
//upstream:type CreatePropertyRequest
type CreatePropertyRequest struct {
	Name        string          `json:"name"`
	Type        PropertyType    `json:"type"`
	Description string          `json:"description,omitempty"`
	Icon        string          `json:"icon,omitempty"`
	Config      *PropertyConfig `json:"config,omitempty"`
}

// UpdatePropertyRequest is the body of PATCH /api/properties/{id}. A nil
// field is left unchanged (see the package docs). Config replaces all
// options: an option missing from it is removed, which the server refuses
// with a 409 while an issue uses it.
//
//upstream:type UpdatePropertyRequest
type UpdatePropertyRequest struct {
	Name        *string         `json:"name,omitempty"`
	Description *string         `json:"description,omitempty"`
	Icon        *string         `json:"icon,omitempty"`
	Config      *PropertyConfig `json:"config,omitempty"`
}

// PropertiesService is the /api/properties endpoints. Reach it as
// Client.Properties. There is no delete endpoint: a property is archived.
type PropertiesService struct {
	client *Client
}

func propertyPath(id PropertyID) string {
	return "/api/properties/" + url.PathEscape(string(id))
}

// List returns the workspace's properties, archived properties excluded.
//
// GET /api/properties?include_usage=false
//
//upstream:handler ListProperties
func (s *PropertiesService) List(ctx context.Context) ([]Property, error) {
	var response struct {
		Properties []Property `json:"properties"`
	}
	if err := s.client.do(ctx, http.MethodGet, "/api/properties?include_usage=false", nil, &response); err != nil {
		return nil, fmt.Errorf("list properties: %w", err)
	}
	return response.Properties, nil
}

// Get returns one property by UUID, archived or not. An unknown ID is a 404
// (IsNotFound).
//
// GET /api/properties/{id}
//
//upstream:handler GetProperty
func (s *PropertiesService) Get(ctx context.Context, id PropertyID) (*Property, error) {
	var property Property
	if err := s.client.do(ctx, http.MethodGet, propertyPath(id), nil, &property); err != nil {
		return nil, fmt.Errorf("get property %q: %w", id, err)
	}
	return &property, nil
}

// Create creates a property and returns it. A name already taken, by an
// archived property too, is a 409; a workspace past its cap of active
// properties is a 400. Only a human owner or admin may create one.
//
// POST /api/properties
//
//upstream:handler CreateProperty
func (s *PropertiesService) Create(ctx context.Context, request CreatePropertyRequest) (*Property, error) {
	var property Property
	if err := s.client.do(ctx, http.MethodPost, "/api/properties", request, &property); err != nil {
		return nil, fmt.Errorf("create property %q: %w", request.Name, err)
	}
	return &property, nil
}

// Update changes the non-nil fields of request and returns the property.
// An unknown ID is a 404 (IsNotFound).
//
// PATCH /api/properties/{id}
//
//upstream:handler UpdateProperty
func (s *PropertiesService) Update(ctx context.Context, id PropertyID, request UpdatePropertyRequest) (*Property, error) {
	var property Property
	if err := s.client.do(ctx, http.MethodPatch, propertyPath(id), request, &property); err != nil {
		return nil, fmt.Errorf("update property %q: %w", id, err)
	}
	return &property, nil
}

// Archive retires a property; there is no delete endpoint. An unknown ID is
// a 404 (IsNotFound).
//
// PATCH /api/properties/{id} with archived
//
//upstream:handler UpdateProperty
func (s *PropertiesService) Archive(ctx context.Context, id PropertyID) error {
	body := struct {
		Archived bool `json:"archived"`
	}{Archived: true}
	if err := s.client.do(ctx, http.MethodPatch, propertyPath(id), body, nil); err != nil {
		return fmt.Errorf("archive property %q: %w", id, err)
	}
	return nil
}
