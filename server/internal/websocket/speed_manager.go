package websocket

import "sync"

type SessionSpeedManager struct {
	mu     sync.Mutex
	speeds map[string]float64 // sessionID -> latest multiplier
}

var GlobalSpeedManager = &SessionSpeedManager{
	speeds: make(map[string]float64),
}

func (m *SessionSpeedManager) SetSpeed(sessionID string, mult float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.speeds[sessionID] = mult
}

// PopAll returns all pending session speed updates and clears them
func (m *SessionSpeedManager) PopAll() map[string]float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.speeds) == 0 {
		return nil
	}
	batch := m.speeds
	m.speeds = make(map[string]float64) // reset for next tick
	return batch
}
