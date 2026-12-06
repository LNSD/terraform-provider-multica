package client

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestNewSkillFilePath_WithNestedRelativePath_MarshalsAsString(t *testing.T) {
	//* Given
	filePath := "scripts/run.sh"

	//* When
	checked, err := NewSkillFilePath(filePath)

	//* Then
	if err != nil {
		t.Fatalf("NewSkillFilePath(%q) error = %v, want nil", filePath, err)
	}
	got, err := json.Marshal(checked)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v, want nil", err)
	}
	if string(got) != `"scripts/run.sh"` {
		t.Errorf("json.Marshal() = %s, want \"scripts/run.sh\"", got)
	}
}

func TestNewSkillFilePath_WithParentDirectory_ReturnsUnsafe(t *testing.T) {
	//* Given
	filePath := "../secrets.txt"

	//* When
	_, err := NewSkillFilePath(filePath)

	//* Then
	if !errors.Is(err, errUnsafeSkillFilePath) {
		t.Errorf("NewSkillFilePath(%q) error = %v, want errUnsafeSkillFilePath", filePath, err)
	}
}

func TestNewSkillFilePath_WithUncleanPath_ReturnsUnsafe(t *testing.T) {
	//* Given
	filePath := "./notes.md"

	//* When
	_, err := NewSkillFilePath(filePath)

	//* Then
	// The server stores only cleaned paths, so "./notes.md" would never match the state.
	if !errors.Is(err, errUnsafeSkillFilePath) {
		t.Errorf("NewSkillFilePath(%q) error = %v, want errUnsafeSkillFilePath", filePath, err)
	}
}

func TestNewSkillFilePath_WithLowerCaseSkillMD_ReturnsReserved(t *testing.T) {
	//* Given
	filePath := "skill.md"

	//* When
	_, err := NewSkillFilePath(filePath)

	//* Then
	if !errors.Is(err, ErrReservedSkillFilePath) {
		t.Errorf("NewSkillFilePath(%q) error = %v, want ErrReservedSkillFilePath", filePath, err)
	}
}

func TestSkillFileRequest_WithUnsetPath_FailsToMarshal(t *testing.T) {
	//* Given
	request := SkillFileRequest{Content: "echo hi"}

	//* When
	_, err := json.Marshal(request)

	//* Then
	if !errors.Is(err, errUnsafeSkillFilePath) {
		t.Errorf("json.Marshal() error = %v, want errUnsafeSkillFilePath", err)
	}
}
