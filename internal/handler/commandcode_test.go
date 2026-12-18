package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/awsl-project/maxx/internal/domain"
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
