package commandcode

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/awsl-project/maxx/internal/adapter/provider/custom"
	"github.com/awsl-project/maxx/internal/domain"
	"github.com/awsl-project/maxx/internal/flow"
)

func TestOutbound(t *testing.T) {
	type request struct {
		path    string
		headers http.Header
	}
	seen := make(chan request, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- request{r.URL.Path, r.Header.Clone()}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"type\":\"response.completed\"}\n\ndata: [DONE]\n\n"))
	}))
	defer server.Close()
	root := "http://upstream.invalid/provider/v1"
	p := &domain.Provider{Type: "commandcode", Config: &domain.ProviderConfig{ProxyURL: server.URL, CommandCode: &domain.ProviderConfigCommandCode{APIKey: "sk-test"}}}
	a, err := newAdapter(p, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		client       domain.ClientType
		path, header string
	}{
		{domain.ClientTypeClaude, "/messages", "X-Claude-Code-Session-Id"},
		{domain.ClientTypeOpenAI, "/chat/completions", "X-Session-Affinity"},
		{domain.ClientTypeCodex, "/responses", "Session_id"},
		{domain.ClientTypeOpenAI, "/images/generations", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			path := "/v1" + tc.path
			r := httptest.NewRequest("POST", path, nil)
			r.Header.Set("X-Api-Key", "dummy")
			r.Header.Set("Authorization", "Bearer dummy")
			if tc.header != "" {
				r.Header.Set(tc.header, "conversation")
			}
			c := flow.NewCtx(httptest.NewRecorder(), r)
			c.Set(flow.KeyRequestHeaders, r.Header)
			c.Set(flow.KeyClientType, tc.client)
			c.Set(flow.KeyRequestURI, path)
			c.Set(flow.KeyRequestBody, []byte(`{"model":"test","stream":true}`))
			send := func(want string) {
				t.Helper()
				w := httptest.NewRecorder()
				c.Writer = w
				if err := a.Execute(c, p); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(w.Body.String(), "response.completed") {
					t.Fatalf("stream: %s", w.Body)
				}
				got := <-seen
				if got.path != "/provider"+path || got.headers.Get("Authorization") != "Bearer sk-test" || got.headers.Get("X-Api-Key") != "" {
					t.Fatalf("unexpected outbound request: %v", got)
				}
				for _, h := range []string{"CommandCode-Session-Id", "X-Session-Id"} {
					if got.headers.Get(h) != want {
						t.Errorf("%s = %q, want %q", h, got.headers.Get(h), want)
					}
				}
			}
			if tc.header == "" {
				send("")
				return
			}
			send("conversation")
			r.Header.Del(tc.header)
			c.Set(flow.KeySessionID, "flow-id")
			id := sessionID(c)
			send(id)
			send(id)
			if r.Header.Get("X-Session-Id") != "" {
				t.Fatal("mutated inbound headers")
			}
		})
	}
	other := &domain.Provider{Type: "custom", Config: &domain.ProviderConfig{Custom: &domain.ProviderConfigCustom{BaseURL: server.URL + "/provider/v1", APIKey: "sk-test"}}}
	a, err = custom.NewAdapter(other)
	if err != nil {
		t.Fatal(err)
	}
	c := flow.NewCtx(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/responses", nil))
	c.Set(flow.KeyClientType, domain.ClientTypeCodex)
	c.Set(flow.KeyRequestURI, "/v1/responses")
	c.Set(flow.KeyRequestBody, []byte(`{"stream":true}`))
	if err := a.Execute(c, other); err != nil {
		t.Fatal(err)
	}
	if (<-seen).headers.Get("CommandCode-Session-Id") != "" {
		t.Fatal("modified custom provider")
	}
}

func TestSessionID(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	c := flow.NewCtx(nil, r)
	r.Header.Set("CommandCode-Session-Id", strings.Repeat("a", 256))
	r.Header.Set("X-Session-Id", "second")
	if len(sessionID(c)) != 256 {
		t.Fatal("lost preferred ID")
	}
	for _, bad := range []string{"非ASCII", "a\tb", strings.Repeat("x", 257), ""} {
		r.Header.Set("CommandCode-Session-Id", bad)
		if sessionID(c) != "second" {
			t.Fatal("invalid header accepted")
		}
	}
	r.Header = http.Header{}
	c.Set(flow.KeyRequestBody, []byte(`{"messages":[{"role":"user","content":"one"}]}`))
	id := sessionID(c)
	c.Set(flow.KeyRequestBody, []byte(`{"messages":[{"role":"user","content":"one"},{"role":"user","content":"more"}]}`))
	if sessionID(c) != id {
		t.Fatal("changed across turns")
	}
	c.Set(flow.KeyAPITokenID, uint64(2))
	if sessionID(c) == id {
		t.Fatal("shared across users")
	}
	c.Set(flow.KeyAPITokenID, uint64(0))
	c.Set(flow.KeyRequestBody, []byte(`{"messages":[{"role":"user","content":"two"}]}`))
	if sessionID(c) == id {
		t.Fatal("shared across conversations")
	}
}

func TestResponsesSession(t *testing.T) {
	c := flow.NewCtx(nil, httptest.NewRequest("POST", "/v1/responses", nil))
	c.Set(flow.KeyClientType, domain.ClientTypeCodex)
	c.Set(flow.KeyRequestBody, []byte(`{"prompt_cache_key":"thread","previous_response_id":"a"}`))
	id := sessionID(c)
	c.Set(flow.KeyRequestBody, []byte(`{"prompt_cache_key":"thread","previous_response_id":"b"}`))
	if id != sessionID(c) {
		t.Fatal("changed across responses")
	}
	c.Set(flow.KeyRequestBody, []byte(`{"prompt_cache_key":"other","previous_response_id":"b"}`))
	if id == sessionID(c) {
		t.Fatal("shared across threads")
	}
}

func TestResponsesWithoutCacheKey(t *testing.T) {
	c := flow.NewCtx(nil, httptest.NewRequest("POST", "/v1/responses", nil))
	c.Set(flow.KeyClientType, domain.ClientTypeCodex)
	c.Set(flow.KeyRequestBody, []byte(`{"input":"first"}`))
	c.Request.Header.Set("User-Agent", "client/1")
	want := sessionID(c)
	c.Set(flow.KeyOriginalUserAgent, c.Request.UserAgent())
	c.Request.Header.Set("User-Agent", "override/1")
	for _, prev := range []string{"resp_A", "resp_B"} {
		c.Set(flow.KeySessionID, prev)
		c.Set(flow.KeyRequestBody, []byte(`{"previous_response_id":"`+prev+`","input":[{"role":"user","content":"first"},{"role":"user","content":"next"}]}`))
		if sessionID(c) != want {
			t.Fatal("response ID changed session")
		}
	}
}

func TestFixerRetry(t *testing.T) {
	t.Run("json", func(t *testing.T) { testFixerRetry(t, false) })
	t.Run("stream", func(t *testing.T) { testFixerRetry(t, true) })
}

func testFixerRetry(t *testing.T, stream bool) {
	attempts := make(chan http.Header, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts <- r.Header.Clone()
		if len(attempts) == 1 {
			http.Error(w, "invalid beta flag", 400)
			return
		}
		if !stream {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"type":"message","content":[]}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer server.Close()
	p := &domain.Provider{Type: "commandcode", Config: &domain.ProviderConfig{CommandCode: &domain.ProviderConfigCommandCode{APIKey: "sk-test"}}}
	a, err := newAdapter(p, server.URL+"/provider/v1")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/v1/messages", nil)
	c := flow.NewCtx(httptest.NewRecorder(), r)
	c.Set(flow.KeyClientType, domain.ClientTypeClaude)
	c.Set(flow.KeyRequestURI, r.URL.Path)
	body := `{"model":"test","messages":[{"role":"user","content":"hello"}]}`
	if stream {
		body = `{"stream":true,` + body[1:]
	}
	c.Set(flow.KeyRequestBody, []byte(body))
	if err := a.Execute(c, p); err != nil {
		t.Fatal(err)
	}
	if stream && !strings.Contains(c.Writer.(*httptest.ResponseRecorder).Body.String(), "message_stop") {
		t.Fatal("missing retry stream")
	}
	if len(attempts) != 2 {
		t.Fatalf("attempts: %d", len(attempts))
	}
	first, second := <-attempts, <-attempts
	for _, name := range []string{"CommandCode-Session-Id", "X-Session-Id", "Authorization"} {
		if first.Get(name) == "" || first.Get(name) != second.Get(name) {
			t.Errorf("unstable %s", name)
		}
	}
}
