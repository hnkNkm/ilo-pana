package service

import (
	"fmt"

	"ilo-pana/internal/environment"
)

// EnvironmentService manages named variable sets ("environments"),
// e.g. dev/staging/prod for the GUI.
type EnvironmentService struct {
	storage environment.Storage
	now     Clock
}

// NewEnvironmentService creates a service backed by the given storage.
func NewEnvironmentService(storage environment.Storage, now Clock) *EnvironmentService {
	return &EnvironmentService{storage: storage, now: now}
}

// Save upserts a named environment with the given variables.
func (s *EnvironmentService) Save(name string, vars map[string]string) error {
	if name == "" {
		return fmt.Errorf("environment name is required")
	}

	if vars == nil {
		vars = make(map[string]string)
	}
	return s.storage.Update(name, func(e *environment.Environment) (*environment.Environment, error) {
		now := s.now()
		if e == nil {
			e = &environment.Environment{Name: name, Created: now}
		}
		if e.Created.IsZero() {
			e.Created = now
		}
		e.Variables = vars
		e.Updated = now
		return e, nil
	})
}

// List returns the names of all environments.
func (s *EnvironmentService) List() ([]string, error) {
	return s.storage.List()
}

// Load returns an environment by name.
func (s *EnvironmentService) Load(name string) (*environment.Environment, error) {
	return s.storage.Load(name)
}

// Delete removes an environment entirely.
func (s *EnvironmentService) Delete(name string) error {
	return s.storage.Delete(name)
}
