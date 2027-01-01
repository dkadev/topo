package tool

import "testing"

func TestWorkers(t *testing.T) {
	cfg := Config{}
	if got := cfg.Workers(25); got != 25 {
		t.Errorf("unset Threads: Workers = %d, want 25", got)
	}
	cfg.Threads = 12
	if got := cfg.Workers(25); got != 12 {
		t.Errorf("override: Workers = %d, want 12", got)
	}
}
