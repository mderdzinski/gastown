package feed

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// TestAddEventConcurrentWithView verifies that addEvent and View can run
// concurrently without data races. Run with -race to detect issues.
func TestAddEventConcurrentWithView(t *testing.T) {
	m := NewModel(nil)
	m.mu.Lock()
	m.width = 80
	m.height = 40
	m.mu.Unlock()

	var wg sync.WaitGroup

	// Writer goroutine: add events rapidly
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			m.addEvent(Event{
				Time:    time.Now(),
				Type:    "update",
				Actor:   "gastown/crew/test",
				Target:  "gt-xyz",
				Message: "test event",
				Rig:     "gastown",
				Role:    "crew",
			})
		}
	}()

	// Reader goroutine: call View() concurrently (the public API)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = m.View()
		}
	}()

	wg.Wait()
}

// TestSetEventChannelConcurrentWithListen verifies that SetEventChannel
// can be called concurrently with listenForEvents without data races.
func TestSetEventChannelConcurrentWithListen(t *testing.T) {
	m := NewModel(nil)

	var wg sync.WaitGroup

	// Writer goroutine: swap event channels
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			ch := make(chan Event, 1)
			m.SetEventChannel(ch)
		}
	}()

	// Reader goroutine: call listenForEvents (reads eventChan)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = m.listenForEvents()
		}
	}()

	wg.Wait()
}

// TestSetTownRootConcurrentWithFetch verifies that SetTownRoot can be called
// concurrently with fetchConvoys without data races.
func TestSetTownRootConcurrentWithFetch(t *testing.T) {
	m := NewModel(nil)

	var wg sync.WaitGroup

	// Writer goroutine: update town root
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			m.SetTownRoot("/tmp/test")
		}
	}()

	// Reader goroutine: call fetchConvoys (reads townRoot)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = m.fetchConvoys()
		}
	}()

	wg.Wait()
}

// TestMultipleWritersConcurrent verifies that multiple goroutines adding
// events concurrently don't cause data races on the events slice or rigs map.
func TestMultipleWritersConcurrent(t *testing.T) {
	m := NewModel(nil)
	m.mu.Lock()
	m.width = 80
	m.height = 40
	m.mu.Unlock()

	var wg sync.WaitGroup

	// Multiple writer goroutines
	for g := 0; g < 5; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				m.addEvent(Event{
					Time:    time.Now(),
					Type:    "create",
					Actor:   "gastown/crew/test",
					Target:  "gt-test",
					Message: "concurrent event",
					Rig:     "gastown",
					Role:    "crew",
				})
			}
		}(g)
	}

	// Concurrent reader
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = m.View()
		}
	}()

	wg.Wait()

	// Verify events were added (some may be deduplicated)
	if len(m.events) == 0 {
		t.Error("expected events to be added")
	}
}

// TestAddEventLocked verifies the locked mutation logic directly.
func TestAddEventLocked(t *testing.T) {
	m := NewModel(nil)

	tests := []struct {
		name       string
		event      Event
		wantUpdate bool
		wantEvents int // expected event count after this event
	}{
		{
			name: "normal event adds to feed",
			event: Event{
				Time:    time.Now(),
				Type:    "create",
				Actor:   "gastown/crew/joe",
				Target:  "gt-abc",
				Message: "created issue",
				Rig:     "gastown",
				Role:    "crew",
			},
			wantUpdate: true,
			wantEvents: 1,
		},
		{
			name: "update with empty target filtered out",
			event: Event{
				Time: time.Now(),
				Type: "update",
			},
			wantUpdate: false,
			wantEvents: 1, // unchanged from previous
		},
		{
			name: "rig info populates agent tree",
			event: Event{
				Time:    time.Now(),
				Type:    "create",
				Actor:   "beads/crew/wolf",
				Target:  "gt-def",
				Message: "wolf event",
				Rig:     "beads",
				Role:    "crew",
			},
			wantUpdate: true,
			wantEvents: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m.mu.Lock()
			got := m.addEventLocked(tc.event)
			m.mu.Unlock()

			if got != tc.wantUpdate {
				t.Errorf("addEventLocked() = %v, want %v", got, tc.wantUpdate)
			}
			if len(m.events) != tc.wantEvents {
				t.Errorf("len(events) = %d, want %d", len(m.events), tc.wantEvents)
			}
		})
	}

	// Verify agent tree was populated
	if _, ok := m.rigs["gastown"]; !ok {
		t.Error("expected gastown rig in tree")
	}
	if _, ok := m.rigs["beads"]; !ok {
		t.Error("expected beads rig in tree")
	}
}

func TestAgentTreeLifecycleRemovesTerminalPolecat(t *testing.T) {
	m := NewModel(nil)
	now := time.Now().UTC()

	for _, line := range []string{
		gtEventJSON(now, "spawn", "gt", map[string]interface{}{
			"rig":     "smokescreen",
			"polecat": "guzzle",
		}),
		gtEventJSON(now.Add(time.Second), "hook", "smokescreen/polecats/guzzle", map[string]interface{}{
			"bead": "sm-xyn",
		}),
	} {
		event := mustParseGtEvent(t, line)
		m.mu.Lock()
		m.addEventLocked(event)
		m.mu.Unlock()
	}

	m.mu.RLock()
	rig, rigOK := m.rigs["smokescreen"]
	var agent *Agent
	var ok bool
	if rigOK {
		agent, ok = rig.Agents["smokescreen/polecats/guzzle"]
	}
	m.mu.RUnlock()
	if !ok {
		t.Fatal("expected spawned and hooked polecat in agent tree")
	}
	if agent.Status != "working" {
		t.Fatalf("agent status = %q, want working", agent.Status)
	}
	if _, ok := rig.Agents["gt"]; ok {
		t.Fatal("dispatcher actor gt should not be tracked as a rig agent")
	}

	done := mustParseGtEvent(t, gtEventJSON(now.Add(2*time.Second), "done", "smokescreen/polecats/guzzle", map[string]interface{}{
		"bead":   "sm-xyn",
		"branch": "polecat/guzzle/sm-xyn@test",
	}))
	m.mu.Lock()
	m.addEventLocked(done)
	m.mu.Unlock()

	m.mu.RLock()
	_, rigExists := m.rigs["smokescreen"]
	eventCount := len(m.events)
	m.mu.RUnlock()
	if rigExists {
		t.Fatal("terminal done event should remove the polecat from the live tree")
	}
	if eventCount != 3 {
		t.Fatalf("event history length = %d, want 3", eventCount)
	}
}

func TestAgentTreeSessionDeathAliasRemovesPolecat(t *testing.T) {
	m := NewModel(nil)
	now := time.Now().UTC()

	hook := mustParseGtEvent(t, gtEventJSON(now, "hook", "smokescreen/polecats/guzzle", map[string]interface{}{
		"bead": "sm-xyn",
	}))
	m.mu.Lock()
	m.addEventLocked(hook)
	m.mu.Unlock()

	death := mustParseGtEvent(t, gtEventJSON(now.Add(time.Second), "session_death", "sm-guzzle", map[string]interface{}{
		"agent":   "unknown",
		"caller":  "gt doctor",
		"reason":  "zombie cleanup",
		"session": "sm-guzzle",
	}))
	m.mu.Lock()
	m.addEventLocked(death)
	m.mu.Unlock()

	m.mu.RLock()
	_, rigExists := m.rigs["smokescreen"]
	m.mu.RUnlock()
	if rigExists {
		t.Fatal("session_death alias sm-guzzle should remove smokescreen/polecats/guzzle")
	}
}

func TestAgentTreeTerminalEventDoesNotRemoveSameNameInOtherRig(t *testing.T) {
	m := NewModel(nil)
	now := time.Now().UTC()

	for _, actor := range []string{
		"smokescreen/polecats/guzzle",
		"bluecove/polecats/guzzle",
	} {
		hook := mustParseGtEvent(t, gtEventJSON(now, "hook", actor, map[string]interface{}{
			"bead": "rig-work",
		}))
		m.mu.Lock()
		m.addEventLocked(hook)
		m.mu.Unlock()
	}

	done := mustParseGtEvent(t, gtEventJSON(now.Add(time.Second), "done", "smokescreen/polecats/guzzle", map[string]interface{}{
		"bead": "sm-work",
	}))
	m.mu.Lock()
	m.addEventLocked(done)
	m.mu.Unlock()

	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.rigs["smokescreen"]; ok {
		t.Fatal("expected smokescreen/guzzle to be removed")
	}
	bluecove, ok := m.rigs["bluecove"]
	if !ok {
		t.Fatal("expected bluecove rig to remain")
	}
	if _, ok := bluecove.Agents["bluecove/polecats/guzzle"]; !ok {
		t.Fatal("fully-qualified terminal event should not remove same-name polecat in another rig")
	}
}

func TestAgentTreeSlingTracksTargetNotDispatcher(t *testing.T) {
	m := NewModel(nil)
	event := mustParseGtEvent(t, gtEventJSON(time.Now().UTC(), "sling", "mayor", map[string]interface{}{
		"bead":   "sm-123",
		"target": "smokescreen/polecats/rust",
	}))

	m.mu.Lock()
	m.addEventLocked(event)
	m.mu.Unlock()

	m.mu.RLock()
	defer m.mu.RUnlock()
	rig, ok := m.rigs["smokescreen"]
	if !ok {
		t.Fatal("expected smokescreen rig in agent tree")
	}
	if _, ok := rig.Agents["smokescreen/polecats/rust"]; !ok {
		t.Fatal("expected sling target in agent tree")
	}
	if _, ok := rig.Agents["mayor"]; ok {
		t.Fatal("dispatcher actor mayor should not be tracked as a rig agent")
	}
}

func gtEventJSON(ts time.Time, eventType, actor string, payload map[string]interface{}) string {
	event := GtEvent{
		Timestamp:  ts.Format(time.RFC3339),
		Source:     "gt",
		Type:       eventType,
		Actor:      actor,
		Payload:    payload,
		Visibility: "feed",
	}
	data, err := json.Marshal(event)
	if err != nil {
		panic(fmt.Sprintf("marshal gt event: %v", err))
	}
	return string(data)
}

func mustParseGtEvent(t *testing.T, line string) Event {
	t.Helper()
	event := parseGtEventLine(line)
	if event == nil {
		t.Fatalf("parseGtEventLine(%s) returned nil", line)
	}
	return *event
}

// TestEventsHistoryLimit verifies that the events slice doesn't grow beyond
// maxEventHistory.
func TestEventsHistoryLimit(t *testing.T) {
	m := NewModel(nil)

	// Add more than maxEventHistory events
	for i := 0; i < maxEventHistory+100; i++ {
		m.mu.Lock()
		m.addEventLocked(Event{
			Time:    time.Now().Add(time.Duration(i) * time.Millisecond),
			Type:    "create",
			Actor:   "gastown/crew/test",
			Target:  "gt-test",
			Message: "event",
			Rig:     "gastown",
			Role:    "crew",
		})
		m.mu.Unlock()
	}

	if len(m.events) > maxEventHistory {
		t.Errorf("events exceeded maxEventHistory: got %d, max %d",
			len(m.events), maxEventHistory)
	}
}

// TestViewConcurrentWithWindowResize verifies that View and WindowSizeMsg
// updates can run concurrently without data races on width/height.
func TestViewConcurrentWithWindowResize(t *testing.T) {
	m := NewModel(nil)
	m.mu.Lock()
	m.width = 80
	m.height = 40
	m.mu.Unlock()

	var wg sync.WaitGroup

	// Writer goroutine: send WindowSizeMsg updates
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			m.Update(tea.WindowSizeMsg{Width: 80 + i, Height: 40 + i})
		}
	}()

	// Reader goroutine: call View() concurrently
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = m.View()
		}
	}()

	wg.Wait()
}

// TestViewConcurrentWithKeyHandling verifies that View and handleKey
// focus/help toggles can run concurrently without data races.
func TestViewConcurrentWithKeyHandling(t *testing.T) {
	m := NewModel(nil)
	m.mu.Lock()
	m.width = 80
	m.height = 40
	m.mu.Unlock()

	var wg sync.WaitGroup

	// Writer goroutine: toggle help and cycle panels
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			m.Update(tea.KeyMsg{Type: tea.KeyTab})
			m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
		}
	}()

	// Reader goroutine: call View() concurrently
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			_ = m.View()
		}
	}()

	wg.Wait()
}
