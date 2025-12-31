package cipher

import (
	"math/rand"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		bits       uint
		visualMult int64
		seed       int64
		wantErr    bool
	}{
		{"Valid 20 bits", 20, 1000000, 12345, false},
		{"Valid 24 bits", 24, 10000000, 12345, false},
		{"Invalid odd bits", 21, 1000000, 12345, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := New(tt.bits, tt.visualMult, tt.seed)
			if (err != nil) != tt.wantErr {
				t.Errorf("New() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && c == nil {
				t.Error("New() returned nil cipher for valid input")
			}
		})
	}
}

func TestEncodeDecode_Basic(t *testing.T) {
	// Configuration
	bits := uint(20) // 2^20 approx 1 million
	visualMult := int64(1000000)
	seed := int64(999)

	c, err := New(bits, visualMult, seed)
	if err != nil {
		t.Fatalf("Failed to create cipher: %v", err)
	}

	// Test Case
	serverID := int64(101)
	internalID := int64(54321)

	// 1. Encode
	publicID, err := c.Encode(serverID, internalID)
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	// 2. Decode
	gotServerID, gotInternalID := c.Decode(publicID)

	// 3. Verify
	if gotServerID != serverID {
		t.Errorf("ServerID mismatch: got %d, want %d", gotServerID, serverID)
	}
	if gotInternalID != internalID {
		t.Errorf("InternalID mismatch: got %d, want %d", gotInternalID, internalID)
	}
}

func TestEncode_Boundary(t *testing.T) {
	bits := uint(10) // Small range: 0 to 1023
	maxVal := int64(1 << bits)
	c, _ := New(bits, 10000, 1)

	tests := []struct {
		name       string
		internalID int64
		wantErr    bool
	}{
		{"Zero", 0, false},
		{"MaxVal - 1", maxVal - 1, false},
		{"MaxVal (Limit)", maxVal, true},
		{"Large Overflow", maxVal + 100, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := c.Encode(1, tt.internalID)
			if (err != nil) != tt.wantErr {
				t.Errorf("Encode(1, %d) error = %v, wantErr %v", tt.internalID, err, tt.wantErr)
			}
		})
	}
}

func TestRoundTrip_Fuzzy(t *testing.T) {
	// Using a larger bit size for wider coverage
	bits := uint(24) // ~16.7 million
	visualMult := int64(100000000)
	seed := time.Now().UnixNano()
	
	c, err := New(bits, visualMult, seed, WithRounds(4))
	if err != nil {
		t.Fatalf("Setup failed: %v", err)
	}

	// Test 5000 random inputs
	r := rand.New(rand.NewSource(seed))
	
	for i := 0; i < 5000; i++ {
		serverID := r.Int63n(1000) + 1
		internalID := r.Int63n(int64(1 << bits))

		encoded, err := c.Encode(serverID, internalID)
		if err != nil {
			t.Fatalf("Iteration %d: Encode failed for (%d, %d): %v", i, serverID, internalID, err)
		}

		gotServer, gotInternal := c.Decode(encoded)

		if gotServer != serverID || gotInternal != internalID {
			t.Fatalf("Iteration %d: Round trip mismatch.\nInput:  (%d, %d)\nPublic: %d\nGot:    (%d, %d)", 
				i, serverID, internalID, encoded, gotServer, gotInternal)
		}
	}
}

func TestEncode_VisualCheck(t *testing.T) {
	// This test is just to manually verify the visual structure (e.g. ServerID at the top)
	bits := uint(20)
	visualMult := int64(1000000) // PublicID format: SSSxxxxxx
	c, _ := New(bits, visualMult, 1)

	serverID := int64(555)
	internalID := int64(1)

	publicID, _ := c.Encode(serverID, internalID)

	// Check that publicID starts with 555
	if publicID < 555000000 || publicID >= 556000000 {
		t.Errorf("PublicID %d does not appear to have ServerID %d with multiplier %d", publicID, serverID, visualMult)
	}
}

func TestFeistel_Deterministic(t *testing.T) {
	// Ensure that for the same seed, the encryption is deterministic
	bits := uint(20)
	visualMult := int64(1000000)
	seed := int64(8888)

	c1, _ := New(bits, visualMult, seed)
	c2, _ := New(bits, visualMult, seed)

	id := int64(12345)
	
	enc1, _ := c1.Encode(1, id)
	enc2, _ := c2.Encode(1, id)

	if enc1 != enc2 {
		t.Errorf("Same seed should produce same output. Got %d vs %d", enc1, enc2)
	}
}
