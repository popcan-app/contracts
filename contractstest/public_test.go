package contractstest

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/popcan-app/contracts/bundle"
	"github.com/popcan-app/contracts/ingest"
	"github.com/popcan-app/contracts/publicapi"
)

func TestPublicModels(t *testing.T) {
	publish := func(e *Edge, version int64, m *bundle.Models, news ...bundle.News) {
		b := Bundle(version)
		b.Models, b.News = m, news
		raw, err := Seal(b)
		if err != nil {
			t.Fatal(err)
		}
		e.SetBundle(version, raw)
	}
	ask := func(e *Edge, method, target, tag string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, target, nil)
		if tag != "" {
			r.Header.Set("If-None-Match", tag)
		}
		return serve(e, r)
	}
	e := NewEdge(Config{})
	refused := func(name string, w *httptest.ResponseRecorder, status int, kind ingest.ErrorKind) {
		t.Helper()
		if a := answer(t, w); w.Code != status || a.Error != kind || w.Header().Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("%s: %d %s %v", name, w.Code, a.Error, w.Header())
		}
		if (status == 503 || status == 429) && w.Header().Get("Retry-After") == "" {
			t.Fatalf("%s: no Retry-After", name)
		}
	}
	refused("before any bundle", ask(e, http.MethodGet, publicapi.PathModels, ""), 503, ingest.KindUnavailable)
	publish(e, 1, nil)
	refused("a bundle without models", ask(e, http.MethodGet, publicapi.PathModels, ""), 503, ingest.KindUnavailable)

	publish(e, 2, Models(7))
	first := ask(e, http.MethodGet, publicapi.PathModels, "")
	got, err := publicapi.DecodeModels(first.Body.Bytes())
	if err != nil || first.Code != 200 || !reflect.DeepEqual(got, *Models(7)) {
		t.Fatalf("%d, %v: %+v", first.Code, err, got)
	}
	tag := first.Header().Get("ETag")
	if tag != bundle.ETag(first.Body.Bytes()) || first.Header().Get("Cache-Control") != publicapi.CacheControl {
		t.Fatalf("headers = %v", first.Header())
	}
	publish(e, 3, Models(7), News("other-news", ""))
	if w := ask(e, http.MethodGet, publicapi.PathModels, tag); w.Code != 304 || w.Body.Len() != 0 {
		t.Fatalf("news changed the tag: %d", w.Code)
	}
	if w := ask(e, http.MethodHead, publicapi.PathModels, ""); w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("ETag") != tag {
		t.Fatalf("HEAD: %d, %d bytes", w.Code, w.Body.Len())
	}
	publish(e, 4, Models(8))
	if w := ask(e, http.MethodGet, publicapi.PathModels, tag); w.Code != 200 {
		t.Fatalf("a new list: %d", w.Code)
	}
	for _, query := range []string{"?", "?since=1"} {
		refused(query, ask(e, http.MethodGet, publicapi.PathModels+query, ""), 422, ingest.KindShape)
	}
	e.FailNextRead(ingest.KindRateLimited, time.Second, 1)
	refused("too often", ask(e, http.MethodGet, publicapi.PathModels, ""), 429, ingest.KindRateLimited)

	w := ask(e, http.MethodOptions, publicapi.PathModels, "")
	if w.Code != 204 || w.Header().Get("Access-Control-Max-Age") != "86400" || w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("OPTIONS: %d %v", w.Code, w.Header())
	}
	if w := ask(e, http.MethodPost, publicapi.PathModels, ""); w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD, OPTIONS" {
		t.Fatalf("POST: %d %v", w.Code, w.Header())
	}
	if w := ask(e, http.MethodGet, bundle.PathBundle, ""); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("the bundle is open to other sites")
	}
}
