package websocket

import "testing"

func TestSessionSpeedManagerPopAll(t *testing.T) {
	mgr := &SessionSpeedManager{
		speeds: make(map[string]float64),
	}

	// simulate rapid slider drags for the same session; latest value must overwrite earlier ones
	mgr.SetSpeed("sess-1", 1.5)
	mgr.SetSpeed("sess-1", 4.0)
	mgr.SetSpeed("sess-2", 0.5)

	batch := mgr.PopAll()
	if len(batch) != 2 {
		t.Fatalf("expected 2 session updates, got %d", len(batch))
	}
	if batch["sess-1"] != 4.0 {
		t.Errorf("expected coalesced speed 4.0 for sess-1, got %v", batch["sess-1"])
	}
	if batch["sess-2"] != 0.5 {
		t.Errorf("expected speed 0.5 for sess-2, got %v", batch["sess-2"])
	}

	// second PopAll must return nil since queue was drained
	if empty := mgr.PopAll(); empty != nil {
		t.Errorf("expected nil on subsequent PopAll, got %v", empty)
	}
}
