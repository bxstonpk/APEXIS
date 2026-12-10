package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestResetPasswordUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"a@example.com", "extra"}} {
		var out bytes.Buffer
		err := runResetPassword(args, strings.NewReader("temp-pass-123\n"), &out)
		if err == nil || !strings.Contains(err.Error(), "usage") {
			t.Fatalf("args %v: err = %v", args, err)
		}
	}
}
