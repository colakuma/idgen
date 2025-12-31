package idgen

import (
	"context"
	"fmt"

	"github.com/colakuma/idgen/cipher"
	"github.com/redis/go-redis/v9"
)

// Generator manages ID generation for different types.
type Generator struct {
	rdb    redis.UniversalClient
	cipher *cipher.Cipher
	// types maps type name to isEncrypted boolean
	types  map[string]bool
	prefix string
}

type config struct {
	bits           uint
	visualMult     int64
	seed           int64
	encryptedTypes []string
	plainTypes     []string
	prefix         string
}

// Option defines a function to configure the Generator.
type Option func(*config)

// WithBits sets the bit size for the internal sequence.
func WithBits(bits uint) Option {
	return func(c *config) {
		c.bits = bits
	}
}

// WithVisualMult sets the multiplier for visual formatting.
func WithVisualMult(mult int64) Option {
	return func(c *config) {
		c.visualMult = mult
	}
}

// WithSeed sets the random seed for the Feistel cipher.
func WithSeed(seed int64) Option {
	return func(c *config) {
		c.seed = seed
	}
}

// WithPrefix sets the prefix for Redis keys.
func WithPrefix(prefix string) Option {
	return func(c *config) {
		c.prefix = prefix
	}
}

// WithEncryptedTypes registers ID types that require encryption (obfuscation).
func WithEncryptedTypes(types ...string) Option {
	return func(c *config) {
		c.encryptedTypes = append(c.encryptedTypes, types...)
	}
}

// WithPlainTypes registers ID types that do NOT require encryption (no obfuscation).
func WithPlainTypes(types ...string) Option {
	return func(c *config) {
		c.plainTypes = append(c.plainTypes, types...)
	}
}

// New creates a new Generator with the given Redis client and options.
// Accepts redis.UniversalClient to support both Client (single node) and ClusterClient.
func New(rdb redis.UniversalClient, opts ...Option) (*Generator, error) {
	cfg := &config{}
	for _, opt := range opts {
		opt(cfg)
	}

	// Initialize cipher with shared configuration
	cipherOpts := []cipher.Option{}
	if cfg.visualMult > 0 {
		cipherOpts = append(cipherOpts, cipher.WithVisualMult(cfg.visualMult))
	}

	c, err := cipher.New(cfg.bits, cfg.seed, cipherOpts...)
	if err != nil {
		return nil, err
	}

	g := &Generator{
		rdb:    rdb,
		cipher: c,
		types:  make(map[string]bool),
		prefix: cfg.prefix,
	}

	for _, t := range cfg.encryptedTypes {
		g.types[t] = true
	}
	for _, t := range cfg.plainTypes {
		g.types[t] = false
	}

	return g, nil
}

// NextID generates the next unique ID for the given type and serverID.
// It increments the sequence in Redis and then either obfuscates it or formats it plainly
// depending on the type configuration.
func (g *Generator) NextID(ctx context.Context, serverID int64, typeName string) (int64, error) {
	isEncrypted, ok := g.types[typeName]
	if !ok {
		return 0, fmt.Errorf("unknown ID type: %s", typeName)
	}

	// Key format: "[prefix:]id_seq:{serverID}:{typeName}"
	var key string
	if g.prefix != "" {
		key = fmt.Sprintf("%s:id_seq:%d:%s", g.prefix, serverID, typeName)
	} else {
		key = fmt.Sprintf("id_seq:%d:%s", serverID, typeName)
	}

	// Increment sequence in Redis
	seq, err := g.rdb.Incr(ctx, key).Result()
	if err != nil {
		return 0, fmt.Errorf("failed to increment sequence in redis: %w", err)
	}

	var id int64
	if isEncrypted {
		// Encode (Obfuscate) the ID
		id, err = g.cipher.Encode(serverID, seq)
	} else {
		// Encode Plain (No obfuscation)
		id, err = g.cipher.EncodePlain(serverID, seq)
	}

	if err != nil {
		return 0, fmt.Errorf("failed to encode ID: %w", err)
	}

	return id, nil
}
