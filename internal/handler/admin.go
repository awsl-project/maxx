package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	adapterprovider "github.com/awsl-project/maxx/internal/adapter/provider"
	"github.com/awsl-project/maxx/internal/adapter/provider/bedrock"
	"github.com/awsl-project/maxx/internal/adapter/provider/commandcode"
	"github.com/awsl-project/maxx/internal/adapter/provider/zai"
	maxxctx "github.com/awsl-project/maxx/internal/context"
	"github.com/awsl-project/maxx/internal/cooldown"
	"github.com/awsl-project/maxx/internal/domain"
	"github.com/awsl-project/maxx/internal/pricing"
	"github.com/awsl-project/maxx/internal/privacy"
	"github.com/awsl-project/maxx/internal/repository"
	"github.com/awsl-project/maxx/internal/service"
)

// AdminHandler handles admin API requests over HTTP
// Delegates business logic to AdminService
type AdminHandler struct {
	svc                  *service.AdminService
	backupSvc            *service.BackupService
	userRepo             repository.UserRepository
	logPath              string
	restartFn            func() error
	authEnabled          bool
	providerProxyHandler *ProviderProxyHandler
}

// NewAdminHandler creates a new admin handler
func NewAdminHandler(svc *service.AdminService, backupSvc *service.BackupService, logPath string) *AdminHandler {
	return &AdminHandler{
		svc:         svc,
		backupSvc:   backupSvc,
		logPath:     logPath,
		authEnabled: true,
	}
}

// SetUserRepo sets the user repository for user management endpoints.
func (h *AdminHandler) SetUserRepo(repo repository.UserRepository) {
	h.userRepo = repo
}

// SetRestartFunc sets the restart callback for admin restart endpoint.
func (h *AdminHandler) SetRestartFunc(fn func() error) {
	h.restartFn = fn
}

// SetAuthEnabled sets whether auth is enabled for this handler.
func (h *AdminHandler) SetAuthEnabled(enabled bool) {
	h.authEnabled = enabled
}

func (h *AdminHandler) SetProviderProxyHandler(providerProxyHandler *ProviderProxyHandler) {
	h.providerProxyHandler = providerProxyHandler
}

// ServeHTTP routes admin requests
func (h *AdminHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/admin")
	path = strings.TrimSuffix(path, "/")

	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	resource := parts[1]

	// RBAC check
	if !CheckRBAC(r, resource) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}

	var id uint64
	if len(parts) > 2 && parts[2] != "" {
		id, _ = strconv.ParseUint(parts[2], 10, 64)
	}

	switch resource {
	case "restart":
		h.handleRestart(w, r)
	case "providers":
		if len(parts) == 3 && parts[2] == "bulk-delete" {
			h.handleBulkDeleteProviders(w, r)
		} else if len(parts) == 3 && parts[2] == "bulk-update" {
			h.handleBulkUpdateProviders(w, r)
		} else {
			h.handleProviders(w, r, id)
		}
	case "test-field":
		h.handleTestField(w, r, parts)
	case "routes":
		if len(parts) > 2 && parts[2] == "batch-positions" {
			h.handleBatchUpdateRoutePositions(w, r)
		} else if len(parts) > 2 && parts[2] == "bulk-delete" {
			h.handleBulkDeleteRoutes(w, r)
		} else if len(parts) > 2 && parts[2] == "ttft-probe" {
			h.handleRouteTTFTProbe(w, r)
		} else {
			h.handleRoutes(w, r, id)
		}
	case "privacy":
		handlePrivacy(w, r, h.svc)
	case "projects":
		h.handleProjects(w, r, id, parts)
	case "sessions":
		h.handleSessions(w, r, parts)
	case "retry-configs":
		h.handleRetryConfigs(w, r, id)
	case "routing-strategies":
		h.handleRoutingStrategies(w, r, id)
	case "requests":
		h.handleProxyRequests(w, r, id, parts)
	case "settings":
		h.handleSettings(w, r, parts)
	case "proxy-status":
		h.handleProxyStatus(w, r)
	case "proxy-check":
		h.handleProxyCheck(w, r)
	case "provider-stats":
		h.handleProviderStats(w, r)
	case "cooldowns":
		h.handleCooldowns(w, r, id)
	case "logs":
		h.handleLogs(w, r)
	case "api-tokens":
		h.handleAPITokens(w, r, id)
	case "invite-codes":
		h.handleInviteCodes(w, r, id, parts)
	case "redemption-codes":
		h.handleRedemptionCodes(w, r, id, parts)
	case "model-mappings":
		h.handleModelMappings(w, r, id)
	case "usage-stats":
		h.handleUsageStats(w, r)
	case "dashboard":
		h.handleDashboard(w, r)
	case "response-models":
		h.handleResponseModels(w, r)
	case "backup":
		h.handleBackup(w, r, parts)
	case "pricing":
		h.handlePricing(w, r)
	case "model-prices":
		h.handleModelPrices(w, r, id)
	case "users":
		h.handleUsers(w, r, id, parts)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

func (h *AdminHandler) handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	if h.restartFn == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "restart not supported"})
		return
	}

	go func() {
		if err := h.restartFn(); err != nil {
			log.Printf("[Admin] Restart failed: %v", err)
		}
	}()

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "restarting"})
}

// Provider handlers
func (h *AdminHandler) handleProviders(w http.ResponseWriter, r *http.Request, id uint64) {
	// Check for special endpoints
	path := strings.TrimSuffix(r.URL.Path, "/")
	if strings.HasSuffix(path, "/export") {
		h.handleProvidersExport(w, r)
		return
	}
	if strings.HasSuffix(path, "/import") {
		h.handleProvidersImport(w, r)
		return
	}
	if id > 0 && strings.HasSuffix(path, "/bedrock-models") {
		h.handleBedrockDiscoveredModels(w, r, id)
		return
	}
	if strings.HasSuffix(path, "/runtime-models/preview") {
		h.handleProviderRuntimeModelsPreview(w, r)
		return
	}
	if id > 0 && strings.HasSuffix(path, "/runtime-models") {
		h.handleProviderRuntimeModels(w, r, id)
		return
	}
	if id > 0 && strings.HasSuffix(path, "/model-check") {
		h.handleProviderModelCheck(w, r, id)
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			provider, err := h.svc.GetProvider(tenantID, id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
				return
			}
			writeJSON(w, http.StatusOK, sanitizeProviderAfterMutation(provider))
		} else {
			providers, err := h.svc.GetProviders(tenantID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, sanitizeProvidersForRole(providers, true))
		}
	case http.MethodPost:
		var provider domain.Provider
		if err := json.NewDecoder(r.Body).Decode(&provider); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := h.svc.CreateProvider(tenantID, &provider); err != nil {
			if errors.Is(err, domain.ErrInvalidInput) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, sanitizeProviderAfterMutation(&provider))
	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		// Get existing provider first for merge update
		existing, err := h.svc.GetProvider(tenantID, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
			return
		}
		// Decode the update - for Provider, we expect full object updates from the form,
		// but we still need to preserve ID and timestamps
		var provider domain.Provider
		if err := json.NewDecoder(r.Body).Decode(&provider); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		// Preserve ID, TenantID and timestamps
		provider.ID = existing.ID
		provider.TenantID = existing.TenantID
		provider.CreatedAt = existing.CreatedAt
		if err := h.svc.UpdateProvider(tenantID, &provider); err != nil {
			writeProviderMutationError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, sanitizeProviderAfterMutation(&provider))
	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteProvider(tenantID, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

type providerRuntimeModelsResult struct {
	Available bool     `json:"available"`
	Models    []string `json:"models"`
	Source    string   `json:"source,omitempty"`
	Error     string   `json:"error,omitempty"`
}

func (h *AdminHandler) handleProviderRuntimeModels(w http.ResponseWriter, r *http.Request, id uint64) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	provider, err := h.svc.GetProvider(tenantID, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}

	result := h.fetchProviderRuntimeModels(r, provider)
	writeJSON(w, http.StatusOK, result)
}

func (h *AdminHandler) handleProviderRuntimeModelsPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var provider domain.Provider
	if err := json.NewDecoder(r.Body).Decode(&provider); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	result := h.fetchProviderRuntimeModels(r, &provider)
	writeJSON(w, http.StatusOK, result)
}

func (h *AdminHandler) fetchProviderRuntimeModels(r *http.Request, provider *domain.Provider) providerRuntimeModelsResult {
	if provider == nil || provider.Config == nil {
		return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "provider config unavailable"}
	}

	switch strings.ToLower(strings.TrimSpace(provider.Type)) {
	case "bedrock":
		adapter, ok := h.svc.GetProviderAdapter(provider.ID)
		if !ok {
			return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "bedrock adapter unavailable"}
		}
		bedrockA, ok := adapter.(*bedrock.BedrockAdapter)
		if !ok {
			return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "bedrock adapter unavailable"}
		}
		discovered := bedrockA.DiscoveredModels(r.Context(), true)
		models := make([]string, 0, len(discovered.Models))
		for _, model := range discovered.Models {
			models = append(models, model.ShortName)
		}
		return providerRuntimeModelsResult{Available: discovered.Available, Models: uniqueSortedStrings(models), Source: "bedrock"}
	case "openrouter":
		if provider.Config.OpenRouter == nil || strings.TrimSpace(provider.Config.OpenRouter.APIKey) == "" {
			return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "openrouter api key unavailable"}
		}
		return fetchOpenAICompatibleModels(http.DefaultClient, r, "https://openrouter.ai/api/v1/models", provider.Config.OpenRouter.APIKey, "openrouter")
	case "commandcode":
		if provider.Config.CommandCode == nil || strings.TrimSpace(provider.Config.CommandCode.APIKey) == "" {
			return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "commandcode api key unavailable"}
		}
		client, err := adapterprovider.NewHTTPClient(provider, 10*time.Second, true)
		if err != nil {
			return providerRuntimeModelsResult{Error: "invalid Command Code proxy configuration"}
		}
		defer client.CloseIdleConnections()
		return fetchOpenAICompatibleModels(client, r, commandcode.BaseURL+"/models", provider.Config.CommandCode.APIKey, "commandcode")
	case "zai":
		if provider.Config.Zai == nil || strings.TrimSpace(provider.Config.Zai.APIKey) == "" {
			return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "zai api key unavailable"}
		}
		// z.ai's OpenAI-compatible surface exposes the GLM catalog at
		// .../paas/v4/models (the Anthropic endpoint has no model listing). The root
		// depends on the plan (coding vs standard API), so resolve it centrally.
		return fetchOpenAICompatibleModels(http.DefaultClient, r, zai.OpenAIBaseURL(provider.Config.Zai.Plan)+"/models", provider.Config.Zai.APIKey, "zai")
	case "custom", "newapi":
		// new-api is OpenAI-compatible, so /v1/models discovery works the same way.
		if provider.Config.Custom == nil || strings.TrimSpace(customRuntimeModelsBaseURL(provider.Config.Custom)) == "" {
			return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "custom provider base url unavailable"}
		}
		modelsURL, err := providerModelsURL(customRuntimeModelsBaseURL(provider.Config.Custom))
		if err != nil {
			return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: err.Error()}
		}
		return fetchOpenAICompatibleModels(http.DefaultClient, r, modelsURL, provider.Config.Custom.APIKey, "custom")
	default:
		return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "provider runtime model discovery unsupported"}
	}
}

func customRuntimeModelsBaseURL(custom *domain.ProviderConfigCustom) string {
	if custom == nil {
		return ""
	}
	if custom.ClientBaseURL != nil {
		if baseURL := strings.TrimSpace(custom.ClientBaseURL[domain.ClientTypeOpenAI]); baseURL != "" {
			return baseURL
		}
	}
	return custom.BaseURL
}

func providerModelsURL(baseURL string) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return "", fmt.Errorf("provider base url unavailable")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid provider base url")
	}
	if strings.HasSuffix(parsed.Path, "/v1") {
		return baseURL + "/models", nil
	}
	return baseURL + "/v1/models", nil
}

func fetchOpenAICompatibleModels(client *http.Client, r *http.Request, modelsURL string, apiKey string, source string) providerRuntimeModelsResult {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "build models request failed"}
	}
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "fetch provider models failed: " + err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: fmt.Sprintf("fetch provider models failed: upstream status %d", resp.StatusCode)}
	}

	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return providerRuntimeModelsResult{Available: false, Models: []string{}, Error: "decode provider models failed"}
	}

	models := make([]string, 0, len(payload.Data)+len(payload.Models))
	for _, model := range payload.Data {
		models = append(models, model.ID)
	}
	for _, model := range payload.Models {
		if model.ID != "" {
			models = append(models, model.ID)
		} else {
			models = append(models, model.Name)
		}
	}
	models = uniqueSortedStrings(models)
	return providerRuntimeModelsResult{Available: len(models) > 0, Models: models, Source: source}
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func bulkDeleteErrorStatus(err error) int {
	if errors.Is(err, service.ErrIDsRequired) || errors.Is(err, service.ErrInvalidRouteClientType) {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (h *AdminHandler) handleBulkDeleteProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req domain.ProviderBulkDeleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	result, err := h.svc.BulkDeleteProviders(tenantID, req)
	if err != nil {
		writeJSON(w, bulkDeleteErrorStatus(err), map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (h *AdminHandler) handleBulkUpdateProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req domain.ProviderBulkUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	result, err := h.svc.BulkUpdateProviders(maxxctx.GetTenantID(r.Context()), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// handleBedrockDiscoveredModels surfaces the runtime discovery catalog
// for one Bedrock provider. The response answers "what Claude models can
// this provider actually invoke right now" — built from
// ListInferenceProfiles + ListFoundationModels against the provider's
// real credentials — so operators don't have to maintain a local alias
// table. Available=false means discovery hasn't succeeded (typically
// missing bedrock:ListInferenceProfiles IAM permission).
func (h *AdminHandler) handleBedrockDiscoveredModels(w http.ResponseWriter, r *http.Request, id uint64) {
	// Admin surface: callers are always admin, so GET may trigger a
	// lazy AWS refresh on TTL expiry.
	serveBedrockDiscoveredModels(h.svc, w, r, id, true)
}

// serveBedrockDiscoveredModels is the shared GET/POST handler for the
// Bedrock discovery catalog surface, used by both the admin
// (/api/admin/providers/{id}/bedrock-models) and self-service
// (/api/providers/{id}/bedrock-models) paths. The self-service path is
// what the frontend's default axios baseURL of /api actually hits —
// without this shared handler, the admin-only registration used to 404
// under non-admin deployments.
//
// GET returns the current catalog (triggers a lazy refresh on TTL
// expiry). POST forces an immediate fetch bypassing the TTL and the
// Invalidate() rate-limit — used by the admin UI's refresh button.
func serveBedrockDiscoveredModels(svc *service.AdminService, w http.ResponseWriter, r *http.Request, id uint64, allowLazyRefresh bool) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	tenantID := maxxctx.GetTenantID(r.Context())
	p, err := svc.GetProvider(tenantID, id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	if p.Type != "bedrock" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider is not a bedrock provider"})
		return
	}
	adapter, ok := svc.GetProviderAdapter(id)
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "adapter not initialized"})
		return
	}
	bedrockA, ok := adapter.(*bedrock.BedrockAdapter)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "bedrock adapter type mismatch"})
		return
	}
	if r.Method == http.MethodPost {
		// POST always returns the same shape — available/region/models
		// plus refreshError (empty string on success). Keeping the key
		// present regardless of outcome means the UI doesn't have to
		// branch on its existence.
		result, refreshErr := bedrockA.RefreshDiscoveredModels(r.Context())
		errStr := ""
		if refreshErr != nil {
			errStr = refreshErr.Error()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"available":    result.Available,
			"region":       result.Region,
			"models":       result.Models,
			"refreshError": errStr,
		})
		return
	}
	writeJSON(w, http.StatusOK, bedrockA.DiscoveredModels(r.Context(), allowLazyRefresh))
}

// handleProvidersExport exports all providers as JSON
func (h *AdminHandler) handleProvidersExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	providers, err := h.svc.ExportProviders(tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Set headers for file download
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=providers.json")
	json.NewEncoder(w).Encode(providers)
}

// handleProvidersImport imports providers from JSON
func (h *AdminHandler) handleProvidersImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var providers []*domain.Provider
	if err := json.NewDecoder(r.Body).Decode(&providers); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	result, err := h.svc.ImportProviders(tenantID, providers)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// Route handlers
func (h *AdminHandler) handleRoutes(w http.ResponseWriter, r *http.Request, id uint64) {
	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			route, err := h.svc.GetRoute(tenantID, id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "route not found"})
				return
			}
			writeJSON(w, http.StatusOK, route)
		} else {
			routes, err := h.svc.GetRoutes(tenantID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, routes)
		}
	case http.MethodPost:
		var route domain.Route
		if err := json.NewDecoder(r.Body).Decode(&route); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := h.svc.CreateRoute(tenantID, &route); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, route)
	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		// Get existing route first for merge update
		existing, err := h.svc.GetRoute(tenantID, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "route not found"})
			return
		}
		// Decode partial update into a map to detect which fields were sent
		var updates map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		// Apply updates to existing route (with safe type assertions)
		if v, ok := updates["isEnabled"]; ok {
			if b, ok := v.(bool); ok {
				existing.IsEnabled = b
			}
		}
		// isNative is a server-derived field; ignore client-supplied values.
		if v, ok := updates["projectID"]; ok {
			if f, ok := v.(float64); ok {
				existing.ProjectID = uint64(f)
			}
		}
		if v, ok := updates["clientType"]; ok {
			if s, ok := v.(string); ok {
				existing.ClientType = domain.ClientType(s)
			}
		}
		if v, ok := updates["providerID"]; ok {
			if f, ok := v.(float64); ok {
				existing.ProviderID = uint64(f)
			}
		}
		if v, ok := updates["position"]; ok {
			if f, ok := v.(float64); ok {
				existing.Position = int(f)
			}
		}
		if v, ok := updates["weight"]; ok {
			if f, ok := v.(float64); ok {
				w := int(f)
				if w <= 0 {
					w = 1
				}
				existing.Weight = w
			}
		}
		if v, ok := updates["retryConfigID"]; ok {
			if f, ok := v.(float64); ok {
				existing.RetryConfigID = uint64(f)
			}
		}
		if err := h.svc.UpdateRoute(tenantID, existing); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, existing)
	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteRoute(tenantID, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// Batch update route positions
func (h *AdminHandler) handleBatchUpdateRoutePositions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var updates []domain.RoutePositionUpdate
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	if err := h.svc.BatchUpdateRoutePositions(tenantID, updates); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "positions updated successfully"})
}

func (h *AdminHandler) handleBulkDeleteRoutes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req domain.RouteBulkDeleteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	result, err := h.svc.BulkDeleteRoutes(tenantID, req)
	if err != nil {
		writeJSON(w, bulkDeleteErrorStatus(err), map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// Project handlers
func (h *AdminHandler) handleProjects(w http.ResponseWriter, r *http.Request, id uint64, parts []string) {
	// Check for archive inactive endpoint: /admin/projects/archive-inactive
	if len(parts) > 2 && parts[2] == "archive-inactive" {
		h.handleArchiveInactiveProjects(w, r)
		return
	}

	// Check for by-slug endpoint: /admin/projects/by-slug/{slug}
	if len(parts) > 2 && parts[2] == "by-slug" {
		h.handleProjectBySlug(w, r, parts)
		return
	}
	if len(parts) > 3 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			project, err := h.svc.GetProject(tenantID, id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found"})
				return
			}
			writeJSON(w, http.StatusOK, project)
		} else {
			projects, err := h.svc.GetProjects(tenantID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, projects)
		}
	case http.MethodPost:
		var project domain.Project
		if err := json.NewDecoder(r.Body).Decode(&project); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := h.svc.CreateProject(tenantID, &project); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, project)
	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		// Get existing project first to preserve timestamps
		existing, err := h.svc.GetProject(tenantID, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found"})
			return
		}
		var project domain.Project
		if err := json.NewDecoder(r.Body).Decode(&project); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		// Validate required fields
		if project.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
			return
		}
		if project.Slug == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "slug is required"})
			return
		}
		project.ID = existing.ID
		project.TenantID = existing.TenantID
		project.CreatedAt = existing.CreatedAt
		if err := h.svc.UpdateProject(tenantID, &project); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, project)
	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteProject(tenantID, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// handleProjectBySlug handles GET /admin/projects/by-slug/{slug}

func (h *AdminHandler) handleArchiveInactiveProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var body struct {
		ThresholdDays int `json:"thresholdDays"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if body.ThresholdDays <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "thresholdDays must be positive"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	result, err := h.svc.ArchiveInactiveProjects(tenantID, body.ThresholdDays)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *AdminHandler) handleProjectBySlug(w http.ResponseWriter, r *http.Request, parts []string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	if len(parts) < 4 || parts[3] == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "slug required"})
		return
	}

	slug := parts[3]
	tenantID := maxxctx.GetTenantID(r.Context())
	project, err := h.svc.GetProjectBySlug(tenantID, slug)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found"})
		return
	}
	writeJSON(w, http.StatusOK, project)
}

// Session handlers
// Routes: /admin/sessions, /admin/sessions/{sessionID}/project, /admin/sessions/{sessionID}/reject
func (h *AdminHandler) handleSessions(w http.ResponseWriter, r *http.Request, parts []string) {
	// Check for sub-resource: /admin/sessions/{sessionID}/project
	if len(parts) > 3 && parts[3] == "project" {
		h.handleSessionProject(w, r, parts[2])
		return
	}

	// Check for sub-resource: /admin/sessions/{sessionID}/reject
	if len(parts) > 3 && parts[3] == "reject" {
		h.handleSessionReject(w, r, parts[2])
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		sessions, err := h.svc.GetSessions(tenantID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, sessions)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// handleSessionProject handles PUT /admin/sessions/{sessionID}/project
func (h *AdminHandler) handleSessionProject(w http.ResponseWriter, r *http.Request, sessionID string) {
	if r.Method != http.MethodPut {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	if sessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session ID required"})
		return
	}

	var body struct {
		ProjectID uint64 `json:"projectID"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	result, err := h.svc.UpdateSessionProject(tenantID, sessionID, body.ProjectID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// handleSessionReject handles POST /admin/sessions/{sessionID}/reject
func (h *AdminHandler) handleSessionReject(w http.ResponseWriter, r *http.Request, sessionID string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	if sessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "session ID required"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	session, err := h.svc.RejectSession(tenantID, sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, session)
}

// RetryConfig handlers
func (h *AdminHandler) handleRetryConfigs(w http.ResponseWriter, r *http.Request, id uint64) {
	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			config, err := h.svc.GetRetryConfig(tenantID, id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "retry config not found"})
				return
			}
			writeJSON(w, http.StatusOK, config)
		} else {
			configs, err := h.svc.GetRetryConfigs(tenantID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, configs)
		}
	case http.MethodPost:
		var config domain.RetryConfig
		if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := h.svc.CreateRetryConfig(tenantID, &config); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, config)
	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		// Get existing config first to preserve timestamps
		existing, err := h.svc.GetRetryConfig(tenantID, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "retry config not found"})
			return
		}
		var config domain.RetryConfig
		if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		config.ID = existing.ID
		config.TenantID = existing.TenantID
		config.CreatedAt = existing.CreatedAt
		if err := h.svc.UpdateRetryConfig(tenantID, &config); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, config)
	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteRetryConfig(tenantID, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// RoutingStrategy handlers
func (h *AdminHandler) handleRoutingStrategies(w http.ResponseWriter, r *http.Request, id uint64) {
	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			strategy, err := h.svc.GetRoutingStrategy(tenantID, id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "routing strategy not found"})
				return
			}
			writeJSON(w, http.StatusOK, strategy)
		} else {
			strategies, err := h.svc.GetRoutingStrategies(tenantID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, strategies)
		}
	case http.MethodPost:
		var strategy domain.RoutingStrategy
		if err := json.NewDecoder(r.Body).Decode(&strategy); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := h.svc.CreateRoutingStrategy(tenantID, &strategy); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, strategy)
	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		// Get existing strategy first to preserve timestamps
		existing, err := h.svc.GetRoutingStrategy(tenantID, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "routing strategy not found"})
			return
		}
		var strategy domain.RoutingStrategy
		if err := json.NewDecoder(r.Body).Decode(&strategy); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		strategy.ID = existing.ID
		strategy.TenantID = existing.TenantID
		strategy.CreatedAt = existing.CreatedAt
		if err := h.svc.UpdateRoutingStrategy(tenantID, &strategy); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, strategy)
	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteRoutingStrategy(tenantID, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// parseTimeQuery parses a time query parameter as either a 13-digit millisecond timestamp or RFC3339.
func parseTimeQuery(raw, name string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	if millis, err := strconv.ParseInt(raw, 10, 64); err == nil {
		digits := len(strings.TrimLeft(raw, "-"))
		if digits != 13 {
			return nil, errors.New("invalid " + name + ": expected 13-digit millisecond timestamp or RFC3339")
		}
		t := time.UnixMilli(millis).UTC()
		return &t, nil
	}
	for _, format := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(format, raw); err == nil {
			utc := t.UTC()
			return &utc, nil
		}
	}
	return nil, errors.New("invalid " + name + ": expected millisecond timestamp or RFC3339")
}

func parseProxyRequestFilter(r *http.Request) (*repository.ProxyRequestFilter, error) {
	providerIDStr := r.URL.Query().Get("providerId")
	statusStr := r.URL.Query().Get("status")
	apiTokenIDStr := r.URL.Query().Get("apiTokenId")
	projectIDStr := r.URL.Query().Get("projectId")
	startTimeStr := r.URL.Query().Get("startTime")
	endTimeStr := r.URL.Query().Get("endTime")
	errorModeStr := r.URL.Query().Get("errorMode")
	errorContainsValues := r.URL.Query()["errorContains"]

	if providerIDStr == "" && statusStr == "" && apiTokenIDStr == "" && projectIDStr == "" && startTimeStr == "" && endTimeStr == "" && errorModeStr == "" && len(errorContainsValues) == 0 {
		return nil, nil
	}

	filter := &repository.ProxyRequestFilter{}
	if providerIDStr != "" {
		providerID, err := strconv.ParseUint(providerIDStr, 10, 64)
		if err != nil {
			return nil, errors.New("invalid providerId")
		}
		filter.ProviderID = &providerID
	}
	if statusStr != "" {
		filter.Status = &statusStr
	}
	if apiTokenIDStr != "" {
		apiTokenID, err := strconv.ParseUint(apiTokenIDStr, 10, 64)
		if err != nil {
			return nil, errors.New("invalid apiTokenId")
		}
		filter.APITokenID = &apiTokenID
	}
	if projectIDStr != "" {
		projectID, err := strconv.ParseUint(projectIDStr, 10, 64)
		if err != nil {
			return nil, errors.New("invalid projectId")
		}
		filter.ProjectID = &projectID
	}
	if startTimeStr != "" {
		startTime, err := parseTimeQuery(startTimeStr, "startTime")
		if err != nil {
			return nil, err
		}
		filter.StartTime = startTime
	}
	if endTimeStr != "" {
		endTime, err := parseTimeQuery(endTimeStr, "endTime")
		if err != nil {
			return nil, err
		}
		filter.EndTime = endTime
	}
	if filter.StartTime != nil && filter.EndTime != nil && filter.EndTime.Before(*filter.StartTime) {
		return nil, errors.New("endTime must be greater than or equal to startTime")
	}
	if errorModeStr != "" {
		switch repository.ProxyRequestErrorMode(errorModeStr) {
		case repository.ProxyRequestErrorModeAll, repository.ProxyRequestErrorModeOnly, repository.ProxyRequestErrorModeExclude:
			filter.ErrorMode = repository.ProxyRequestErrorMode(errorModeStr)
		default:
			return nil, errors.New("invalid errorMode")
		}
	}
	for _, value := range errorContainsValues {
		value = strings.TrimSpace(value)
		if value != "" {
			filter.ErrorContainsAny = append(filter.ErrorContainsAny, value)
		}
	}
	if len(filter.ErrorContainsAny) == 1 {
		filter.ErrorContains = &filter.ErrorContainsAny[0]
	}
	return filter, nil
}

func emptyProxyRequestsCursorResult() *service.CursorPaginationResult {
	return &service.CursorPaginationResult{Items: []*domain.ProxyRequest{}}
}

func emptyProxyRequestErrorStats() *repository.ProxyRequestErrorStats {
	return &repository.ProxyRequestErrorStats{
		StatusCounts:     []repository.ProxyRequestCountBucket{},
		HTTPStatusCounts: []repository.ProxyRequestHTTPStatusBucket{},
		ProviderCounts:   []repository.ProxyRequestProviderBucket{},
		ModelCounts:      []repository.ProxyRequestCountBucket{},
		Trend:            []repository.ProxyRequestTrendPoint{},
	}
}

func (h *AdminHandler) userPanelMemberRequestTokenID(r *http.Request, tenantID uint64) (uint64, bool, error) {
	if !h.userPanelMemberUsageStatsEnabled(r) {
		return 0, false, nil
	}

	canonicalToken, err := h.userPanelMemberCanonicalAPIToken(tenantID, maxxctx.GetUserID(r.Context()))
	if err != nil {
		return 0, true, err
	}
	if canonicalToken == nil || canonicalToken.ID == 0 || !canonicalToken.IsEnabled {
		return 0, true, nil
	}
	return canonicalToken.ID, true, nil
}

func (h *AdminHandler) userPanelMemberCanonicalAPIToken(tenantID uint64, userID uint64) (*domain.APIToken, error) {
	if tenantID == 0 || userID == 0 {
		return nil, nil
	}
	tokens, err := findUserPanelAPITokensForUser(h.svc, tenantID, userID)
	if err != nil {
		return nil, err
	}
	return normalizeUserPanelAPITokensForUser(h.svc, tenantID, userID, tokens)
}

func applyUserPanelMemberRequestFilter(filter *repository.ProxyRequestFilter, tokenID uint64) *repository.ProxyRequestFilter {
	if filter == nil {
		filter = &repository.ProxyRequestFilter{}
	} else {
		copy := *filter
		filter = &copy
	}
	filter.APITokenID = &tokenID
	return filter
}

func requestBelongsToUserPanelToken(req *domain.ProxyRequest, tokenID uint64) bool {
	return req != nil && tokenID != 0 && req.APITokenID == tokenID
}

// ProxyRequest handlers
// Routes: /admin/requests, /admin/requests/count, /admin/requests/error-stats, /admin/requests/active, /admin/requests/{id}, /admin/requests/{id}/attempts, /admin/requests/{id}/recalculate-cost
func (h *AdminHandler) handleProxyRequests(w http.ResponseWriter, r *http.Request, id uint64, parts []string) {
	// Check for count endpoint: /admin/requests/count
	if len(parts) > 2 && parts[2] == "count" {
		h.handleProxyRequestsCount(w, r)
		return
	}

	// Check for error stats endpoint: /admin/requests/error-stats
	if len(parts) > 2 && parts[2] == "error-stats" {
		h.handleProxyRequestsErrorStats(w, r)
		return
	}

	// Check for active endpoint: /admin/requests/active
	if len(parts) > 2 && parts[2] == "active" {
		h.handleActiveProxyRequests(w, r)
		return
	}

	// Check for cleanup failed count endpoint: /admin/requests/cleanup-failed-count
	if len(parts) > 2 && parts[2] == "cleanup-failed-count" {
		h.handleCleanupFailedProxyRequestsCount(w, r)
		return
	}

	// Check for cleanup failed endpoint: /admin/requests/cleanup-failed
	if len(parts) > 2 && parts[2] == "cleanup-failed" {
		h.handleCleanupFailedProxyRequests(w, r)
		return
	}

	// Check for sub-resource: /admin/requests/{id}/attempts
	if len(parts) > 3 && parts[3] == "attempts" && id > 0 {
		h.handleProxyUpstreamAttempts(w, r, id)
		return
	}

	// Check for sub-resource: /admin/requests/{id}/recalculate-cost
	if len(parts) > 3 && parts[3] == "recalculate-cost" && id > 0 {
		h.handleRecalculateRequestCost(w, r, id)
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		memberTokenID, memberScoped, err := h.userPanelMemberRequestTokenID(r, tenantID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if id > 0 {
			req, err := h.svc.GetProxyRequest(tenantID, id)
			if err != nil || (memberScoped && !requestBelongsToUserPanelToken(req, memberTokenID)) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "proxy request not found"})
				return
			}
			writeJSON(w, http.StatusOK, req)
		} else {
			limit := 100
			var before, after uint64
			if l := r.URL.Query().Get("limit"); l != "" {
				limit, _ = strconv.Atoi(l)
			}
			if b := r.URL.Query().Get("before"); b != "" {
				before, _ = strconv.ParseUint(b, 10, 64)
			}
			if a := r.URL.Query().Get("after"); a != "" {
				after, _ = strconv.ParseUint(a, 10, 64)
			}

			filter, err := parseProxyRequestFilter(r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}

			if memberScoped {
				if memberTokenID == 0 {
					writeJSON(w, http.StatusOK, emptyProxyRequestsCursorResult())
					return
				}
				filter = applyUserPanelMemberRequestFilter(filter, memberTokenID)
			}

			result, err := h.svc.GetProxyRequestsCursor(tenantID, limit, before, after, filter)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, result)
		}
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// ProxyRequestsCount handler

func (h *AdminHandler) handleCleanupFailedProxyRequestsCount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	filter, err := parseProxyRequestFilter(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	memberTokenID, memberScoped, err := h.userPanelMemberRequestTokenID(r, tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if memberScoped {
		if memberTokenID == 0 {
			writeJSON(w, http.StatusOK, 0)
			return
		}
		filter = applyUserPanelMemberRequestFilter(filter, memberTokenID)
	}
	count, err := h.svc.CountFailedProxyRequests(tenantID, filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, count)
}

func (h *AdminHandler) handleCleanupFailedProxyRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	filter, err := parseProxyRequestFilter(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	memberTokenID, memberScoped, err := h.userPanelMemberRequestTokenID(r, tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if memberScoped {
		if memberTokenID == 0 {
			writeJSON(w, http.StatusOK, &domain.ProxyRequestCleanupFailedResult{})
			return
		}
		filter = applyUserPanelMemberRequestFilter(filter, memberTokenID)
	}
	result, err := h.svc.CleanupFailedProxyRequests(tenantID, filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *AdminHandler) handleProxyRequestsCount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())

	filter, err := parseProxyRequestFilter(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	memberTokenID, memberScoped, err := h.userPanelMemberRequestTokenID(r, tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if memberScoped {
		if memberTokenID == 0 {
			writeJSON(w, http.StatusOK, 0)
			return
		}
		filter = applyUserPanelMemberRequestFilter(filter, memberTokenID)
	}

	count, err := h.svc.GetProxyRequestsCountWithFilter(tenantID, filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, count)
}

func (h *AdminHandler) handleProxyRequestsErrorStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	filter, err := parseProxyRequestFilter(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if filter != nil {
		filter.ErrorMode = repository.ProxyRequestErrorModeAll
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	memberTokenID, memberScoped, err := h.userPanelMemberRequestTokenID(r, tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if memberScoped {
		if memberTokenID == 0 {
			writeJSON(w, http.StatusOK, emptyProxyRequestErrorStats())
			return
		}
		filter = applyUserPanelMemberRequestFilter(filter, memberTokenID)
	}

	stats, err := h.svc.GetProxyRequestErrorStats(tenantID, filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// ActiveProxyRequests handler - returns all requests with PENDING or IN_PROGRESS status
func (h *AdminHandler) handleActiveProxyRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	memberTokenID, memberScoped, err := h.userPanelMemberRequestTokenID(r, tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	requests, err := h.svc.GetActiveProxyRequests(tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if memberScoped {
		filtered := make([]*domain.ProxyRequest, 0, len(requests))
		for _, req := range requests {
			if requestBelongsToUserPanelToken(req, memberTokenID) {
				filtered = append(filtered, req)
			}
		}
		requests = filtered
	}
	writeJSON(w, http.StatusOK, requests)
}

// ProxyUpstreamAttempt handlers
func (h *AdminHandler) handleProxyUpstreamAttempts(w http.ResponseWriter, r *http.Request, proxyRequestID uint64) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	memberTokenID, memberScoped, err := h.userPanelMemberRequestTokenID(r, tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if memberScoped {
		req, err := h.svc.GetProxyRequest(tenantID, proxyRequestID)
		if err != nil || !requestBelongsToUserPanelToken(req, memberTokenID) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "proxy request not found"})
			return
		}
	}
	attempts, err := h.svc.GetProxyUpstreamAttempts(tenantID, proxyRequestID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, attempts)
}

// handleRecalculateRequestCost handles POST /admin/requests/{id}/recalculate-cost
func (h *AdminHandler) handleRecalculateRequestCost(w http.ResponseWriter, r *http.Request, requestID uint64) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	result, err := h.svc.RecalculateRequestCost(tenantID, requestID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Settings handlers
func (h *AdminHandler) handleSettings(w http.ResponseWriter, r *http.Request, parts []string) {
	var key string
	if len(parts) > 2 {
		key = parts[2]
	}

	if key == privacy.SettingKey {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "use the privacy settings API"})
		return
	}

	switch r.Method {
	case http.MethodGet:
		if key != "" {
			value, err := h.svc.GetSetting(key)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": value})
		} else {
			settings, err := h.svc.GetSettings()
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, settings)
		}
	case http.MethodPut, http.MethodPost:
		if key == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key required"})
			return
		}
		var body struct {
			Value string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := h.svc.UpdateSetting(key, body.Value); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, domain.ErrInvalidInput) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"key": key, "value": body.Value})
	case http.MethodDelete:
		if key == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "key required"})
			return
		}
		if err := h.svc.DeleteSetting(key); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, domain.ErrInvalidInput) {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (h *AdminHandler) handleProxyCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(body.URL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "proxy URL required"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	result := adapterprovider.TestProxyConnectivity(ctx, body.URL)
	status := http.StatusOK
	if !result.OK {
		status = http.StatusBadGateway
	}
	writeJSON(w, status, result)
}

// Proxy status handler
func (h *AdminHandler) handleProxyStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, h.svc.GetProxyStatus(r))
}

// Provider stats handler
func (h *AdminHandler) handleProviderStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	tenantID := maxxctx.GetTenantID(r.Context())
	clientType := r.URL.Query().Get("client_type")
	var projectID uint64
	if pidStr := r.URL.Query().Get("project_id"); pidStr != "" {
		projectID, _ = strconv.ParseUint(pidStr, 10, 64)
	}
	stats, err := h.svc.GetProviderStats(tenantID, clientType, projectID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// Logs handler
func (h *AdminHandler) handleLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	limit := 100
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if limit > 1000 {
		limit = 1000
	}

	lines, err := ReadLastNLines(h.logPath, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"lines": lines,
		"count": len(lines),
	})
}

// Cooldowns handler
// GET /admin/cooldowns - list all active cooldowns
// PUT /admin/cooldowns/{id} - set cooldown for a provider until a specific time
// DELETE /admin/cooldowns/{id} - clear cooldown for a provider
func (h *AdminHandler) handleCooldowns(w http.ResponseWriter, r *http.Request, providerID uint64) {
	cm := cooldown.Default()
	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		// Get all active cooldowns, filtered by tenant-owned providers
		cooldowns := cm.GetAllCooldowns()
		providers, _ := h.svc.GetProviders(tenantID)

		// Build provider name map (only tenant's providers)
		providerNames := make(map[uint64]string)
		for _, p := range providers {
			providerNames[p.ID] = p.Name
		}

		// Build response, only include cooldowns for tenant-owned providers
		var result []*cooldown.CooldownInfo
		for key := range cooldowns {
			if _, owned := providerNames[key.ProviderID]; !owned {
				continue
			}
			info := cm.GetCooldownInfo(key.ProviderID, key.ClientType, key.Model, providerNames[key.ProviderID])
			if info != nil {
				result = append(result, info)
			}
		}

		writeJSON(w, http.StatusOK, result)

	case http.MethodPut:
		if providerID == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider id required"})
			return
		}
		// Validate provider belongs to this tenant
		if _, err := h.svc.GetProvider(tenantID, providerID); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
			return
		}
		var body struct {
			UntilTime  string `json:"untilTime"`  // RFC3339 format
			ClientType string `json:"clientType"` // Optional, defaults to empty (global)
			Model      string `json:"model"`      // Optional, empty = all models
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			log.Printf("[Cooldown] PUT /cooldowns/%d: failed to decode body: %v", providerID, err)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("[Cooldown] PUT /cooldowns/%d: received untilTime=%s, clientType=%s, model=%s", providerID, body.UntilTime, body.ClientType, body.Model)
		until, err := time.Parse(time.RFC3339, body.UntilTime)
		if err != nil {
			log.Printf("[Cooldown] PUT /cooldowns/%d: failed to parse untilTime: %v", providerID, err)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid untilTime format"})
			return
		}
		log.Printf("[Cooldown] PUT /cooldowns/%d: setting cooldown until %v", providerID, until)
		cm.SetCooldownUntil(providerID, body.ClientType, body.Model, until)
		log.Printf("[Cooldown] PUT /cooldowns/%d: cooldown set successfully", providerID)
		writeJSON(w, http.StatusOK, map[string]string{"message": "cooldown set"})

	case http.MethodDelete:
		if providerID == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider id required"})
			return
		}
		// Validate provider belongs to this tenant
		if _, err := h.svc.GetProvider(tenantID, providerID); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
			return
		}
		// Clear cooldowns for this provider; optionally filter by clientType and model
		clientType := r.URL.Query().Get("clientType")
		model := r.URL.Query().Get("model")
		cm.ClearCooldown(providerID, clientType, model)
		writeJSON(w, http.StatusOK, map[string]string{"message": "cooldown cleared"})

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// API Token handlers
func (h *AdminHandler) handleAPITokens(w http.ResponseWriter, r *http.Request, id uint64) {
	tenantID := maxxctx.GetTenantID(r.Context())
	path := strings.TrimSuffix(r.URL.Path, "/")
	if strings.HasSuffix(path, "/api-tokens/cleanup-expired") {
		h.handleCleanupExpiredAPITokens(w, r, tenantID)
		return
	}
	if strings.HasSuffix(path, "/api-tokens/quota/recharge") {
		h.handleRechargeAPITokenQuota(w, r, tenantID)
		return
	}

	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			token, err := h.svc.GetAPIToken(tenantID, id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "token not found"})
				return
			}
			writeJSON(w, http.StatusOK, token)
		} else {
			tokens, err := h.svc.GetAPITokens(tenantID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, tokens)
		}
	case http.MethodPost:
		var body struct {
			Name        string  `json:"name"`
			Description string  `json:"description"`
			ProjectID   uint64  `json:"projectID"`
			ExpiresAt   *string `json:"expiresAt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
			return
		}
		var expiresAt *time.Time
		if body.ExpiresAt != nil && *body.ExpiresAt != "" {
			t, err := time.Parse(time.RFC3339, *body.ExpiresAt)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid expiresAt format, use RFC3339"})
				return
			}
			expiresAt = &t
		}
		result, err := h.svc.CreateAPIToken(tenantID, body.Name, body.Description, body.ProjectID, expiresAt)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, result)
	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		existing, err := h.svc.GetAPIToken(tenantID, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "token not found"})
			return
		}
		var body struct {
			Name          *string `json:"name"`
			Description   *string `json:"description"`
			ProjectID     *uint64 `json:"projectID"`
			IsEnabled     *bool   `json:"isEnabled"`
			DevMode       *bool   `json:"devMode"`
			QuotaBalance  *uint64 `json:"quotaBalance"`
			ExpiresAt     *string `json:"expiresAt"`
			ResetValidity *bool   `json:"resetValidity"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.Name != nil {
			if *body.Name == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name cannot be empty"})
				return
			}
			existing.Name = *body.Name
		}
		if body.Description != nil {
			existing.Description = *body.Description
		}
		if body.ProjectID != nil {
			existing.ProjectID = *body.ProjectID
		}
		if body.IsEnabled != nil {
			existing.IsEnabled = *body.IsEnabled
		}
		if body.DevMode != nil {
			existing.DevMode = *body.DevMode
		}
		if body.QuotaBalance != nil {
			existing.QuotaBalance = *body.QuotaBalance
		}
		if body.ExpiresAt != nil {
			if *body.ExpiresAt == "" {
				existing.ExpiresAt = nil
			} else {
				t, err := time.Parse(time.RFC3339, *body.ExpiresAt)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid expiresAt format, use RFC3339"})
					return
				}
				existing.ExpiresAt = &t
			}
		}
		if body.ResetValidity != nil && *body.ResetValidity {
			existing.IsEnabled = true
			existing.ExpiresAt = nil
			existing.LastUsedAt = nil
			existing.LastIP = ""
			existing.LastIPAt = nil
		}
		if err := h.svc.UpdateAPIToken(tenantID, existing); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, existing)
	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteAPIToken(tenantID, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (h *AdminHandler) handleRechargeAPITokenQuota(w http.ResponseWriter, r *http.Request, tenantID uint64) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		IDs    []uint64 `json:"ids"`
		Amount uint64   `json:"amount"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	result, err := h.svc.RechargeAPITokenQuota(tenantID, body.IDs, body.Amount)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, domain.ErrInvalidInput) {
			status = http.StatusBadRequest
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *AdminHandler) handleCleanupExpiredAPITokens(w http.ResponseWriter, r *http.Request, tenantID uint64) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	result, err := h.svc.CleanupExpiredAPITokens(tenantID, time.Now())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Model Mapping handlers
func (h *AdminHandler) handleModelMappings(w http.ResponseWriter, r *http.Request, id uint64) {
	// Check for clear-all endpoint: /admin/model-mappings/clear-all
	path := r.URL.Path
	if strings.HasSuffix(path, "/clear-all") {
		h.handleClearAllModelMappings(w, r)
		return
	}
	// Check for reset-defaults endpoint: /admin/model-mappings/reset-defaults
	if strings.HasSuffix(path, "/reset-defaults") {
		h.handleResetModelMappingsToDefaults(w, r)
		return
	}
	// Check for reorder endpoint: /admin/model-mappings/reorder
	if strings.HasSuffix(path, "/reorder") {
		h.handleReorderModelMappings(w, r)
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())

	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			mapping, err := h.svc.GetModelMapping(tenantID, id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "mapping not found"})
				return
			}
			writeJSON(w, http.StatusOK, mapping)
		} else {
			mappings, err := h.svc.GetModelMappings(tenantID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, mappings)
		}
	case http.MethodPost:
		var mapping domain.ModelMapping
		if err := json.NewDecoder(r.Body).Decode(&mapping); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if mapping.Pattern == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pattern is required"})
			return
		}
		if mapping.Target == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target is required"})
			return
		}
		if err := h.svc.CreateModelMapping(tenantID, &mapping); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, mapping)
	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		existing, err := h.svc.GetModelMapping(tenantID, id)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "mapping not found"})
			return
		}
		var body struct {
			ClientType *string `json:"clientType"`
			Pattern    *string `json:"pattern"`
			Target     *string `json:"target"`
			Priority   *int    `json:"priority"`
			IsEnabled  *bool   `json:"isEnabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if body.ClientType != nil {
			existing.ClientType = domain.ClientType(*body.ClientType)
		}
		if body.Pattern != nil {
			if *body.Pattern == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pattern cannot be empty"})
				return
			}
			existing.Pattern = *body.Pattern
		}
		if body.Target != nil {
			if *body.Target == "" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "target cannot be empty"})
				return
			}
			existing.Target = *body.Target
		}
		if body.Priority != nil {
			existing.Priority = *body.Priority
		}
		if body.IsEnabled != nil {
			existing.IsEnabled = *body.IsEnabled
		}
		if err := h.svc.UpdateModelMapping(tenantID, existing); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, existing)
	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteModelMapping(tenantID, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusNoContent, nil)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// handleClearAllModelMappings handles DELETE /admin/model-mappings/clear-all
func (h *AdminHandler) handleReorderModelMappings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var req domain.ModelMappingReorderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if len(req.OrderedIDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "orderedIDs is required"})
		return
	}
	tenantID := maxxctx.GetTenantID(r.Context())
	if err := h.svc.ReorderModelMappings(tenantID, req); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, domain.ErrInvalidInput) {
			status = http.StatusBadRequest
		} else if errors.Is(err, domain.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	mappings, err := h.svc.GetModelMappings(tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, mappings)
}

func (h *AdminHandler) handleClearAllModelMappings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	if err := h.svc.ClearAllModelMappings(tenantID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "all mappings cleared"})
}

// handleResetModelMappingsToDefaults handles POST /admin/model-mappings/reset-defaults
func (h *AdminHandler) handleResetModelMappingsToDefaults(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	if err := h.svc.ResetModelMappingsToDefaults(tenantID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "mappings reset to defaults"})
}

// Usage Stats handlers
func (h *AdminHandler) handleUsageStats(w http.ResponseWriter, r *http.Request) {
	// Check for recalculate endpoint: /admin/usage-stats/recalculate
	path := r.URL.Path
	if strings.HasSuffix(path, "/recalculate") {
		h.handleRecalculateUsageStats(w, r)
		return
	}
	// Check for recalculate-costs endpoint: /admin/usage-stats/recalculate-costs
	if strings.HasSuffix(path, "/recalculate-costs") {
		h.handleRecalculateCosts(w, r)
		return
	}

	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	// Parse query parameters for filtering
	query := r.URL.Query()
	filter := repository.UsageStatsFilter{}

	// Parse granularity (required, default to "hour")
	granularity := query.Get("granularity")
	switch granularity {
	case "minute":
		filter.Granularity = domain.GranularityMinute
	case "hour":
		filter.Granularity = domain.GranularityHour
	case "day":
		filter.Granularity = domain.GranularityDay
	case "month":
		filter.Granularity = domain.GranularityMonth
	default:
		filter.Granularity = domain.GranularityHour // Default to hour
	}

	// Parse time range (转换到 UTC)
	if startStr := query.Get("start"); startStr != "" {
		if t, err := time.Parse(time.RFC3339, startStr); err == nil {
			utc := t.UTC()
			filter.StartTime = &utc
		}
	}
	if endStr := query.Get("end"); endStr != "" {
		if t, err := time.Parse(time.RFC3339, endStr); err == nil {
			utc := t.UTC()
			filter.EndTime = &utc
		}
	}

	// Parse IDs
	if routeIDStr := query.Get("routeId"); routeIDStr != "" {
		if id, err := strconv.ParseUint(routeIDStr, 10, 64); err == nil {
			filter.RouteID = &id
		}
	}
	if providerIDStr := query.Get("providerId"); providerIDStr != "" {
		if id, err := strconv.ParseUint(providerIDStr, 10, 64); err == nil {
			filter.ProviderID = &id
		}
	}
	if projectIDStr := query.Get("projectId"); projectIDStr != "" {
		if id, err := strconv.ParseUint(projectIDStr, 10, 64); err == nil {
			filter.ProjectID = &id
		}
	}
	if clientType := query.Get("clientType"); clientType != "" {
		filter.ClientType = &clientType
	}
	if apiTokenIDStr := query.Get("apiTokenId"); apiTokenIDStr != "" {
		if id, err := strconv.ParseUint(apiTokenIDStr, 10, 64); err == nil {
			filter.APITokenID = &id
		}
	}
	if model := query.Get("model"); model != "" {
		filter.Model = &model
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	var stats []*domain.UsageStats
	var err error
	if h.userPanelMemberUsageStatsEnabled(r) {
		stats, err = getUserPanelUsageStatsForUser(h.svc, tenantID, maxxctx.GetUserID(r.Context()), filter)
	} else {
		stats, err = h.svc.GetUsageStats(tenantID, filter)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if stats == nil {
		stats = []*domain.UsageStats{}
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *AdminHandler) userPanelMemberUsageStatsEnabled(r *http.Request) bool {
	if maxxctx.GetUserRole(r.Context()) != string(domain.UserRoleMember) || maxxctx.GetUserID(r.Context()) == 0 {
		return false
	}
	settings, err := h.svc.GetSettings()
	if err != nil {
		return false
	}
	return settings["ui_multitenant_enabled"] == "true" && settings["ui_multitenant_layout"] == "user_panel"
}

// handleRecalculateUsageStats handles POST /admin/usage-stats/recalculate
func (h *AdminHandler) handleRecalculateUsageStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	if err := h.svc.RecalculateUsageStats(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "usage stats recalculated successfully"})
}

// handleRecalculateCosts handles POST /admin/usage-stats/recalculate-costs
// Recalculates cost for all attempts using the current price table
func (h *AdminHandler) handleRecalculateCosts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	result, err := h.svc.RecalculateCosts()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// handleResponseModels handles GET /admin/response-models
func (h *AdminHandler) handleResponseModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	names, err := h.svc.GetResponseModelNames()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, names)
}

// handleDashboard handles GET /admin/dashboard
// Returns all dashboard data in a single request
func (h *AdminHandler) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	data, err := h.svc.GetDashboardData(tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, data)
}

// handleBackup routes backup requests
func (h *AdminHandler) handleBackup(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 3 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}

	action := parts[2]
	switch action {
	case "export":
		h.handleBackupExport(w, r)
	case "import":
		h.handleBackupImport(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// handleBackupExport exports all configuration data
func (h *AdminHandler) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	backup, err := h.backupSvc.Export(tenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Set download headers
	filename := "maxx-backup-" + time.Now().Format("2006-01-02") + ".json"
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename="+filename)
	json.NewEncoder(w).Encode(backup)
}

// handleBackupImport imports configuration data from backup
func (h *AdminHandler) handleBackupImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	var backup domain.BackupFile
	if err := json.NewDecoder(r.Body).Decode(&backup); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	// Parse options from query params
	opts := domain.ImportOptions{
		ConflictStrategy: r.URL.Query().Get("conflictStrategy"),
		DryRun:           r.URL.Query().Get("dryRun") == "true",
	}
	if opts.ConflictStrategy == "" {
		opts.ConflictStrategy = "skip"
	}

	tenantID := maxxctx.GetTenantID(r.Context())
	result, err := h.backupSvc.Import(tenantID, &backup, opts)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, result)
}

// handlePricing handles GET /admin/pricing
// Returns the price table for cost calculation display (from database if available)
func (h *AdminHandler) handlePricing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	// Try to get prices from database first
	dbPrices, err := h.svc.GetModelPrices()
	if err == nil && len(dbPrices) > 0 {
		// Convert database prices to PriceTable format
		models := make(map[string]*pricing.ModelPricing)
		for _, p := range dbPrices {
			models[p.ModelID] = &pricing.ModelPricing{
				ModelID:                p.ModelID,
				InputPriceMicro:        p.InputPriceMicro,
				OutputPriceMicro:       p.OutputPriceMicro,
				CacheReadPriceMicro:    p.CacheReadPriceMicro,
				Cache5mWritePriceMicro: p.Cache5mWritePriceMicro,
				Cache1hWritePriceMicro: p.Cache1hWritePriceMicro,
				Has1MContext:           p.Has1MContext,
				Context1MThreshold:     p.Context1MThreshold,
				InputPremiumNum:        p.InputPremiumNum,
				InputPremiumDenom:      p.InputPremiumDenom,
				OutputPremiumNum:       p.OutputPremiumNum,
				OutputPremiumDenom:     p.OutputPremiumDenom,
			}
		}
		priceTable := &pricing.PriceTable{
			Version: "db",
			Models:  models,
		}
		writeJSON(w, http.StatusOK, priceTable)
		return
	}

	// Fallback to default price table
	priceTable := pricing.DefaultPriceTable()
	writeJSON(w, http.StatusOK, priceTable)
}

// handleModelPrices handles CRUD for /admin/model-prices
func (h *AdminHandler) handleModelPrices(w http.ResponseWriter, r *http.Request, id uint64) {
	// Check for special endpoints
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := strings.Split(path, "/")
	modelPricesIndex := -1
	for i, part := range parts {
		if part == "model-prices" {
			modelPricesIndex = i
			break
		}
	}
	if modelPricesIndex < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	tail := parts[modelPricesIndex+1:]
	if len(tail) == 1 && tail[0] == "reset" && r.Method == http.MethodPost {
		h.handleModelPricesReset(w, r)
		return
	}
	if len(tail) == 1 && tail[0] == "export" && r.Method == http.MethodGet {
		h.handleModelPricesExport(w, r)
		return
	}
	if len(tail) == 1 && tail[0] == "import" && r.Method == http.MethodPost {
		h.handleModelPricesImport(w, r)
		return
	}
	if len(tail) > 1 || (len(tail) == 1 && id == 0) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		if id > 0 {
			price, err := h.svc.GetModelPrice(id)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "model price not found"})
				return
			}
			writeJSON(w, http.StatusOK, price)
		} else {
			prices, err := h.svc.GetModelPrices()
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, prices)
		}

	case http.MethodPost:
		var price domain.ModelPrice
		if err := json.NewDecoder(r.Body).Decode(&price); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		if err := h.svc.CreateModelPrice(&price); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		// Refresh calculator cache
		pricing.GlobalCalculator().LoadFromDatabase(mustGetPrices(h.svc))
		writeJSON(w, http.StatusCreated, price)

	case http.MethodPut:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		var price domain.ModelPrice
		if err := json.NewDecoder(r.Body).Decode(&price); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		price.ID = id
		if err := h.svc.UpdateModelPrice(&price); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		// Refresh calculator cache
		pricing.GlobalCalculator().LoadFromDatabase(mustGetPrices(h.svc))
		writeJSON(w, http.StatusOK, price)

	case http.MethodDelete:
		if id == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
			return
		}
		if err := h.svc.DeleteModelPrice(id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		// Refresh calculator cache
		pricing.GlobalCalculator().LoadFromDatabase(mustGetPrices(h.svc))
		writeJSON(w, http.StatusNoContent, nil)

	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// handleModelPricesReset handles POST /admin/model-prices/reset
func (h *AdminHandler) handleModelPricesReset(w http.ResponseWriter, r *http.Request) {
	prices, err := h.svc.ResetModelPricesToDefaults()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// Refresh calculator cache
	pricing.GlobalCalculator().LoadFromDatabase(prices)
	writeJSON(w, http.StatusOK, prices)
}

// handleModelPricesExport handles GET /admin/model-prices/export
func (h *AdminHandler) handleModelPricesExport(w http.ResponseWriter, r *http.Request) {
	file, err := h.svc.ExportModelPrices()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=model-prices.json")
	json.NewEncoder(w).Encode(file)
}

// handleModelPricesImport handles POST /admin/model-prices/import
func (h *AdminHandler) handleModelPricesImport(w http.ResponseWriter, r *http.Request) {
	var file service.ModelPriceImportFile
	if err := json.NewDecoder(r.Body).Decode(&file); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}

	dryRun := false
	if raw := strings.TrimSpace(r.URL.Query().Get("dryRun")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid dryRun"})
			return
		}
		dryRun = parsed
	}

	result, err := h.svc.ImportModelPrices(file, service.ModelPriceImportOptions{
		ConflictStrategy: r.URL.Query().Get("conflictStrategy"),
		DryRun:           dryRun,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if !dryRun && (result.Summary.Imported > 0 || result.Summary.Updated > 0) {
		pricing.GlobalCalculator().LoadFromDatabase(mustGetPrices(h.svc))
	}
	writeJSON(w, http.StatusOK, result)
}

// mustGetPrices is a helper to get prices for refreshing calculator
func mustGetPrices(svc *service.AdminService) []*domain.ModelPrice {
	prices, _ := svc.GetModelPrices()
	return prices
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		json.NewEncoder(w).Encode(data)
	}
}
