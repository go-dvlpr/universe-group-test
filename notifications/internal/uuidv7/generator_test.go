package uuidv7_test

import (
	"testing"

	"github.com/godvlpr/universe-group-test/notifications/internal/uuidv7"
	"github.com/google/uuid"
)

const (
	uuidVersionByteIndex = 6
	uuidVersionMask      = byte(0xF0)
	uuidVersionSeven     = byte(0x70)
)

func TestGeneratorNewReturnsUUIDV7(t *testing.T) {
	t.Parallel()

	generatedUUID, err := uuidv7.NewGenerator().New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if generatedUUID == uuid.Nil {
		t.Fatal("New() returned nil UUID")
	}

	if generatedUUID[uuidVersionByteIndex]&uuidVersionMask != uuidVersionSeven {
		t.Fatalf("New() UUID version byte = %#x, want UUID v7", generatedUUID[uuidVersionByteIndex])
	}
}
