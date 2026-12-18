package service

import (
	"errors"
	"fmt"
	"testing"

	provideradapter "github.com/awsl-project/maxx/internal/adapter/provider"
	"github.com/awsl-project/maxx/internal/domain"
	"github.com/awsl-project/maxx/internal/repository/sqlite"
)

func TestAdminServiceProviderMaxConcurrencyIsPersistedAndNormalized(t *testing.T) {
	db, err := sqlite.NewDBWithDSN("sqlite://:memory:")
	if err != nil {
		t.Fatalf("NewDBWithDSN() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	repo := sqlite.NewProviderRepository(db)
	svc := NewAdminService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "", nil, nil, nil)
	provider := &domain.Provider{Name: "limited", Type: "custom", MaxConcurrency: -3}
	if err := svc.CreateProvider(domain.DefaultTenantID, provider); err != nil {
		t.Fatalf("CreateProvider() error = %v", err)
	}
	created, err := repo.GetByID(domain.DefaultTenantID, provider.ID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if created.MaxConcurrency != 0 {
		t.Fatalf("created max concurrency = %d, want 0", created.MaxConcurrency)
	}

	created.MaxConcurrency = 4
	if err := svc.UpdateProvider(domain.DefaultTenantID, created); err != nil {
		t.Fatalf("UpdateProvider() error = %v", err)
	}
	updated, err := repo.GetByID(domain.DefaultTenantID, created.ID)
	if err != nil {
		t.Fatalf("GetByID() after update error = %v", err)
	}
	if updated.MaxConcurrency != 4 {
		t.Fatalf("updated max concurrency = %d, want 4", updated.MaxConcurrency)
	}
}

func TestAdminServiceDeleteProviderCleansRoutesAndProviderModelMappings(t *testing.T) {
	db, err := sqlite.NewDBWithDSN("sqlite://:memory:")
	if err != nil {
		t.Fatalf("NewDBWithDSN() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	providerRepo := sqlite.NewProviderRepository(db)
	routeRepo := sqlite.NewRouteRepository(db)
	modelMappingRepo := sqlite.NewModelMappingRepository(db)

	provider := &domain.Provider{
		TenantID: domain.DefaultTenantID,
		Name:     "delete-me",
		Type:     "custom",
		Config: &domain.ProviderConfig{Custom: &domain.ProviderConfigCustom{
			BaseURL: "https://api.example.com",
			APIKey:  "sk-test",
		}},
		SupportedClientTypes: []domain.ClientType{domain.ClientTypeClaude},
		SupportModels:        []string{"claude-*"},
	}
	if err := providerRepo.Create(provider); err != nil {
		t.Fatalf("Create(provider) error = %v", err)
	}

	otherProvider := &domain.Provider{
		TenantID: domain.DefaultTenantID,
		Name:     "keep-me",
		Type:     "custom",
		Config: &domain.ProviderConfig{Custom: &domain.ProviderConfigCustom{
			BaseURL: "https://api.other.example.com",
			APIKey:  "sk-other",
		}},
		SupportedClientTypes: []domain.ClientType{domain.ClientTypeClaude},
		SupportModels:        []string{"claude-*"},
	}
	if err := providerRepo.Create(otherProvider); err != nil {
		t.Fatalf("Create(otherProvider) error = %v", err)
	}

	route := &domain.Route{TenantID: domain.DefaultTenantID, ProviderID: provider.ID, ClientType: domain.ClientTypeClaude, ProjectID: 0, Position: 1, Weight: 1, IsEnabled: true}
	if err := routeRepo.Create(route); err != nil {
		t.Fatalf("Create(route) error = %v", err)
	}
	otherRoute := &domain.Route{TenantID: domain.DefaultTenantID, ProviderID: otherProvider.ID, ClientType: domain.ClientTypeClaude, ProjectID: 0, Position: 2, Weight: 1, IsEnabled: true}
	if err := routeRepo.Create(otherRoute); err != nil {
		t.Fatalf("Create(otherRoute) error = %v", err)
	}

	providerMapping := &domain.ModelMapping{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeProvider, ProviderID: provider.ID, Pattern: "claude-*", Target: "upstream"}
	if err := modelMappingRepo.Create(providerMapping); err != nil {
		t.Fatalf("Create(providerMapping) error = %v", err)
	}
	otherProviderMapping := &domain.ModelMapping{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeProvider, ProviderID: otherProvider.ID, Pattern: "other-*", Target: "other-upstream"}
	if err := modelMappingRepo.Create(otherProviderMapping); err != nil {
		t.Fatalf("Create(otherProviderMapping) error = %v", err)
	}
	globalMapping := &domain.ModelMapping{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeGlobal, Pattern: "global-*", Target: "global-upstream"}
	if err := modelMappingRepo.Create(globalMapping); err != nil {
		t.Fatalf("Create(globalMapping) error = %v", err)
	}

	svc := NewAdminService(providerRepo, routeRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, modelMappingRepo, nil, nil, nil, nil, "", nil, nil, nil)
	if err := svc.DeleteProvider(domain.DefaultTenantID, provider.ID); err != nil {
		t.Fatalf("DeleteProvider() error = %v", err)
	}

	routes, err := routeRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(routes) error = %v", err)
	}
	if len(routes) != 1 || routes[0].ID != otherRoute.ID {
		t.Fatalf("routes after delete = %+v, want only other route", routes)
	}

	mappings, err := modelMappingRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(mappings) error = %v", err)
	}
	for _, mapping := range mappings {
		if mapping.ID == providerMapping.ID {
			t.Fatalf("provider-scoped mapping still exists after provider delete: %+v", mapping)
		}
	}
	if !containsModelMappingID(mappings, otherProviderMapping.ID) {
		t.Fatalf("other provider mapping was deleted unexpectedly: %+v", mappings)
	}
	if !containsModelMappingID(mappings, globalMapping.ID) {
		t.Fatalf("global mapping was deleted unexpectedly: %+v", mappings)
	}
}

func containsModelMappingID(mappings []*domain.ModelMapping, id uint64) bool {
	for _, mapping := range mappings {
		if mapping.ID == id {
			return true
		}
	}
	return false
}

func TestAdminServiceBulkDeleteProvidersCleansReferencesInOnePass(t *testing.T) {
	db, err := sqlite.NewDBWithDSN("sqlite://:memory:")
	if err != nil {
		t.Fatalf("NewDBWithDSN() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	providerRepo := sqlite.NewProviderRepository(db)
	routeRepo := sqlite.NewRouteRepository(db)
	modelMappingRepo := sqlite.NewModelMappingRepository(db)

	providers := []*domain.Provider{
		newTestCustomProvider("bulk-delete-a"),
		newTestCustomProvider("bulk-delete-b"),
		newTestCustomProvider("bulk-keep"),
	}
	for _, provider := range providers {
		if err := providerRepo.Create(provider); err != nil {
			t.Fatalf("Create(provider %s) error = %v", provider.Name, err)
		}
	}

	routes := []*domain.Route{
		{TenantID: domain.DefaultTenantID, ProviderID: providers[0].ID, ClientType: domain.ClientTypeClaude, ProjectID: 0, Position: 1, Weight: 1, IsEnabled: true},
		{TenantID: domain.DefaultTenantID, ProviderID: providers[0].ID, ClientType: domain.ClientTypeOpenAI, ProjectID: 0, Position: 2, Weight: 1, IsEnabled: true},
		{TenantID: domain.DefaultTenantID, ProviderID: providers[1].ID, ClientType: domain.ClientTypeClaude, ProjectID: 7, Position: 3, Weight: 1, IsEnabled: true},
		{TenantID: domain.DefaultTenantID, ProviderID: providers[2].ID, ClientType: domain.ClientTypeClaude, ProjectID: 0, Position: 4, Weight: 1, IsEnabled: true},
	}
	for _, route := range routes {
		if err := routeRepo.Create(route); err != nil {
			t.Fatalf("Create(route) error = %v", err)
		}
	}

	mappings := []*domain.ModelMapping{
		{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeProvider, ProviderID: providers[0].ID, Pattern: "a-*", Target: "upstream-a"},
		{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeProvider, ProviderID: providers[1].ID, Pattern: "b-*", Target: "upstream-b"},
		{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeProvider, ProviderID: providers[2].ID, Pattern: "keep-*", Target: "keep-upstream"},
		{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeGlobal, Pattern: "global-*", Target: "global-upstream"},
	}
	for _, mapping := range mappings {
		if err := modelMappingRepo.Create(mapping); err != nil {
			t.Fatalf("Create(mapping) error = %v", err)
		}
	}

	svc := NewAdminService(providerRepo, routeRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, modelMappingRepo, nil, nil, nil, nil, "", nil, nil, nil)
	result, err := svc.BulkDeleteProviders(domain.DefaultTenantID, domain.ProviderBulkDeleteRequest{
		IDs: []uint64{providers[0].ID, providers[1].ID, providers[0].ID, 999999, 0},
	})
	if err != nil {
		t.Fatalf("BulkDeleteProviders() error = %v", err)
	}

	if result.DeletedCount != 2 || result.RouteDeletedCount != 3 || result.ModelMappingDeletedCount != 2 {
		t.Fatalf("unexpected result: %#v", result)
	}
	assertServiceContainsID(t, result.DeletedIDs, providers[0].ID)
	assertServiceContainsID(t, result.DeletedIDs, providers[1].ID)
	assertServiceContainsID(t, result.NotFoundIDs, 999999)

	remainingProviders, err := providerRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(providers) error = %v", err)
	}
	if len(remainingProviders) != 1 || remainingProviders[0].ID != providers[2].ID {
		t.Fatalf("providers after bulk delete = %+v, want only keep provider", remainingProviders)
	}

	remainingRoutes, err := routeRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(routes) error = %v", err)
	}
	if len(remainingRoutes) != 1 || remainingRoutes[0].ID != routes[3].ID {
		t.Fatalf("routes after bulk delete = %+v, want only keep route", remainingRoutes)
	}

	remainingMappings, err := modelMappingRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(mappings) error = %v", err)
	}
	if containsModelMappingID(remainingMappings, mappings[0].ID) || containsModelMappingID(remainingMappings, mappings[1].ID) {
		t.Fatalf("deleted provider mappings still visible: %+v", remainingMappings)
	}
	if !containsModelMappingID(remainingMappings, mappings[2].ID) || !containsModelMappingID(remainingMappings, mappings[3].ID) {
		t.Fatalf("unrelated mappings were deleted: %+v", remainingMappings)
	}
}

func TestAdminServiceBulkDeleteProvidersRollsBackReferencesWhenProviderDeleteFails(t *testing.T) {
	db, err := sqlite.NewDBWithDSN("sqlite://:memory:")
	if err != nil {
		t.Fatalf("NewDBWithDSN() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	providerRepo := sqlite.NewProviderRepository(db)
	routeRepo := sqlite.NewRouteRepository(db)
	modelMappingRepo := sqlite.NewModelMappingRepository(db)

	provider := newTestCustomProvider("rollback-provider")
	if err := providerRepo.Create(provider); err != nil {
		t.Fatalf("Create(provider) error = %v", err)
	}

	route := &domain.Route{TenantID: domain.DefaultTenantID, ProviderID: provider.ID, ClientType: domain.ClientTypeClaude, ProjectID: 0, Position: 1, Weight: 1, IsEnabled: true}
	if err := routeRepo.Create(route); err != nil {
		t.Fatalf("Create(route) error = %v", err)
	}

	mapping := &domain.ModelMapping{TenantID: domain.DefaultTenantID, Scope: domain.ModelMappingScopeProvider, ProviderID: provider.ID, Pattern: "rollback-*", Target: "upstream"}
	if err := modelMappingRepo.Create(mapping); err != nil {
		t.Fatalf("Create(mapping) error = %v", err)
	}

	triggerSQL := fmt.Sprintf(`
		CREATE TRIGGER fail_provider_soft_delete
		BEFORE UPDATE OF deleted_at ON providers
		WHEN OLD.id = %d AND NEW.deleted_at != 0
		BEGIN
			SELECT RAISE(ABORT, 'provider delete blocked');
		END;
	`, provider.ID)
	if err := db.GormDB().Exec(triggerSQL).Error; err != nil {
		t.Fatalf("create trigger error = %v", err)
	}

	svc := NewAdminService(providerRepo, routeRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, modelMappingRepo, nil, nil, nil, nil, "", nil, nil, nil)
	if _, err := svc.BulkDeleteProviders(domain.DefaultTenantID, domain.ProviderBulkDeleteRequest{IDs: []uint64{provider.ID}}); err == nil {
		t.Fatal("BulkDeleteProviders() error = nil, want provider delete failure")
	}

	providers, err := providerRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(providers) error = %v", err)
	}
	if !containsProviderID(providers, provider.ID) {
		t.Fatalf("provider was deleted despite transaction rollback: %+v", providers)
	}

	routes, err := routeRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(routes) error = %v", err)
	}
	if len(routes) != 1 || routes[0].ID != route.ID {
		t.Fatalf("routes after failed bulk delete = %+v, want original route", routes)
	}

	mappings, err := modelMappingRepo.List(domain.DefaultTenantID)
	if err != nil {
		t.Fatalf("List(mappings) error = %v", err)
	}
	if !containsModelMappingID(mappings, mapping.ID) {
		t.Fatalf("provider mapping was deleted despite transaction rollback: %+v", mappings)
	}
}

func TestAdminServiceBulkDeleteProvidersReturnsResultWhenPostCommitReloadFails(t *testing.T) {
	repo := &bulkDeleteReloadFailingProviderRepo{
		result: &domain.ProviderBulkDeleteResult{
			DeletedIDs:        []uint64{42},
			DeletedCount:      1,
			NotFoundIDs:       []uint64{99},
			RouteDeletedCount: 2,
		},
		reloadErr: errors.New("reload failed after commit"),
	}
	adapter := &recordingProviderAdapterRefresher{}
	svc := NewAdminService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "", adapter, nil, nil)

	result, err := svc.BulkDeleteProviders(domain.DefaultTenantID, domain.ProviderBulkDeleteRequest{IDs: []uint64{42, 99}})
	if err != nil {
		t.Fatalf("BulkDeleteProviders() error = %v, want nil because delete already committed", err)
	}
	if repo.reloadCalls != 1 {
		t.Fatalf("Reload() calls = %d, want 1", repo.reloadCalls)
	}
	if result != repo.result {
		t.Fatalf("BulkDeleteProviders() result = %#v, want original committed result %#v", result, repo.result)
	}
	if len(adapter.removed) != 1 || adapter.removed[0] != 42 {
		t.Fatalf("removed adapters = %v, want [42]", adapter.removed)
	}
}

func TestAdminServiceBulkDeleteProvidersFallbackDoesNotRemoveAdapterWhenDeleteFails(t *testing.T) {
	db, err := sqlite.NewDBWithDSN("sqlite://:memory:")
	if err != nil {
		t.Fatalf("NewDBWithDSN() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	baseProviderRepo := sqlite.NewProviderRepository(db)
	provider := newTestCustomProvider("delete-fails")
	if err := baseProviderRepo.Create(provider); err != nil {
		t.Fatalf("Create(provider) error = %v", err)
	}

	providerRepo := &deleteFailingProviderRepo{base: baseProviderRepo, deleteErr: errors.New("delete blocked")}
	routeRepo := sqlite.NewRouteRepository(db)
	modelMappingRepo := sqlite.NewModelMappingRepository(db)
	adapter := &recordingProviderAdapterRefresher{}
	svc := NewAdminService(providerRepo, routeRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, modelMappingRepo, nil, nil, nil, nil, "", adapter, nil, nil)

	_, err = svc.BulkDeleteProviders(domain.DefaultTenantID, domain.ProviderBulkDeleteRequest{IDs: []uint64{provider.ID}})
	if err == nil {
		t.Fatal("BulkDeleteProviders() error = nil, want delete failure")
	}
	if len(adapter.removed) != 0 {
		t.Fatalf("removed adapters = %v, want none when provider delete fails", adapter.removed)
	}
}

type bulkDeleteReloadFailingProviderRepo struct {
	result      *domain.ProviderBulkDeleteResult
	reloadErr   error
	reloadCalls int
}

func (r *bulkDeleteReloadFailingProviderRepo) Create(provider *domain.Provider) error  { return nil }
func (r *bulkDeleteReloadFailingProviderRepo) Update(provider *domain.Provider) error  { return nil }
func (r *bulkDeleteReloadFailingProviderRepo) Delete(tenantID uint64, id uint64) error { return nil }
func (r *bulkDeleteReloadFailingProviderRepo) GetByID(tenantID uint64, id uint64) (*domain.Provider, error) {
	return nil, nil
}
func (r *bulkDeleteReloadFailingProviderRepo) List(tenantID uint64) ([]*domain.Provider, error) {
	return nil, nil
}
func (r *bulkDeleteReloadFailingProviderRepo) BulkDeleteWithReferences(tenantID uint64, ids []uint64) (*domain.ProviderBulkDeleteResult, error) {
	return r.result, nil
}
func (r *bulkDeleteReloadFailingProviderRepo) Reload() error {
	r.reloadCalls++
	return r.reloadErr
}

type deleteFailingProviderRepo struct {
	base      providerRepositoryMethods
	deleteErr error
}

type providerRepositoryMethods interface {
	Create(provider *domain.Provider) error
	Update(provider *domain.Provider) error
	Delete(tenantID uint64, id uint64) error
	GetByID(tenantID uint64, id uint64) (*domain.Provider, error)
	List(tenantID uint64) ([]*domain.Provider, error)
}

func (r *deleteFailingProviderRepo) Create(provider *domain.Provider) error {
	return r.base.Create(provider)
}
func (r *deleteFailingProviderRepo) Update(provider *domain.Provider) error {
	return r.base.Update(provider)
}
func (r *deleteFailingProviderRepo) Delete(tenantID uint64, id uint64) error { return r.deleteErr }
func (r *deleteFailingProviderRepo) GetByID(tenantID uint64, id uint64) (*domain.Provider, error) {
	return r.base.GetByID(tenantID, id)
}
func (r *deleteFailingProviderRepo) List(tenantID uint64) ([]*domain.Provider, error) {
	return r.base.List(tenantID)
}

type recordingProviderAdapterRefresher struct {
	removed []uint64
}

func (r *recordingProviderAdapterRefresher) RefreshAdapter(p *domain.Provider) error { return nil }
func (r *recordingProviderAdapterRefresher) RemoveAdapter(providerID uint64) {
	r.removed = append(r.removed, providerID)
}
func (r *recordingProviderAdapterRefresher) GetAdapter(providerID uint64) (provideradapter.ProviderAdapter, bool) {
	return nil, false
}

func containsProviderID(providers []*domain.Provider, id uint64) bool {
	for _, provider := range providers {
		if provider.ID == id {
			return true
		}
	}
	return false
}

func newTestCustomProvider(name string) *domain.Provider {
	return &domain.Provider{
		TenantID: domain.DefaultTenantID,
		Name:     name,
		Type:     "custom",
		Config: &domain.ProviderConfig{Custom: &domain.ProviderConfigCustom{
			BaseURL: "https://api.example.com/" + name,
			APIKey:  "sk-test",
		}},
		SupportedClientTypes: []domain.ClientType{domain.ClientTypeClaude, domain.ClientTypeOpenAI},
		SupportModels:        []string{"*"},
	}
}

func assertServiceContainsID(t *testing.T, ids []uint64, want uint64) {
	t.Helper()
	for _, id := range ids {
		if id == want {
			return
		}
	}
	t.Fatalf("ids %v does not contain %d", ids, want)
}

func TestAdminServiceBulkUpdateProvidersSetsOpenAISystemPrompt(t *testing.T) {
	db, err := sqlite.NewDBWithDSN("sqlite://:memory:")
	if err != nil {
		t.Fatalf("NewDBWithDSN() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	providerRepo := sqlite.NewProviderRepository(db)
	providers := []*domain.Provider{
		{TenantID: domain.DefaultTenantID, Name: "with-config", Type: "custom", Config: &domain.ProviderConfig{OpenAISystemPrompt: "old"}},
		{TenantID: domain.DefaultTenantID, Name: "without-config", Type: "custom"},
	}
	for _, provider := range providers {
		if err := providerRepo.Create(provider); err != nil {
			t.Fatalf("Create(%s) error = %v", provider.Name, err)
		}
	}

	svc := NewAdminService(providerRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "", nil, nil, nil)
	result, err := svc.BulkUpdateProviders(domain.DefaultTenantID, domain.ProviderBulkUpdateRequest{
		IDs:                      []uint64{providers[0].ID, providers[1].ID},
		UpdateOpenAISystemPrompt: true,
		OpenAISystemPrompt:       "  Be concise.  ",
	})
	if err != nil {
		t.Fatalf("BulkUpdateProviders() error = %v", err)
	}
	if result.UpdatedCount != 2 {
		t.Fatalf("UpdatedCount = %d, want 2", result.UpdatedCount)
	}

	for _, provider := range providers {
		updated, err := providerRepo.GetByID(domain.DefaultTenantID, provider.ID)
		if err != nil {
			t.Fatalf("GetByID(%d) error = %v", provider.ID, err)
		}
		if updated.Config == nil || updated.Config.OpenAISystemPrompt != "Be concise." {
			t.Fatalf("provider %s prompt = %#v, want trimmed prompt", provider.Name, updated.Config)
		}
	}
}

func TestAdminServiceBulkUpdateProvidersSkipsBlackBoxOpenAISystemPrompt(t *testing.T) {
	db, err := sqlite.NewDBWithDSN("sqlite://:memory:")
	if err != nil {
		t.Fatalf("NewDBWithDSN() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	providerRepo := sqlite.NewProviderRepository(db)
	editable := &domain.Provider{TenantID: domain.DefaultTenantID, Name: "editable", Type: "custom", Config: &domain.ProviderConfig{OpenAISystemPrompt: "old"}}
	blackBox := &domain.Provider{TenantID: domain.DefaultTenantID, Name: "hidden", Type: "custom", BlackBox: true, Config: &domain.ProviderConfig{OpenAISystemPrompt: "secret"}}
	for _, provider := range []*domain.Provider{editable, blackBox} {
		if err := providerRepo.Create(provider); err != nil {
			t.Fatalf("Create(%s) error = %v", provider.Name, err)
		}
	}

	svc := NewAdminService(providerRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "", nil, nil, nil)
	result, err := svc.BulkUpdateProviders(domain.DefaultTenantID, domain.ProviderBulkUpdateRequest{
		IDs:                      []uint64{editable.ID, blackBox.ID},
		UpdateOpenAISystemPrompt: true,
		OpenAISystemPrompt:       "new",
	})
	if err != nil {
		t.Fatalf("BulkUpdateProviders() error = %v", err)
	}
	if result.UpdatedCount != 1 {
		t.Fatalf("UpdatedCount = %d, want 1; result=%+v", result.UpdatedCount, result)
	}
	if len(result.Skipped) != 1 {
		t.Fatalf("Skipped = %+v, want one black-box skip", result.Skipped)
	}

	updatedEditable, err := providerRepo.GetByID(domain.DefaultTenantID, editable.ID)
	if err != nil {
		t.Fatalf("GetByID(editable) error = %v", err)
	}
	updatedBlackBox, err := providerRepo.GetByID(domain.DefaultTenantID, blackBox.ID)
	if err != nil {
		t.Fatalf("GetByID(blackBox) error = %v", err)
	}
	if updatedEditable.Config.OpenAISystemPrompt != "new" {
		t.Fatalf("editable prompt = %q, want new", updatedEditable.Config.OpenAISystemPrompt)
	}
	if updatedBlackBox.Config.OpenAISystemPrompt != "secret" {
		t.Fatalf("black-box prompt = %q, want preserved secret", updatedBlackBox.Config.OpenAISystemPrompt)
	}
}

func TestCommandCodeKey(t *testing.T) {
	p := func(key string) *domain.Provider {
		return &domain.Provider{Type: "commandcode", Config: &domain.ProviderConfig{CommandCode: &domain.ProviderConfigCommandCode{APIKey: key}}}
	}
	if err := new(AdminService).CreateProvider(1, p("  ")); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatal("accepted blank key")
	}
	for input, want := range map[string]string{"": "old", " \t": "old", "new": "new"} {
		incoming := p(input)
		preserveEmptyProviderSecrets(p("old"), incoming)
		if incoming.Config.CommandCode.APIKey != want {
			t.Fatal("unexpected key replacement")
		}
	}
}
