// Package uuidv7 contains UUID v7 generation helpers.
package uuidv7

import (
	"fmt"

	"github.com/google/uuid"
)

// Generator creates UUID v7 values.
type Generator struct{}

// NewGenerator creates a UUID v7 generator.
func NewGenerator() Generator {
	return Generator{}
}

// New returns a new UUID v7 value.
func (Generator) New() (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("generate uuid v7: %w", err)
	}

	return id, nil
}
