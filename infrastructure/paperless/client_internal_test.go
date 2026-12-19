package paperless

import "testing"

// TestRespSize_Nil verifies that respSize guards against a nil response
// (e.g. when the request itself failed), returning 0 instead of panicking.
func TestRespSize_Nil(t *testing.T) {
	t.Parallel()

	if got := respSize(nil); got != 0 {
		t.Errorf("respSize(nil) = %d, want 0", got)
	}
}

// TestRespStatus_Nil verifies that respStatus guards against a nil response,
// returning 0 instead of panicking.
func TestRespStatus_Nil(t *testing.T) {
	t.Parallel()

	if got := respStatus(nil); got != 0 {
		t.Errorf("respStatus(nil) = %d, want 0", got)
	}
}
