package service

import (
	"fmt"

	"ilo-pana/internal/collection"
	"ilo-pana/internal/jsonstore"
)

// CollectionService manages named collections of saved requests.
type CollectionService struct {
	storage collection.Storage
	now     Clock
}

// NewCollectionService creates a service backed by the given storage.
func NewCollectionService(storage collection.Storage, now Clock) *CollectionService {
	return &CollectionService{storage: storage, now: now}
}

// SaveRequest upserts a request into the named collection, creating it if
// needed. A new request is stamped Created; an existing one keeps its Created
// (it stays zero for requests saved before it was recorded). Updated is
// stamped on every save.
func (s *CollectionService) SaveRequest(collectionName string, req collection.SavedRequest) error {
	if collectionName == "" {
		return fmt.Errorf("collection name is required")
	}
	if req.Name == "" {
		return fmt.Errorf("request name is required")
	}
	return s.Modify(collectionName, func(c *collection.Collection) error {
		now := s.now()
		if _, exists := c.Find(req.Name); !exists {
			req.Created = now
		}
		req.Updated = now
		c.Upsert(req)
		return nil
	})
}

// Modify applies fn to the named collection as one atomic read-modify-write,
// creating the collection (stamped with the current time) when it does not
// exist yet, and stamps Updated on success. All write paths that change an
// existing collection go through it so concurrent callers never lose each
// other's changes and the create + timestamp logic lives in one place.
func (s *CollectionService) Modify(name string, fn func(*collection.Collection) error) error {
	return s.storage.Update(name, func(c *collection.Collection) (*collection.Collection, error) {
		now := s.now()
		if c == nil {
			c = &collection.Collection{Name: name, Created: now}
		}
		if c.Created.IsZero() {
			c.Created = now
		}
		if err := fn(c); err != nil {
			return nil, err
		}
		c.Updated = now
		return c, nil
	})
}

// List returns the names of all collections.
func (s *CollectionService) List() ([]string, error) {
	return s.storage.List()
}

// Get returns a collection by name.
func (s *CollectionService) Get(name string) (*collection.Collection, error) {
	return s.storage.Load(name)
}

// DeleteRequest removes a request from a collection.
func (s *CollectionService) DeleteRequest(collectionName, requestName string) error {
	return s.storage.Update(collectionName, func(c *collection.Collection) (*collection.Collection, error) {
		if c == nil {
			return nil, fmt.Errorf("collection %q: %w", collectionName, jsonstore.ErrNotFound)
		}
		if !c.Remove(requestName) {
			return nil, fmt.Errorf("request %q not found in collection %q", requestName, collectionName)
		}
		c.Updated = s.now()
		return c, nil
	})
}

// DeleteCollection removes a collection entirely.
func (s *CollectionService) DeleteCollection(name string) error {
	return s.storage.Delete(name)
}

// Export returns a collection as a JSON string (for copy/paste sharing).
func (s *CollectionService) Export(name string) (string, error) {
	c, err := s.storage.Load(name)
	if err != nil {
		return "", err
	}
	return c.ToJSON()
}

// Import parses a JSON collection and saves it, replacing any existing one.
// Timestamps missing from the data (files that predate them) are set to now.
func (s *CollectionService) Import(data string) error {
	c, err := collection.UnmarshalJSON(data)
	if err != nil {
		return err
	}
	if c.Name == "" {
		return fmt.Errorf("collection JSON must include a name")
	}
	now := s.now()
	if c.Created.IsZero() {
		c.Created = now
	}
	if c.Updated.IsZero() {
		c.Updated = now
	}
	for i := range c.Requests {
		if c.Requests[i].Created.IsZero() {
			c.Requests[i].Created = now
		}
		if c.Requests[i].Updated.IsZero() {
			c.Requests[i].Updated = now
		}
	}
	return s.storage.Save(c)
}
