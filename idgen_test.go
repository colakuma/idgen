package idgen

import (
	"context"
	"fmt"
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
	visualMult := int64(10000000)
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
		// NextID(ctx, serverID, typeName)
		id1, err := gen.NextID(ctx, 1, encryptedType)
		if err != nil {
			t.Fatalf("NextID failed: %v", err)
		}
		t.Logf("Encrypted ID 1: %d", id1)

		id2, err := gen.NextID(ctx, 1, encryptedType)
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
		id1, err := gen.NextID(ctx, 1, plainType)
		if err != nil {
			t.Fatalf("NextID failed: %v", err)
		}
		expected1 := int64(1)*visualMult + 1
		if id1 != expected1 {
			t.Errorf("Expected plain ID %d, got %d", expected1, id1)
		}
		t.Logf("Plain ID 1: %d", id1)

		// Second seq should be 2. Expected: 1000002
		id2, err := gen.NextID(ctx, 1, plainType)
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
		_, err = gen.NextID(ctx, 1, "unknown_type")
		if err == nil {
			t.Error("expected error for invalid type, got nil")
		}
	})
}

func TestGeneratorWithPrefix(t *testing.T) {
	// Start miniredis
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	prefix := "myprefix"
	typeName := "order"

	gen, err := New(rdb,
		WithBits(10),
		WithVisualMult(10000),
		WithSeed(123),
		WithPlainTypes(typeName),
		WithPrefix(prefix),
	)
	if err != nil {
		t.Fatalf("failed to create generator: %v", err)
	}

	ctx := context.Background()

	// Generate ID
	// NextID(ctx, serverID, typeName)
	_, err = gen.NextID(ctx, 1, typeName)
	if err != nil {
		t.Fatalf("NextID failed: %v", err)
	}

	// Verify key in Redis
	// Key format: "[prefix:]id_seq:{serverID}:{typeName}"
	expectedKey := fmt.Sprintf("%s:id_seq:%d:%s", prefix, 1, typeName)
	if !mr.Exists(expectedKey) {
		t.Errorf("Expected key %s to exist, but it does not", expectedKey)
	}
	
	// Verify value
	val, _ := mr.Get(expectedKey)
	if val != "1" {
		t.Errorf("Expected value 1, got %s", val)
	}
}

func TestIndependentSequencePerServer(t *testing.T) {
	// Start miniredis
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{
		Addr: mr.Addr(),
	})

	typeName := "msg"
	gen, err := New(rdb,
		WithBits(8),
		WithVisualMult(1000),
		WithSeed(123),
		WithPlainTypes(typeName),
	)
	if err != nil {
		t.Fatalf("failed to create generator: %v", err)
	}

	ctx := context.Background()

	// Server 1, Call 1 -> Seq 1
	// NextID(ctx, serverID, typeName)
	id1_s1, err := gen.NextID(ctx, 1, typeName)
	if err != nil {
		t.Fatalf("NextID failed: %v", err)
	}
	// Plain encoding: serverID * VisualMult + seq
	// 1 * 1000 + 1 = 1001
	if id1_s1 != 1001 {
		t.Errorf("Expected 1001, got %d", id1_s1)
	}

	// Server 1, Call 2 -> Seq 2
	id2_s1, err := gen.NextID(ctx, 1, typeName)
	if err != nil {
		t.Fatalf("NextID failed: %v", err)
	}
	// 1 * 1000 + 2 = 1002
	if id2_s1 != 1002 {
		t.Errorf("Expected 1002, got %d", id2_s1)
	}

	// Server 2, Call 1 -> Seq 1 (Should be independent of Server 1)
	id1_s2, err := gen.NextID(ctx, 2, typeName)
	if err != nil {
		t.Fatalf("NextID failed: %v", err)
	}
	// 2 * 1000 + 1 = 2001
	if id1_s2 != 2001 {
		t.Errorf("Expected 2001 for server 2 (independent seq), got %d", id1_s2)
	}

	// Check Redis keys directly to be sure
	// Key format: "id_seq:{serverID}:{typeName}"
	keyS1 := fmt.Sprintf("id_seq:%d:%s", 1, typeName)
	keyS2 := fmt.Sprintf("id_seq:%d:%s", 2, typeName)

	if val, _ := mr.Get(keyS1); val != "2" {
		t.Errorf("Expected seq for server 1 to be 2, got %s", val)
	}
	if val, _ := mr.Get(keyS2); val != "1" {
		t.Errorf("Expected seq for server 2 to be 1, got %s", val)
	}
}