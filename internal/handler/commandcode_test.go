package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	maxxctx "github.com/awsl-project/maxx/internal/context"
	"github.com/awsl-project/maxx/internal/domain"
	"github.com/awsl-project/maxx/internal/service"
)

func TestCommandCodeSecretsAndProxy(t *testing.T) {
	p := &domain.Provider{Type: "commandcode", ExcludeFromExport: true, Config: &domain.ProviderConfig{ProxyURL: "invalid", CommandCode: &domain.ProviderConfigCommandCode{APIKey: "dummy"}}}
	if sanitizeProviderAfterMutation(p).Config.CommandCode.APIKey != "" || p.Config.CommandCode.APIKey != "dummy" {
		t.Fatal("unsafe redaction")
	}
	result := new(AdminHandler).fetchProviderRuntimeModels(httptest.NewRequest("GET", "/", nil), p)
	if result.Error != "invalid Command Code proxy configuration" {
		t.Fatal(result.Error)
	}
}

func TestCommandCodeBlankKey(t *testing.T) {
	svc := new(service.AdminService)
	for _, create := range []func(http.ResponseWriter, *http.Request, uint64){
		(&AdminHandler{svc: svc}).handleProviders,
		(&SelfServiceHandler{svc: svc}).handleProviders,
	} {
		r := httptest.NewRequest("POST", "/providers", strings.NewReader(`{"type":"commandcode","config":{"commandcode":{"apiKey":"  "}}}`))
		w := httptest.NewRecorder()
		create(w, r.WithContext(maxxctx.WithUserRole(r.Context(), string(domain.UserRoleAdmin))), 0)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "missing Command Code API key") {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
	}
}
