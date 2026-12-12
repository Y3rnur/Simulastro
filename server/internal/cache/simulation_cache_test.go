package cache

import (
	"sync"
	"testing"

	pb "github.com/yernur/astrophysics_simulation/server/proto"
)

// TestRingBufferWrapAround verifies that pushing more frames than maxSize
// overwrites the oldest frames and returns history in exact chronological order
func TestRingBufferWrapAround(t *testing.T) {
	maxSize := 3
	c := NewSimulationCache(maxSize)

	// push 5 frames into a capacity-3 buffer
	for i := int64(0); i < 5; i++ {
		c.Push(&pb.TelemetryFrame{
			SessionId:   "test-session",
			FrameNumber: i,
			Timestamp:   float64(i) * 0.016,
		})
	}

	total, writeIdx := c.GetStats()
	if total != 5 {
		t.Fatalf("expected totalFrame=5, got %d", total)
	}
	if writeIdx != 2 {
		t.Fatalf("expected writeIndex=2 after 5 pushes into size 3, got %d", writeIdx)
	}

	// only frames 2, 3, 4 should remain, in that exact chronological order
	history := c.GetHistory()
	if len(history) != 3 {
		t.Fatalf("expected history length=3, got %d", len(history))
	}

	expectedFrames := []int64{2, 3, 4}
	for i, want := range expectedFrames {
		if history[i].FrameNumber != want {
			t.Errorf("history[%d]: expected FrameNumber %d, got %d", i, want, history[i].FrameNumber)
		}
	}
}

// TestSimulationCacheReset verifies Reset wipes state cleanly for a new run
func TestSimulationCacheReset(t *testing.T) {
	c := NewSimulationCache(5)
	c.Push(&pb.TelemetryFrame{FrameNumber: 10})
	c.Push(&pb.TelemetryFrame{FrameNumber: 11})

	c.Reset()

	total, writeIdx := c.GetStats()
	if total != 0 || writeIdx != 0 {
		t.Fatalf("expected stats (0, 0) after Reset, got (%d, %d)", total, writeIdx)
	}
	if len(c.GetHistory()) != 0 {
		t.Fatalf("expected empty history after Reset")
	}
}

// TestSessionCacheManagerConcurrency hammers GetOrCreate and Push from multiple goroutines
// to ensure mutex locking prevents data races or duplicate session buffers
func TestSessionCacheManagerConcurrency(t *testing.T) {
	mgr := NewSessionCacheManager(100)
	var wg sync.WaitGroup

	// spawn 20 concurrent goroutines writing 4 shared sessions
	sessions := []string{"sess-A", "sess-B", "sess-C", "sess-D"}
	for g := 0; g < 20; g++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			sessID := sessions[workerID%len(sessions)]
			sc := mgr.GetOrCreate(sessID)
			for f := int64(0); f < 50; f++ {
				sc.Push(&pb.TelemetryFrame{
					SessionId:   sessID,
					FrameNumber: f,
				})
				_ = sc.GetHistory()
			}
		}(g)
	}

	wg.Wait()

	// each of the 4 sessions received 5 workers * 50 frames = 250 frames (capped at 100 in buffer)
	for _, sessID := range sessions {
		sc := mgr.GetOrCreate(sessID)
		total, _ := sc.GetStats()
		if total != 250 {
			t.Errorf("session %s: expected 250 total frames, got %d", sessID, total)
		}
		if len(sc.GetHistory()) != 100 {
			t.Errorf("session %s: expected 100 buffered frames, got %d", sessID, len(sc.GetHistory()))
		}
	}
}
