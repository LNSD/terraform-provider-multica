package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// SystemWakeupRuleChildDone is the one platform rule: it wakes a parent
// issue's assignee when a stage of its sub-issues closes. With one value
// there is nothing to mix up, so the rule stays a plain string.
const SystemWakeupRuleChildDone = "child_done"

// MaxSystemWakeupInstruction is the most bytes Multica keeps of a rule's
// instruction, after trimming it.
const MaxSystemWakeupInstruction = 4000

// SystemWakeup is the workspace default of a platform rule. Issues whose
// rule nobody changed follow it.
//
//upstream:type workspaceSystemWakeupResponse
type SystemWakeup struct {
	// Rule is the rule key, such as "child_done".
	Rule string `json:"rule"`
	// Enabled says whether the rule wakes anyone. On unless turned off.
	Enabled bool `json:"enabled"`
	// Instruction is the workspace's, trimmed; "" means runs receive
	// BuiltinInstruction.
	Instruction string `json:"instruction"`
	// BuiltinInstruction is the platform's instruction.
	BuiltinInstruction string `json:"builtin_instruction"`
	// Customized counts the open issues whose rule a person changed, which
	// no longer follow this default.
	Customized int64 `json:"customized"`
}

// SystemWakeupUpdate is the body of PUT /api/system-wakeups/{rule}. A nil
// field is left unchanged. The server copies it from
// service.SystemWakeupInput, outside the handler package, so it carries no
// type directive.
type SystemWakeupUpdate struct {
	Enabled     *bool   `json:"enabled,omitempty"`
	Instruction *string `json:"instruction,omitempty"`
}

// SystemWakeupsService is the /api/system-wakeups endpoints. Reach it as
// Client.SystemWakeups.
type SystemWakeupsService struct {
	client *Client
}

// systemWakeupsPath lists the workspace default of every rule.
const systemWakeupsPath = "/api/system-wakeups"

// List returns the workspace default of every platform rule. Every rule
// always exists.
//
// GET /api/system-wakeups
//
//upstream:handler ListWorkspaceSystemWakeups
func (s *SystemWakeupsService) List(ctx context.Context) ([]SystemWakeup, error) {
	var rules []SystemWakeup
	if err := s.client.do(ctx, http.MethodGet, systemWakeupsPath, nil, &rules); err != nil {
		return nil, fmt.Errorf("list system wakeups: %w", err)
	}
	return rules, nil
}

// Get returns the workspace default of rule. A rule Multica does not have is a 404 (IsNotFound)
// built by the client. There is no endpoint for one rule, so it lists them.
func (s *SystemWakeupsService) Get(ctx context.Context, rule string) (*SystemWakeup, error) {
	rules, err := s.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("get system wakeup rule %q: %w", rule, err)
	}
	if found := findSystemWakeup(rules, rule); found != nil {
		return found, nil
	}
	return nil, fmt.Errorf("get system wakeup rule %q: %w", rule, notFoundInList(systemWakeupsPath, "system wakeup rule not found"))
}

// Update changes the non-nil fields of rule's workspace default and returns
// it. Turning the rule on or off applies to every issue whose rule nobody
// changed. Only workspace owners and admins may change it, and only with a
// personal access token: an agent's task token is refused. An unknown rule is
// a 404 (IsNotFound).
//
// PUT /api/system-wakeups/{rule}
//
//upstream:handler UpdateWorkspaceSystemWakeup
func (s *SystemWakeupsService) Update(ctx context.Context, rule string, update SystemWakeupUpdate) (*SystemWakeup, error) {
	// The rule is stored in the workspace's settings document.
	unlock := s.client.Workspaces.LockSettings()
	defer unlock()
	var rules []SystemWakeup
	if err := s.client.do(ctx, http.MethodPut, "/api/system-wakeups/"+url.PathEscape(rule), update, &rules); err != nil {
		return nil, fmt.Errorf("update system wakeup %q: %w", rule, err)
	}
	if found := findSystemWakeup(rules, rule); found != nil {
		return found, nil
	}
	return nil, fmt.Errorf("update system wakeup %q: the response does not list the rule", rule)
}

// findSystemWakeup returns the entry of rules for rule, or nil.
func findSystemWakeup(rules []SystemWakeup, rule string) *SystemWakeup {
	for i := range rules {
		if rules[i].Rule == rule {
			return &rules[i]
		}
	}
	return nil
}
