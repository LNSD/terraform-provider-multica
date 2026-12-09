//go:build e2e

// Package testlib holds the checks the e2e tests share: each reads an object
// through the multica CLI and polls until the server shows the expected
// state.
package testlib

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/LNSD/terraform-provider-multica/e2e/multicacli"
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

// CheckServerState returns a check that reads the object at address through
// get and compares the fields that expect lists, polling until they all
// match or checkTimeout passes.
func CheckServerState[T any](address string, get GetFunc[T], expect func(T) []Field) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		id, err := ResourceID(state, address)
		if err != nil {
			return err
		}
		return Eventually(func(ctx context.Context) error {
			object, err := get(ctx, id)
			if err != nil {
				return err
			}
			for _, f := range expect(object) {
				if f.Got != f.Want {
					return fmt.Errorf("%s on the server: %s = %q, want %q", address, f.Name, f.Got, f.Want)
				}
			}
			return nil
		})
	}
}

// CheckDestroyed returns a check that polls until get reports every
// resource of resourceType in state as not found. It fails when state holds
// no resource of resourceType, so a misspelt type cannot pass unchecked.
func CheckDestroyed[T any](resourceType string, get GetFunc[T]) resource.TestCheckFunc {
	return func(state *terraform.State) error {
		checked := 0
		for _, res := range state.RootModule().Resources {
			if res.Type != resourceType {
				continue
			}
			checked++
			id := res.Primary.ID
			err := Eventually(func(ctx context.Context) error {
				_, err := get(ctx, id)
				if !errors.Is(err, multicacli.ErrNotFound) {
					return fmt.Errorf("%s %s after destroy: err = %v, want not found", resourceType, id, err) //nolint:errorlint // err may be nil, and the message only reports it
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		if checked == 0 {
			return fmt.Errorf("no %s in state to check after destroy", resourceType)
		}
		return nil
	}
}

// ResourceID returns the ID of the resource at address in state, or an
// error when state has no such resource.
func ResourceID(state *terraform.State, address string) (string, error) {
	return Attribute(state, address, "id")
}

// Attribute returns the attribute name of the resource at address in state,
// or an error when state has no such resource or attribute.
func Attribute(state *terraform.State, address, name string) (string, error) {
	res, ok := state.RootModule().Resources[address]
	if !ok || res.Primary == nil {
		return "", fmt.Errorf("%s is not in state", address)
	}
	value, ok := res.Primary.Attributes[name]
	if !ok {
		return "", fmt.Errorf("%s has no attribute %s in state", address, name)
	}
	return value, nil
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
func Eventually(check func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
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
