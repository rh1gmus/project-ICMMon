package main

import "testing"

func TestRunFlags(t *testing.T) {
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"--version"}, 0},
		{[]string{"-h"}, 0},
		{[]string{"--sort", "bogus"}, 2},
		{[]string{"a", "b"}, 2},
		{[]string{"--style", "neon"}, 2},
		{[]string{"--style", "dark", "/no/such/folder/for/icmmon"}, 1},
	}
	for _, c := range cases {
		if got := run(c.args); got != c.code {
			t.Errorf("run(%v) = %d, want %d", c.args, got, c.code)
		}
	}
}
