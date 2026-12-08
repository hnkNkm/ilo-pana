package main

import (
	"context"
	"errors"
	"fmt"

	"ilo-pana/internal/assertion"
	"ilo-pana/internal/capture"
	"ilo-pana/internal/collection"
	"ilo-pana/internal/curl"
	"ilo-pana/internal/environment"
	"ilo-pana/internal/sensitive"
	"ilo-pana/internal/service"

	"github.com/wailsapp/wails/v2/pkg/runtime"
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

	// emit sends an event to the page; tests replace it, nil uses the Wails runtime.
	emit func(event string, data ...any)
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

// ExecuteRequest executes an HTTP request, evaluates its assertions and
// returns the response with the assertion results for the GUI. A request with
// a RequestID can be aborted with CancelRequest.
func (a *App) ExecuteRequest(params service.RequestParams) (*service.ExecuteResult, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.executor.Run(ctx, params)
}

// AssertionKinds lists the assertion kinds the backend supports, with
// descriptions and which of Target/Expected each one uses, so the UI never
// hard-codes them.
func (a *App) AssertionKinds() []assertion.KindInfo {
	return assertion.Kinds()
}

// CaptureSources lists the capture sources the backend supports (JSON path,
// header, status, body regex) with labels, hints and descriptions, so the UI
// never hard-codes them.
func (a *App) CaptureSources() []capture.SourceInfo {
	return capture.Sources()
}

// SensitiveHeaderRules returns which header names carry secrets, so the UI can
// mask them without keeping its own copy of the list.
func (a *App) SensitiveHeaderRules() sensitive.Rules {
	return sensitive.GetRules()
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

// errNoDialogs is returned when a native dialog is requested before the
// Wails runtime context exists.
var errNoDialogs = errors.New("native dialogs are not available")

// SaveResponseToFile asks where to save a response body and writes it there.
// body is the text of the response, or its base64 encoding when isBase64 is
// set (binary bodies). It returns the chosen path, or "" when the user
// cancelled.
func (a *App) SaveResponseToFile(body string, isBase64 bool, suggestedName string) (string, error) {
	data, err := responseFileBytes(body, isBase64)
	if err != nil {
		return "", err
	}
	return a.saveToFile("Save response", suggestedFileName(suggestedName, "response.txt"), data)
}

// ExportCollectionToFile asks where to save a collection as JSON and writes
// it there. It returns the chosen path, or "" when the user cancelled.
func (a *App) ExportCollectionToFile(name string) (string, error) {
	data, err := a.collections.Export(name)
	if err != nil {
		return "", err
	}
	return a.saveToFile("Export collection", suggestedFileName(name+".json", "collection.json"), []byte(data))
}

// OpenImportFile asks the user to pick a file to import. kind is
// "collection", "openapi" or "curl". It returns nil when the user cancelled.
// The path comes only from the native dialog, never from the frontend.
func (a *App) OpenImportFile(kind string) (*ImportedFile, error) {
	k, ok := importKinds[kind]
	if !ok {
		return nil, fmt.Errorf("unknown import kind %q", kind)
	}
	if a.ctx == nil {
		return nil, errNoDialogs
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   k.title,
		Filters: []runtime.FileFilter{{DisplayName: k.filterName, Pattern: k.pattern()}},
	})
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, nil
	}
	return readImportFile(path, k)
}

func (a *App) saveToFile(title, defaultName string, data []byte) (string, error) {
	if a.ctx == nil {
		return "", errNoDialogs
	}
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           title,
		DefaultFilename: defaultName,
		Filters:         saveFilters(defaultName),
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if err := writeUserFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}
