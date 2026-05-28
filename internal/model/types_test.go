package model

import (
	"reflect"
	"strings"
	"testing"
)

// TestContribution_NoForbiddenFields guards the PRD §5.5.4 privacy boundary:
// source code, file contents, and diff bodies must NEVER reach the LLM layer.
// We enforce this structurally — the Contribution struct (the only data
// shipped into prompt assembly) must not carry any field that could hold
// such content. If you legitimately need one of these names, update PRD
// §5.5.4 first and audit every prompt template before relaxing the test.
func TestContribution_NoForbiddenFields(t *testing.T) {
	forbidden := []string{
		"Diff", "Diffs", "Patch", "Patches",
		"Source", "Sources", "SourceCode",
		"Content", "Contents", "FileContent", "FileContents", "Body",
		"Secret", "Secrets", "Token", "Tokens", "Credential", "Credentials",
	}
	typ := reflect.TypeOf(Contribution{})
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Name
		for _, f := range forbidden {
			if strings.EqualFold(name, f) {
				t.Errorf("model.Contribution has forbidden field %q — violates privacy invariant (PRD §5.5.4)", name)
			}
		}
	}
}
