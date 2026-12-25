// Package multicatest holds what the tests of several packages share: a fake
// Multica server for the tests that run without a real one, recorders for
// the tests that drive Terraform, and the environment of the acceptance
// tests.
//
// A test of the fake server registers the routes it needs, with the patterns of
// [http.ServeMux], and reads back the requests the server received. Every
// other route answers 404, so a request sent to the wrong endpoint fails
// instead of passing on a default answer.
//
// The package does not import internal/client, so the client's own tests
// can use it. Each test package builds its client from [Server.URL].
package multicatest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// ServerVersion is the version the server reports on GET /api/config.
const ServerVersion = "v0.17.4"

// Request is a request the server received.
type Request struct {
	Method, Path string
	Header       http.Header
	Body         []byte
}

// Server is a fake Multica server. Its methods are safe to call from the
// test while the server handles requests.
type Server struct {
	// URL is the server's base URL, as the provider's server_url takes it.
	URL string

	mux      *http.ServeMux
	mutex    sync.Mutex
	requests []Request
}

// Start starts a server that answers GET /api/config, and 404 on every
// other route, and stops it when the test ends.
func Start(t *testing.T) *Server {
	t.Helper()
	s := &Server{mux: http.NewServeMux()}
	// The catch-all also turns a route matched with another method into a
	// 404; without it the mux would answer 405.
	s.mux.HandleFunc("/", http.NotFound)
	s.AnswerJSON("GET /api/config", http.StatusOK, map[string]string{"server_version": ServerVersion})

	httpServer := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(httpServer.Close)
	s.URL = httpServer.URL
	return s
}

// Handle serves the requests matching pattern with handler. The pattern is
// written as for [http.ServeMux], for example "PUT /api/squads/{id}".
func (s *Server) Handle(pattern string, handler http.HandlerFunc) {
	s.mux.HandleFunc(pattern, handler)
}

// AnswerJSON answers the requests matching pattern with status and body
// encoded as JSON. A nil body sends the status alone.
func (s *Server) AnswerJSON(pattern string, status int, body any) {
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			panic("multicatest: encoding the answer to " + pattern + ": " + err.Error())
		}
	}
	s.Handle(pattern, func(w http.ResponseWriter, _ *http.Request) {
		if encoded != nil {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		_, _ = w.Write(encoded)
	})
}

// Requests returns the requests received so far, in arrival order.
func (s *Server) Requests() []Request {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return slices.Clone(s.requests)
}

// serve records the request, then hands it to the registered routes with
// its body still readable.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "reading the request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	s.requests = append(s.requests, Request{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
	s.mutex.Unlock()

	r.Body = io.NopCloser(bytes.NewReader(body))
	s.mux.ServeHTTP(w, r)
}
