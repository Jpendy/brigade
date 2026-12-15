package skips

import "testing"

func TestReasons(t *testing.T) {
	t.Skip("needs Docker")
	t.Skipf("flaky on %s", "windows")
}

func TestNoReasons(t *testing.T) {
	t.Skip()
	t.Skip("  ")
	t.Skipf("")
	t.SkipNow()
}