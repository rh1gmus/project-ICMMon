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
		{[]string{"--theme", "list"}, 0},
		{[]string{"--theme", "bogus"}, 2},
		{[]string{"--theme", "NEON", "--no-bg", "/no/such/folder/for/icmmon"}, 1},
	}
	for _, c := range cases {
		if got := run(c.args); got != c.code {
			t.Errorf("run(%v) = %d, want %d", c.args, got, c.code)
		}
	}
}

func TestThemeFromEnvironment(t *testing.T) {
	t.Setenv("ICMMON_THEME", "bogus")
	if got := run([]string{"/no/such/folder/for/icmmon"}); got != 2 {
		t.Errorf("ICMMON_THEME=bogus: got %d, want 2", got)
	}
	t.Setenv("ICMMON_THEME", "cream")
	if got := run([]string{"/no/such/folder/for/icmmon"}); got != 1 {
		t.Errorf("ICMMON_THEME=cream: got %d, want 1 (theme accepted, folder missing)", got)
	}
	// The flag wins over the environment.
	t.Setenv("ICMMON_THEME", "bogus")
	if got := run([]string{"--theme", "matrix", "/no/such/folder/for/icmmon"}); got != 1 {
		t.Errorf("--theme over ICMMON_THEME: got %d, want 1", got)
	}
}
