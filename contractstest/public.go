package contractstest

import (
	"net/http"
	"strconv"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/publicapi"
)

func (e *Edge) getModels(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", publicapi.AllowOrigin)
	h.Set("Access-Control-Expose-Headers", publicapi.ExposeHeaders)
	if kind, retry, _, refused := e.gateRead(""); refused {
		e.refuse(w, e.now(), kind, retry, "")
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		e.refuse(w, e.now(), ingest.KindShape, 0, "")
		return
	}
	body, ok := e.models()
	if !ok {
		e.refuse(w, e.now(), ingest.KindUnavailable, time.Minute, "")
		return
	}
	tag := bundle.ETag(body)
	h.Set("ETag", tag)
	h.Set("Cache-Control", publicapi.CacheControl)
	if bundle.ETagMatches(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func (e *Edge) models() ([]byte, bool) {
	e.mu.Lock()
	raw := e.bundleRaw
	e.mu.Unlock()
	env, err := bundle.DecodeEnvelope(raw)
	if err != nil {
		return nil, false
	}
	b, err := bundle.OpenBundle(Public(RootKey()), env, e.now())
	if err != nil || b.Models == nil {
		return nil, false
	}
	body, err := publicapi.EncodeModels(*b.Models)
	return body, err == nil
}

func (e *Edge) optionsModels(w http.ResponseWriter, _ *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", publicapi.AllowOrigin)
	h.Set("Access-Control-Allow-Methods", publicapi.AllowMethods)
	h.Set("Access-Control-Allow-Headers", publicapi.AllowHeaders)
	h.Set("Access-Control-Max-Age", strconv.Itoa(int(publicapi.MaxAge/time.Second)))
	w.WriteHeader(http.StatusNoContent)
}
