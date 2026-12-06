package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
)

// errUnsafeSkillFilePath is returned by NewSkillFilePath for a path the
// server refuses: empty, absolute, with a backslash or a drive letter,
// leaving the skill directory, or not in its cleaned form.
var errUnsafeSkillFilePath = errors.New("multica client: skill file path must be a clean relative path inside the skill directory, for example \"scripts/run.sh\"")

// ErrReservedSkillFilePath is returned by NewSkillFilePath for SKILL.md,
// which holds Skill.Content. The server would drop such a file without an
// error.
var ErrReservedSkillFilePath = errors.New("multica client: SKILL.md is reserved for the skill's content")

// SkillFilePath is the path of a supporting file to send to the server. It
// can only be built with NewSkillFilePath, so a request never carries a path
// the server would refuse or drop. The zero value is not a usable path:
// marshalling it fails.
type SkillFilePath struct {
	value string
}

// NewSkillFilePath checks filePath against the server's rules and returns
// it as a SkillFilePath. SKILL.md is refused with an error wrapping
// ErrReservedSkillFilePath (match it with errors.Is); any other refused path
// is a plain error.
//
// The rules mirror IsSafeFilePath and IsReservedContentPath in upstream
// server/internal/skill, which the contract test cannot check: it only
// reads the handler package.
func NewSkillFilePath(filePath string) (SkillFilePath, error) {
	if !isSafeSkillFilePath(filePath) {
		return SkillFilePath{}, fmt.Errorf("skill file path %q: %w", filePath, errUnsafeSkillFilePath)
	}
	// The server compares the cleaned path without regard to case.
	if strings.EqualFold(path.Clean(filePath), "SKILL.md") {
		return SkillFilePath{}, fmt.Errorf("skill file path %q: %w", filePath, ErrReservedSkillFilePath)
	}
	return SkillFilePath{value: filePath}, nil
}

// String returns the path.
func (p SkillFilePath) String() string {
	return p.value
}

// MarshalJSON writes the path as a JSON string. It fails with
// errUnsafeSkillFilePath for the zero value, which a caller gets by leaving
// SkillFileRequest.Path unset instead of calling NewSkillFilePath.
func (p SkillFilePath) MarshalJSON() ([]byte, error) {
	if p.value == "" {
		return nil, errUnsafeSkillFilePath
	}
	return json.Marshal(p.value)
}

// isSafeSkillFilePath is upstream's IsSafeFilePath.
func isSafeSkillFilePath(filePath string) bool {
	if filePath == "" || strings.Contains(filePath, "\x00") || strings.HasPrefix(filePath, "/") || strings.Contains(filePath, "\\") {
		return false
	}
	// A Windows drive letter, as in "C:notes.md".
	if len(filePath) >= 2 && filePath[1] == ':' && isASCIILetter(filePath[0]) {
		return false
	}
	clean := path.Clean(filePath)
	return clean == filePath && clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func isASCIILetter(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z'
}
