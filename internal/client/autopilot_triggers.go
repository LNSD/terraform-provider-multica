package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// AutopilotTriggerKind is what fires an autopilot trigger.
type AutopilotTriggerKind string

const (
	// AutopilotTriggerSchedule fires on a cron schedule.
	AutopilotTriggerSchedule AutopilotTriggerKind = "schedule"
	// AutopilotTriggerWebhook fires when its webhook URL receives a POST.
	AutopilotTriggerWebhook AutopilotTriggerKind = "webhook"
)

// WebhookProvider is the service that posts to a webhook trigger, which
// decides how the request is read.
type WebhookProvider string

const (
	// WebhookProviderGeneric accepts any POST.
	WebhookProviderGeneric WebhookProvider = "generic"
	// WebhookProviderGitHub reads GitHub webhook deliveries.
	WebhookProviderGitHub WebhookProvider = "github"
)

// WebhookEventFilter narrows the events a webhook trigger accepts to one
// event and, optionally, some of its actions. Payload conditions are not
// decoded.
//
//upstream:type WebhookEventFilter
type WebhookEventFilter struct {
	// Event is the event's name, as the provider sends it.
	Event string `json:"event"`
	// Actions are the event's actions that fire the trigger; empty accepts
	// every action.
	Actions []string `json:"actions,omitempty"`
}

// AutopilotTrigger is a trigger of an autopilot, as the server returns it.
//
// Only the fields the provider needs are decoded.
//
//upstream:type AutopilotTriggerResponse
type AutopilotTrigger struct {
	// ID is the trigger's UUID.
	ID AutopilotTriggerID `json:"id"`
	// AutopilotID is the autopilot the trigger fires.
	AutopilotID AutopilotID `json:"autopilot_id"`
	// Kind is what fires the trigger.
	Kind AutopilotTriggerKind `json:"kind"`
	// Enabled says whether the trigger fires.
	Enabled bool `json:"enabled"`
	// CronExpression is a schedule trigger's schedule, or nil.
	CronExpression *string `json:"cron_expression"`
	// Timezone is the schedule's IANA time zone, or nil for UTC.
	Timezone *string `json:"timezone"`
	// WebhookPath is the path a webhook trigger listens on. It embeds the
	// trigger's bearer token. Nil for other kinds, and for a token that
	// cannot write the autopilot.
	WebhookPath *string `json:"webhook_path"`
	// WebhookURL is WebhookPath under the server's public URL, or nil when
	// the server has none configured.
	WebhookURL *string `json:"webhook_url"`
	// Provider is a webhook trigger's provider; nil for other kinds.
	Provider *WebhookProvider `json:"provider"`
	// Label is a display name, or nil.
	Label *string `json:"label"`
	// EventFilters is a webhook trigger's event scope; empty accepts every
	// event.
	EventFilters []WebhookEventFilter `json:"event_filters"`
}

// CreateAutopilotTriggerRequest is the body of POST
// /api/autopilots/{id}/triggers. The server creates the trigger enabled.
//
//upstream:type CreateAutopilotTriggerRequest
type CreateAutopilotTriggerRequest struct {
	Kind           AutopilotTriggerKind `json:"kind"`
	CronExpression *string              `json:"cron_expression,omitempty"`
	Timezone       *string              `json:"timezone,omitempty"`
	Label          *string              `json:"label,omitempty"`
	Provider       *WebhookProvider     `json:"provider,omitempty"`
	EventFilters   []WebhookEventFilter `json:"event_filters,omitempty"`
}

// UpdateAutopilotTriggerRequest is the body of PATCH
// /api/autopilots/{id}/triggers/{triggerId}. A nil field is left unchanged;
// the server stores an empty Label or Timezone as given. A non-nil
// EventFilters replaces the filters, and an empty one clears them.
//
//upstream:type UpdateAutopilotTriggerRequest
type UpdateAutopilotTriggerRequest struct {
	Enabled        *bool                 `json:"enabled,omitempty"`
	CronExpression *string               `json:"cron_expression,omitempty"`
	Timezone       *string               `json:"timezone,omitempty"`
	Label          *string               `json:"label,omitempty"`
	EventFilters   *[]WebhookEventFilter `json:"event_filters,omitempty"`
}

// setSigningSecretJSON is the body of PUT
// /api/autopilots/{id}/triggers/{triggerId}/signing-secret. An empty secret
// clears it.
//
//upstream:type SetSigningSecretRequest
type setSigningSecretJSON struct {
	SigningSecret string `json:"signing_secret"`
}

func autopilotTriggersPath(autopilotID AutopilotID) string {
	return autopilotPath(autopilotID) + "/triggers"
}

func autopilotTriggerPath(autopilotID AutopilotID, id AutopilotTriggerID) string {
	return autopilotTriggersPath(autopilotID) + "/" + url.PathEscape(string(id))
}

// ListTriggers returns an autopilot's triggers. An unknown autopilot is a
// 404 (IsNotFound).
//
// GET /api/autopilots/{id}
//
//upstream:handler GetAutopilot
func (s *AutopilotsService) ListTriggers(ctx context.Context, autopilotID AutopilotID) ([]AutopilotTrigger, error) {
	var response struct {
		Triggers []AutopilotTrigger `json:"triggers"`
	}
	if err := s.client.do(ctx, http.MethodGet, autopilotPath(autopilotID), nil, &response); err != nil {
		return nil, fmt.Errorf("list triggers of autopilot %q: %w", autopilotID, err)
	}
	return response.Triggers, nil
}

// CreateTrigger adds an enabled trigger to an autopilot and returns it.
//
// POST /api/autopilots/{id}/triggers
//
//upstream:handler CreateAutopilotTrigger
func (s *AutopilotsService) CreateTrigger(ctx context.Context, autopilotID AutopilotID, request CreateAutopilotTriggerRequest) (*AutopilotTrigger, error) {
	var trigger AutopilotTrigger
	if err := s.client.do(ctx, http.MethodPost, autopilotTriggersPath(autopilotID), request, &trigger); err != nil {
		return nil, fmt.Errorf("create %s trigger of autopilot %q: %w", request.Kind, autopilotID, err)
	}
	return &trigger, nil
}

// UpdateTrigger changes a trigger and returns it.
//
// PATCH /api/autopilots/{id}/triggers/{triggerId}
//
//upstream:handler UpdateAutopilotTrigger
func (s *AutopilotsService) UpdateTrigger(ctx context.Context, autopilotID AutopilotID, id AutopilotTriggerID, request UpdateAutopilotTriggerRequest) (*AutopilotTrigger, error) {
	var trigger AutopilotTrigger
	if err := s.client.do(ctx, http.MethodPatch, autopilotTriggerPath(autopilotID, id), request, &trigger); err != nil {
		return nil, fmt.Errorf("update trigger %q of autopilot %q: %w", id, autopilotID, err)
	}
	return &trigger, nil
}

// SetTriggerSigningSecret sets the HMAC secret a webhook trigger checks
// deliveries against. The server never returns the secret.
//
// PUT /api/autopilots/{id}/triggers/{triggerId}/signing-secret
//
//upstream:handler SetAutopilotTriggerSigningSecret
func (s *AutopilotsService) SetTriggerSigningSecret(ctx context.Context, autopilotID AutopilotID, id AutopilotTriggerID, secret string) error {
	body := setSigningSecretJSON{SigningSecret: secret}
	if err := s.client.do(ctx, http.MethodPut, autopilotTriggerPath(autopilotID, id)+"/signing-secret", body, nil); err != nil {
		return fmt.Errorf("set signing secret of trigger %q of autopilot %q: %w", id, autopilotID, err)
	}
	return nil
}

// DeleteTrigger removes a trigger. An unknown trigger or autopilot is a 404
// (IsNotFound).
//
// DELETE /api/autopilots/{id}/triggers/{triggerId}
//
//upstream:handler DeleteAutopilotTrigger
func (s *AutopilotsService) DeleteTrigger(ctx context.Context, autopilotID AutopilotID, id AutopilotTriggerID) error {
	if err := s.client.do(ctx, http.MethodDelete, autopilotTriggerPath(autopilotID, id), nil, nil); err != nil {
		return fmt.Errorf("delete trigger %q of autopilot %q: %w", id, autopilotID, err)
	}
	return nil
}
