package main

import (
	"context"
	"testing"

	"github.com/donseba/expronaut"
)

func TestFormatResult(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{`0.1 + 0.2`, `0.3`},
		{`0.3 - 0.1`, `0.2`},
		{`1.1 * 3`, `3.3`},
		{`sqrt(2) ^ 2`, `2`},
		{`5 / 2`, `2.5`},
		{`6 / 2`, `3`},
		{`10 / 3`, `3.33333333333333`},
		{`2 ^ 40`, `1099511627776`},
		{`9007199254740993`, `9007199254740993`},
		{`"text"`, `text`},
		{`1 < 2`, `true`},
		{`max(sort(int[3, 1, 2]))`, `3`},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			out, err := expronaut.Evaluate(context.Background(), tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if got := formatResult(out); got != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, got)
			}
		})
	}
}
