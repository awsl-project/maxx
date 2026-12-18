package commandcode

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"

	"github.com/awsl-project/maxx/internal/adapter/client"
	"github.com/awsl-project/maxx/internal/adapter/provider"
	"github.com/awsl-project/maxx/internal/adapter/provider/custom"
	maxxctx "github.com/awsl-project/maxx/internal/context"
	"github.com/awsl-project/maxx/internal/domain"
	"github.com/awsl-project/maxx/internal/flow"
	"github.com/tidwall/gjson"
)

const BaseURL = "https://api.commandcode.ai/provider/v1"

func init() { provider.RegisterAdapterFactory("commandcode", NewAdapter) }

func NewAdapter(p *domain.Provider) (provider.ProviderAdapter, error) {
	return newAdapter(p, BaseURL)
}

func newAdapter(p *domain.Provider, root string) (provider.ProviderAdapter, error) {
	if p.Config == nil || p.Config.CommandCode == nil || strings.TrimSpace(p.Config.CommandCode.APIKey) == "" {
		return nil, fmt.Errorf("missing Command Code API key")
	}
	key := strings.TrimSpace(p.Config.CommandCode.APIKey)
	synth := *p
	synth.SupportedClientTypes = domain.CanonicalSupportedClientTypes("commandcode", p.SupportedClientTypes)
	cfg := *p.Config
	cfg.Custom = &domain.ProviderConfigCustom{
		BaseURL: root, APIKey: key,
		Disguise: &domain.ProviderConfigCustomDisguise{Type: domain.DisguiseTypeNone},
	}
	synth.Config = &cfg
	return custom.NewAdapterWithRequestHook(&synth, func(c *flow.Ctx, r *http.Request) {
		for _, name := range []string{"X-Api-Key", "X-Goog-Api-Key", "Proxy-Authorization", "Cookie"} {
			r.Header.Del(name)
		}
		r.Header.Set("Authorization", "Bearer "+key)
		switch r.URL.Path {
		case "/provider/v1/chat/completions", "/provider/v1/messages", "/provider/v1/responses":
			id := sessionID(c)
			r.Header.Set("CommandCode-Session-Id", id)
			r.Header.Set("X-Session-Id", id)
		}
	})
}

func validID(id string) bool {
	return len(id) > 0 && len(id) <= 256 && strings.IndexFunc(id, func(r rune) bool { return r < 32 || r > 126 }) < 0
}

func sessionID(c *flow.Ctx) string {
	for _, name := range []string{
		"CommandCode-Session-Id", "X-Session-Id", "X-Claude-Code-Session-Id",
		"Session-Id", "Session_id", "X-Session-Affinity", "X-Deepseek-Harness-Session-Id",
		"Agent-Session-Id", "Conversation-Id", "X-Conversation-Id",
	} {
		for _, headers := range []http.Header{c.Request.Header, flow.GetRequestHeaders(c)} {
			if id := strings.Trim(headers.Get(name), " "); validID(id) {
				return id
			}
		}
	}
	body := flow.GetOriginalRequestBody(c)
	if len(body) == 0 {
		body = flow.GetRequestBody(c)
	}
	for _, path := range []string{"metadata.session_id", "session_id"} {
		if id := gjson.GetBytes(body, path); id.Type == gjson.String && validID(strings.Trim(id.Str, " ")) {
			return strings.Trim(id.Str, " ")
		}
	}
	sid := flow.GetSessionID(c)
	if sid == "" {
		sid = client.NewAdapter().ExtractSessionID(c.Request, body, flow.GetClientType(c))
	}
	if flow.GetClientType(c) == domain.ClientTypeCodex {
		// previous_response_id changes on each turn; a stable cache key takes precedence.
		if cache := gjson.GetBytes(body, "prompt_cache_key"); cache.Type == gjson.String && cache.Str != "" {
			sid = cache.Str
		} else if prev := gjson.GetBytes(body, "previous_response_id"); prev.Type == gjson.String && prev.Str != "" && sid == prev.Str {
			// Use the common metadata/client fallback without Responses-specific IDs.
			req := c.Request
			original, _ := c.Get(flow.KeyOriginalUserAgent)
			if ua, ok := original.(string); ok {
				req = req.Clone(req.Context())
				req.Header.Set("User-Agent", ua)
			}
			sid = client.NewAdapter().ExtractSessionID(req, body, domain.ClientTypeOpenAI)
		}
	}
	// maxx's generated session identifies a client, not an individual transcript.
	var first string
	generated := strings.HasPrefix(sid, "session-") && len(sid) == len("session-")+16
	if generated || !validID(sid) || sid == gjson.GetBytes(body, "metadata.user_id").String() {
		for _, path := range []string{`messages.#(role=="user").content`, `input.#(role=="user").content`, "input.0", "input"} {
			if v := gjson.GetBytes(body, path); v.Exists() {
				first = v.String()
				break
			}
		}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%d:%d:%d:%q:%s", maxxctx.GetTenantID(c.Request.Context()), flow.GetAPITokenID(c), flow.GetProjectID(c), sid, first)
	return fmt.Sprintf("%x", h.Sum(nil))
}
