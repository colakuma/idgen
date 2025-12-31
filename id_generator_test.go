package idgenerator

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestGenerator(t *testing.T) {
	// Start miniredis
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	// Options
	bits := uint(20)
	visualMult := int64(1000000)
	seed := int64(999)
	
	encryptedType := "user"
	plainType := "item"

	gen, err := New(rdb, 
		WithBits(bits), 
		WithVisualMult(visualMult), 
		WithSeed(seed),
		WithEncryptedTypes(encryptedType),
		WithPlainTypes(plainType),
	)
	if err != nil {
		t.Fatalf("failed to create generator: %v", err)
	}

	ctx := context.Background()

	// 1. Test Encrypted Type
	t.Run("EncryptedType", func(t *testing.T) {
		id1, err := gen.NextID(ctx, encryptedType, 1)
		if err != nil {
			t.Fatalf("NextID failed: %v", err)
		}
		t.Logf("Encrypted ID 1: %d", id1)

		id2, err := gen.NextID(ctx, encryptedType, 1)
		if err != nil {
			t.Fatalf("NextID failed: %v", err)
		}
		t.Logf("Encrypted ID 2: %d", id2)

		if id2 == id1 {
			t.Error("IDs should be different")
		}
		// In encrypted mode, small sequential inputs usually result in very different outputs
		// (though not strictly guaranteed to be 'far apart', they shouldn't look sequential)
		if id2 == id1+1 {
			t.Log("Warning: Encrypted IDs are sequential, which is unlikely for Feistel")
		}
	})

	// 2. Test Plain Type
	t.Run("PlainType", func(t *testing.T) {
		// ServerID = 1, VisualMult = 1000000
		// First seq should be 1. Expected: 1000001
		id1, err := gen.NextID(ctx, plainType, 1)
		if err != nil {
			t.Fatalf("NextID failed: %v", err)
		}
		expected1 := int64(1)*visualMult + 1
		if id1 != expected1 {
			t.Errorf("Expected plain ID %d, got %d", expected1, id1)
		}
		t.Logf("Plain ID 1: %d", id1)

		// Second seq should be 2. Expected: 1000002
		id2, err := gen.NextID(ctx, plainType, 1)
		if err != nil {
			t.Fatalf("NextID failed: %v", err)
		}
		expected2 := int64(1)*visualMult + 2
		if id2 != expected2 {
			t.Errorf("Expected plain ID %d, got %d", expected2, id2)
		}
		t.Logf("Plain ID 2: %d", id2)
	})

	// 3. Test Invalid Type
	t.Run("InvalidType", func(t *testing.T) {
		_, err = gen.NextID(ctx, "unknown_type", 1)
		if err == nil {
			t.Error("expected error for invalid type, got nil")
		}
	})
}