package contractstest

import (
	"net/http"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/sign"
	"github.com/popcan-app/contracts/tickets"
)

func TestEveryContextOnEveryPath(t *testing.T) {
	alice := ident(t, 1)
	own := "/v2/ids/" + alice.ID()
	for _, route := range []struct {
		method, path, context string
	}{
		{http.MethodPost, ingest.PathBatches, sign.ContextIngest},
		{http.MethodGet, bundle.PathState(alice.ID()), sign.ContextIngest},
		{http.MethodPost, own + "/delete", sign.ContextIngest},
		{http.MethodPost, own + "/export", sign.ContextIngest},
		{http.MethodGet, own + "/export", sign.ContextExportRead},
		{http.MethodPost, ingest.PathStatisticsDelete(alice.ID()), sign.ContextStatisticsDelete},
		{http.MethodPost, tickets.Path(alice.ID()), sign.ContextTicketSend},
		{http.MethodGet, tickets.Path(alice.ID()), sign.ContextTicketRead},
	} {
		for _, context := range sign.Contexts() {
			edge := NewEdge(Config{})
			r, err := http.NewRequestWithContext(t.Context(), route.method, route.path, http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			sentAt := sign.FormatSentAt(Epoch())
			r.Header.Set(sign.HeaderID, alice.ID())
			r.Header.Set(sign.HeaderSentAt, sentAt)
			r.Header.Set(sign.HeaderSignature, sign.EncodeSignature(alice.Sign(context, sign.Message(route.method, route.path, sentAt, nil))))
			w := serve(edge, r)
			if passed := w.Code != http.StatusUnauthorized; passed != (context == route.context) {
				t.Errorf("%s %s under %s: %d", route.method, route.path, context, w.Code)
			}
		}
	}
}

func TestALateTextDoesNotOpenWhatTheOtherServerClosed(t *testing.T) {
	s := newServer(t)
	text := s.letter(tickets.KindText, tickets.NewID())
	s.send(s.letter(tickets.KindHello, ""), text)
	s.take()
	s.wait(time.Minute)
	late := s.letter(tickets.KindText, text.Ticket)
	s.wait(time.Minute)
	s.must(s.desk.Close(s.who.ID(), text.Ticket, tickets.ByYou))
	s.send(late)
	s.take()
	if th := s.thread(text.Ticket); th.State != tickets.StateClosed {
		t.Fatalf("thread = %+v", th)
	}
	s.wait(time.Minute)
	s.send(s.letter(tickets.KindText, text.Ticket))
	s.take()
	if th := s.thread(text.Ticket); th.State != tickets.StateWaitsUs {
		t.Fatalf("thread = %+v", th)
	}
}
