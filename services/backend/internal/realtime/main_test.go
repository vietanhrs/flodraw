package realtime

import (
	"testing"

	"go.uber.org/goleak"
)

// TestMain enforces zero-goroutine-leaks across this package's tests.
// The hub spawns one write-pump and one reauth goroutine per accepted
// connection; a regression that fails to wait on either of them would
// surface here as a leak instead of a silent goroutine accumulation.
func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}
