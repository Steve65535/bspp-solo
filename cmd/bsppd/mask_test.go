package main

import "testing"

func TestMaskDSN(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{
			"postgres://bspp:secret@localhost:5432/bspp?sslmode=disable",
			"postgres://bspp:***@localhost:5432/bspp?sslmode=disable",
		},
		{
			"postgres://bspp@localhost:5432/bspp",
			"postgres://bspp@localhost:5432/bspp",
		},
		{
			"not-a-url",
			"***",
		},
	}
	for _, tc := range cases {
		got := maskDSN(tc.input)
		if got != tc.want {
			t.Errorf("maskDSN(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
