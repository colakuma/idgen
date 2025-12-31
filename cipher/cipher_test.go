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
		visualMult int64 // 0 means use default
		seed       int64
		wantErr    bool
		checkMult  int64 // 0 means don't check exact value
	}{
		// 2^20 = 1,048,576. Default mult should be 10,000,000 (10^7)
		{"Valid 20 bits (Default Mult)", 20, 0, 12345, false, 10000000},
		// 2^24 = 16,777,216. Default mult should be 100,000,000 (10^8)
		{"Valid 24 bits (Default Mult)", 24, 0, 12345, false, 100000000},
		// Manual mult
		{"Valid 20 bits (Manual Mult)", 20, 100000000, 12345, false, 100000000},
		// Invalid bits
		{"Invalid odd bits", 21, 0, 12345, true, 0},
		// Invalid manual mult (too small)
		{"Invalid manual mult", 20, 1000000, 12345, true, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := []Option{}
			if tt.visualMult > 0 {
				opts = append(opts, WithVisualMult(tt.visualMult))
			}

			c, err := New(tt.bits, tt.seed, opts...)
			if (err != nil) != tt.wantErr {
				t.Errorf("New() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && c == nil {
				t.Error("New() returned nil cipher for valid input")
			}
			if !tt.wantErr && tt.checkMult > 0 {
				if c.visualMult != tt.checkMult {
					t.Errorf("Expected visualMult %d, got %d", tt.checkMult, c.visualMult)
				}
			}
		})
	}
}

func TestEncodeDecode_Basic(t *testing.T) {
	// Configuration
	bits := uint(20) // 2^20 approx 1 million
	visualMult := int64(10000000)
	seed := int64(999)

	c, err := New(bits, seed, WithVisualMult(visualMult))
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
	// 2^10 = 1024. Manual mult 10000 is safe.
	c, _ := New(bits, 1, WithVisualMult(10000))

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
	
	c, err := New(bits, seed, WithVisualMult(visualMult), WithRounds(4))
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
	visualMult := int64(10000000) // PublicID format: SSSxxxxxxx
	c, _ := New(bits, 1, WithVisualMult(visualMult))

	serverID := int64(555)
	internalID := int64(1)

	publicID, _ := c.Encode(serverID, internalID)

	// Check that publicID starts with 555
	if publicID < 5550000000 || publicID >= 5560000000 {
		t.Errorf("PublicID %d does not appear to have ServerID %d with multiplier %d", publicID, serverID, visualMult)
	}
}

func TestFeistel_Deterministic(t *testing.T) {
	// Ensure that for the same seed, the encryption is deterministic
	bits := uint(20)
	visualMult := int64(10000000)
	seed := int64(8888)

	c1, _ := New(bits, seed, WithVisualMult(visualMult))
	c2, _ := New(bits, seed, WithVisualMult(visualMult))

	id := int64(12345)
	
	enc1, _ := c1.Encode(1, id)
	enc2, _ := c2.Encode(1, id)

	if enc1 != enc2 {
		t.Errorf("Same seed should produce same output. Got %d vs %d", enc1, enc2)
	}
}
