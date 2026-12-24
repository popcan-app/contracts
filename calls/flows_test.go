package calls

import (
	"encoding/json"
	"testing"
)

type step struct {
	Device  string          `json:"device"`
	Send    json.RawMessage `json:"send"`
	Receive json.RawMessage `json:"receive"`
	Close   int             `json:"close"`
}

type flow struct {
	Name  string `json:"name"`
	Steps []step `json:"steps"`
}

type side struct {
	hello, welcome, state bool
	asked                 map[int64]Message
	sounded               map[int64]string
	used                  map[int64]bool
}

func soundFor(m Message) bool {
	switch m.(type) {
	case Dial, Answer, Listen, Take, Media:
		return true
	}
	return false
}

func TestEveryConversationKeepsTheRules(t *testing.T) {
	var f struct {
		Flows []flow `json:"flows"`
	}
	if err := json.Unmarshal(Flows(), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Flows) == 0 {
		t.Fatal("no conversations")
	}
	for _, fl := range f.Flows {
		t.Run(fl.Name, func(t *testing.T) { play(t, fl.Steps) })
	}
}

func play(t *testing.T, steps []step) {
	sides := map[string]*side{}
	states := map[string]CallState{}
	dialled := map[string]string{}
	for i, s := range steps {
		d := sides[s.Device]
		if d == nil {
			d = &side{asked: map[int64]Message{}, sounded: map[int64]string{}, used: map[int64]bool{}}
			sides[s.Device] = d
		}
		switch {
		case s.Send != nil:
			m, err := DecodeDevice(s.Send)
			if err != nil {
				t.Fatalf("step %d: %v", i, err)
			}
			if _, ok := m.(Hello); ok != !d.hello {
				t.Fatalf("step %d: hello comes first and once", i)
			}
			d.hello = true
			if req := RequestOf(s.Send); req != 0 {
				if d.used[req] || !d.state {
					t.Fatalf("step %d: request %d comes twice or before the state", i, req)
				}
				d.asked[req], d.used[req] = m, true
			}
		case s.Receive != nil:
			m, err := DecodeServer(s.Receive)
			if err != nil {
				t.Fatalf("step %d: %v", i, err)
			}
			receive(t, i, d, m, states, dialled)
		default:
			delete(sides, s.Device)
			if s.Close < 1000 {
				t.Fatalf("step %d does nothing", i)
			}
		}
	}
}

func receive(t *testing.T, i int, d *side, m Message, states map[string]CallState, dialled map[string]string) {
	t.Helper()
	outcome := func(req int64, good bool) {
		asked := d.asked[req]
		if asked == nil {
			t.Fatalf("step %d: request %d was never sent or is answered twice", i, req)
		}
		if good && soundFor(asked) && d.sounded[req] == "" {
			t.Fatalf("step %d: ok before any sound", i)
		}
		delete(d.asked, req)
	}
	switch m := m.(type) {
	case Welcome:
		if !d.hello || d.welcome {
			t.Fatalf("step %d: welcome answers one hello", i)
		}
		d.welcome = true
	case State:
		if !d.welcome {
			t.Fatalf("step %d: a state before the welcome", i)
		}
		d.state = true
		for _, c := range m.Calls {
			if was, ok := states[c.ID]; ok && was != c.State && !was.Leads(c.State) {
				t.Fatalf("step %d: %s went from %s to %s", i, c.ID, was, c.State)
			}
			states[c.ID] = c.State
		}
	case Sound:
		asked := d.asked[m.Req]
		if asked == nil || !soundFor(asked) || d.sounded[m.Req] != "" {
			t.Fatalf("step %d: nobody asked for this sound", i)
		}
		d.sounded[m.Req] = m.Call
		if dial, ok := asked.(Dial); ok {
			if call := dialled[dial.Key]; call != "" && call != m.Call {
				t.Fatalf("step %d: one dial called twice", i)
			}
			dialled[dial.Key] = m.Call
		}
	case OK:
		outcome(m.Req, true)
	case Error:
		outcome(m.Req, false)
	case Caption:
		if states[m.Call] != Active {
			t.Fatalf("step %d: a caption of a call nobody hears", i)
		}
	}
}
