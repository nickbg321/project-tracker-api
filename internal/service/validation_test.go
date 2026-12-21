package service

import (
	"errors"
	"strings"
	"testing"
)

func TestValidationMessages(t *testing.T) {
	limit, offset, status := int32(101), int32(-1), Status("late")
	long := strings.Repeat("a", 5001)
	for _, tt := range []struct {
		input any
		want  string
	}{
		{ProjectInput{Name: " "}, "name must not be blank"},
		{ProjectInput{Name: "a\x00"}, "name must not contain NUL characters"},
		{ProjectInput{Name: "a", Description: long}, "description must be a maximum of 5,000 characters in length"},
		{TaskInput{Description: "a", Status: &status}, "status must be one of [open in_progress done]"},
		{PageRequest{Limit: &limit}, "limit must be 100 or less"},
		{PageRequest{Offset: &offset}, "offset must be 0 or greater"},
	} {
		var invalid *ValidationError
		if err := check(tt.input); !errors.As(err, &invalid) || len(invalid.Fields) != 1 {
			t.Errorf("err = %v, want one invalid field", err)
		} else if got := invalid.Fields[0].Message; got != tt.want {
			t.Errorf("message = %q, want %q", got, tt.want)
		}
	}
}

// Without a translation, the validator describes its own tags. Users must not
// see that. "eq_ignore_case" is a rule the package does not translate.
func TestUntranslatedRuleIsGeneric(t *testing.T) {
	var invalid *ValidationError
	err := check(struct {
		Name string `validate:"eq_ignore_case=x"`
	}{"y"})
	if !errors.As(err, &invalid) || invalid.Fields[0].Message != "name is invalid" {
		t.Errorf("got %+v, want the generic message", invalid)
	}
}
