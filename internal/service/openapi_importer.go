package service

import (
	"fmt"

	"ilo-pana/internal/collection"
	"ilo-pana/internal/openapi"
)

// OpenAPIImporter parses OpenAPI (YAML/JSON) specs into collections.
type OpenAPIImporter struct {
	collections *CollectionService
	now         Clock
}

// NewOpenAPIImporter creates an importer that saves into the given
// collection service.
func NewOpenAPIImporter(collections *CollectionService, now Clock) *OpenAPIImporter {
	return &OpenAPIImporter{collections: collections, now: now}
}

// ImportResult describes the outcome of an OpenAPI import.
type ImportResult struct {
	// Added is the number of endpoints newly added to the collection.
	Added int
	// Skipped is the number of endpoints left alone because the collection
	// already has a request with the same name (it may have been edited).
	Skipped int
	// Warnings are notes about the conversion, e.g. that URLs are prefixed
	// with {{baseUrl}} because the spec has no absolute server URL.
	Warnings []string
}

// Import parses an OpenAPI spec and imports its operations into the named
// collection (default: the spec's title), returning the number of newly
// added endpoints. Requests that already exist are never overwritten; see
// ImportDetailed.
func (i *OpenAPIImporter) Import(content, collectionName string) (int, error) {
	res, err := i.ImportDetailed(content, collectionName)
	if err != nil {
		return 0, err
	}
	return res.Added, nil
}

// ImportDetailed is Import with the full result. Re-importing a spec only
// adds endpoints whose name is not in the collection yet, so edits the user
// made to previously imported requests survive.
func (i *OpenAPIImporter) ImportDetailed(content, collectionName string) (*ImportResult, error) {
	doc, err := openapi.Parse([]byte(content))
	if err != nil {
		return nil, err
	}
	if collectionName == "" {
		collectionName = doc.Title
	}
	if collectionName == "" {
		return nil, fmt.Errorf("collection name is required")
	}

	res := &ImportResult{Warnings: doc.Warnings}
	now := i.now()
	err = i.collections.Modify(collectionName, func(c *collection.Collection) error {
		for _, ep := range doc.Endpoints {
			if _, exists := c.Find(ep.Name); exists {
				res.Skipped++
				continue
			}
			c.Upsert(collection.SavedRequest{
				Name:      ep.Name,
				Method:    ep.Method,
				URL:       ep.URL,
				Headers:   ep.Headers,
				Body:      ep.Body,
				Variables: ep.Variables,
				Created:   now,
				Updated:   now,
			})
			res.Added++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
