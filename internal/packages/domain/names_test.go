package domain

import (
	"errors"
	"testing"
)

func TestValidateRequestPath(t *testing.T) {
	for _, valid := range []string{"/", "/a", "/a/b", "/a.b", "/a-b_c"} {
		if err := ValidateRequestPath(valid); err != nil {
			t.Errorf("ValidateRequestPath(%q) = %v", valid, err)
		}
	}
	for _, invalid := range []string{
		"", "noslash", `/a\b`, "/a\x00b", "/a?b", "/a#b", "/a/", "/a//b",
		"/a/./b", "/a/../b", "/a\x01b", "/a\x7fb",
	} {
		if err := ValidateRequestPath(invalid); !errors.Is(err, ErrInvalidRequestPath) {
			t.Errorf("ValidateRequestPath(%q) = %v, want ErrInvalidRequestPath", invalid, err)
		}
	}
}
