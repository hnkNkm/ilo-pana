package main

import (
	"context"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/collection"
	"ilo-pana/internal/curl"
	"ilo-pana/internal/environment"
	"ilo-pana/internal/response"
	"ilo-pana/internal/service"
)

// App is a thin Wails facade over the service layer (internal/service).
// It only adapts Wails DTOs and delegates to services; no domain logic
// lives here. All execution, persistence and import logic is unit-tested
// in internal/service without Wails.
type App struct {
	ctx          context.Context
	executor     *service.RequestExecutor
	collections  *service.CollectionService
	environments *service.EnvironmentService
	openapi      *service.OpenAPIImporter
}

// NewApp creates a new App application struct
func NewApp() *App {
	collections := service.NewCollectionService(collection.NewFileStorage(""), service.RealClock())
	environments := service.NewEnvironmentService(environment.NewFileStorage(""), service.RealClock())
	return &App{
		executor:     service.NewRequestExecutor(environments),
		collections:  collections,
		environments: environments,
		openapi:      service.NewOpenAPIImporter(collections, service.RealClock()),
	}
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// ExecuteRequest executes an HTTP request and returns structured response data
// for the GUI. A request with a RequestID can be aborted with CancelRequest.
func (a *App) ExecuteRequest(params service.RequestParams) (*response.ResponseData, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.executor.Execute(ctx, params)
}

// CancelRequest aborts the in-flight request started with the given
// RequestID. It reports whether such a request was running.
func (a *App) CancelRequest(requestID string) bool {
	return a.executor.Cancel(requestID)
}

// SaveRequest upserts a request into the named collection, creating it if needed.
func (a *App) SaveRequest(collectionName string, req collection.SavedRequest) error {
	return a.collections.SaveRequest(collectionName, req)
}

// ListCollections returns the names of all saved collections.
func (a *App) ListCollections() ([]string, error) {
	return a.collections.List()
}

// GetCollection returns a collection by name.
func (a *App) GetCollection(name string) (*collection.Collection, error) {
	return a.collections.Get(name)
}

// DeleteRequest removes a request from a collection.
func (a *App) DeleteRequest(collectionName, requestName string) error {
	return a.collections.DeleteRequest(collectionName, requestName)
}

// DeleteCollection removes a collection entirely.
func (a *App) DeleteCollection(name string) error {
	return a.collections.DeleteCollection(name)
}

// ExportCollection returns a collection as a JSON string (for copy/paste sharing).
func (a *App) ExportCollection(name string) (string, error) {
	return a.collections.Export(name)
}

// ImportCollection parses a JSON collection and saves it, replacing any existing one.
func (a *App) ImportCollection(data string) error {
	return a.collections.Import(data)
}

// SaveEnvironment upserts a named environment with the given variables.
func (a *App) SaveEnvironment(name string, vars map[string]string) error {
	return a.environments.Save(name, vars)
}

// ListEnvironments returns the names of all saved environments.
func (a *App) ListEnvironments() ([]string, error) {
	return a.environments.List()
}

// GetEnvironment returns an environment by name.
func (a *App) GetEnvironment(name string) (*environment.Environment, error) {
	return a.environments.Load(name)
}

// DeleteEnvironment removes an environment entirely.
func (a *App) DeleteEnvironment(name string) error {
	return a.environments.Delete(name)
}

// ImportOpenAPI parses an OpenAPI (YAML/JSON) spec and imports its
// operations into the named collection (default: the spec's title),
// returning the number of imported endpoints.
func (a *App) ImportOpenAPI(content, collectionName string) (int, error) {
	return a.openapi.Import(content, collectionName)
}

// EvaluateAssertions runs assertion rules against a response and returns
// the pass/fail results in rule order.
func (a *App) EvaluateAssertions(data *response.ResponseData, rules []assertion.Rule) []assertion.Result {
	return assertion.Evaluate(data, rules)
}

// GenerateCurl renders the current request as a curl command, resolving
// {{VAR}} from the selected environment and the request variables.
func (a *App) GenerateCurl(params service.CurlParams) (string, error) {
	return a.executor.GenerateCurl(params)
}

// ImportCurl parses a curl command and returns the reconstructed request, or
// nil and an error when the command cannot be parsed.
func (a *App) ImportCurl(command string) (*curl.Request, error) {
	req, err := curl.Parse(command)
	if err != nil {
		return nil, err
	}
	return &req, nil
}
