//go:build e2e

// Package testlib holds the checks the e2e tests share: each reads an object
// through the multica CLI and polls until the server shows the expected
// state.
package testlib

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// checkTimeout and checkInterval bound how long a check polls the CLI for
// the expected server state.
const (
	checkTimeout  = 30 * time.Second
	checkInterval = 500 * time.Millisecond
)

// Field is one string value a test expects on the server: Got is read from
// the object the CLI returned, Want is what the configuration set. Every
// field the suite checks today is a string; a list or map field needs its
// own comparison, not a conversion to fit here.
type Field struct {
	Name string
	Got  string
	Want string
}

// GetFunc reads one object by ID through the CLI, e.g. cli.LabelGet.
type GetFunc[T any] func(ctx context.Context, id string) (T, error)

// Snapshot is a multicatest.Snapshot of an object read through the CLI,
// polled until the read succeeds or checkTimeout passes.
type Snapshot[T any] struct {
	*multicatest.Snapshot[T]
}

// NewSnapshot returns a Snapshot for the step named step.
func NewSnapshot[T any](step string) *Snapshot[T] {
	return &Snapshot[T]{multicatest.NewSnapshot[T](step)}
}

// Record is a statecheck.StateCheck that reads the object at address
// through get and keeps it. It never fails the step.
func (s *Snapshot[T]) Record(address string, get GetFunc[T]) statecheck.StateCheck {
	return s.RecordFunc(func(ctx context.Context, state *tfjson.State) (T, error) {
		id, err := multicatest.StateID(state, address)
		if err != nil {
			var zero T
			return zero, err
		}
		return get(ctx, id)
	})
}

// RecordFunc is Record for an object read some other way than by the ID of
// one resource: read gets the step's state and returns the object.
func (s *Snapshot[T]) RecordFunc(read func(ctx context.Context, state *tfjson.State) (T, error)) statecheck.StateCheck {
	return s.Snapshot.Record(func(ctx context.Context, state *tfjson.State) (T, error) {
		var object T
		err := Eventually(ctx, func(ctx context.Context) error {
			var err error
			object, err = read(ctx, state)
			return err
		})
		return object, err
	})
}

// Check compares the fields expect lists from the recorded object.
func (s *Snapshot[T]) Check(tb testing.TB, expect func(T) []Field) {
	tb.Helper()
	object, ok := s.Object(tb)
	if !ok {
		return
	}
	for _, f := range expect(object) {
		if f.Got != f.Want {
			tb.Errorf("%s, on the server: %s = %q, want %q", s.Step(), f.Name, f.Got, f.Want)
		}
	}
}

// CaptureID is a statecheck.StateCheck that stores the ID of the resource
// at address, for a later step to act on. It fails only when the resource
// is not in state.
func CaptureID(address string, into *string) statecheck.StateCheck {
	return idCapture{address: address, into: into}
}

type idCapture struct {
	address string
	into    *string
}

func (c idCapture) CheckState(_ context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	*c.into, resp.Error = multicatest.StateID(req.State, c.address)
}

// CaptureAttribute is a statecheck.StateCheck that stores the string
// attribute name of the resource at address, for a later step to act on.
// It fails only when the resource or attribute is not in state.
func CaptureAttribute(address, name string, into *string) statecheck.StateCheck {
	return attributeCapture{address: address, name: name, into: into}
}

type attributeCapture struct {
	address, name string
	into          *string
}

func (c attributeCapture) CheckState(_ context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	*c.into, resp.Error = multicatest.StateAttribute(req.State, c.address, c.name)
}

// AssertDestroyed polls until get reports every resource of resourceType
// in the final state as not found, which resource.Test has destroyed before
// it returns. It fails t when the state holds no resource of resourceType,
// so a misspelt type cannot pass unchecked.
func AssertDestroyed[T any](tb testing.TB, final *multicatest.State, resourceType string, get GetFunc[T]) {
	tb.Helper()
	for _, id := range final.IDs(tb, resourceType) {
		err := Eventually(tb.Context(), func(ctx context.Context) error {
			_, err := get(ctx, id)
			if !errors.Is(err, multicacli.ErrNotFound) {
				return fmt.Errorf("%s %s after destroy: err = %v, want not found", resourceType, id, err) //nolint:errorlint // err may be nil, and the message only reports it
			}
			return nil
		})
		if err != nil {
			tb.Error(err)
		}
	}
}

// Optional returns the value of a Field the server may leave null, or ""
// when it does, so a Field can expect "" for "not set".
func Optional(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// Null is what NullOr returns for a field the server leaves null.
const Null = "<null>"

// NullOr returns the value of a field the server may leave null, or Null
// when it does, so a Field can tell null apart from "".
func NullOr(value *string) string {
	if value == nil {
		return Null
	}
	return *value
}

// Eventually calls check until it returns nil or checkTimeout passes. It
// polls instead of waiting a fixed time, so a check passes as soon as the
// server shows the expected state. Each call gets a context that ends at the
// deadline, so a slow CLI command is stopped there too. On timeout it returns
// the last error that came from the server, carrying the last CLI output or
// mismatch, rather than the error of a command the deadline cut short.
func Eventually(ctx context.Context, check func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()

	var lastErr error
	for {
		err := check(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() == nil || lastErr == nil {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("after %s: %w", checkTimeout, lastErr)
		case <-ticker.C:
		}
	}
}
