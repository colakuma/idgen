package cipher

import (
	"errors"
	"math/rand"
)

// Cipher 是 ID 混淆器的核心结构体
type Cipher struct {
	rounds     int    // Feistel 轮数，建议 3 或 4
	bits       uint   // 混淆范围的位数 (例如 20 位对应 100万)
	halfBits   uint   // bits / 2
	halfMask   uint64 // 用于取半截数据的掩码
	visualMult int64  // 视觉拼接乘数 (例如 10000000，用于把 ServerID 顶到高位)
	a, b       uint64 // 轮函数的参数 (密钥)
}

// Option 定义配置函数
type Option func(*Cipher)

// WithRounds 设置轮数，默认 4
func WithRounds(r int) Option {
	return func(c *Cipher) {
		c.rounds = r
	}
}

// WithVisualMult 设置视觉拼接乘数
// 如果不设置，默认会自动计算为大于 (1<<bits) 的最小 10 的幂
func WithVisualMult(mult int64) Option {
	return func(c *Cipher) {
		c.visualMult = mult
	}
}

// New 创建一个新的混淆器
// bits: 决定了单服支持的最大用户量 (例如 20 bit ≈ 104万, 22 bit ≈ 419万, 24 bit ≈ 1677万)
// seed: 随机种子，不同的种子会产生不同的混淆结果，一旦定下来不要更改
// 默认情况下，visualMult 会根据 bits 自动计算。可以通过 WithVisualMult 覆盖。
func New(bits uint, seed int64, opts ...Option) (*Cipher, error) {
	if bits%2 != 0 {
		return nil, errors.New("bits must be an even number")
	}

	// 利用种子生成固定的参数 a 和 b
	r := rand.New(rand.NewSource(seed))

	// 自动计算默认的 visualMult
	// 找到大于 2^bits 的最小的 10 的幂
	maxVal := int64(1 << bits)
	defaultMult := int64(1)
	for defaultMult <= maxVal {
		defaultMult *= 10
	}

	c := &Cipher{
		rounds:     4, // 默认推荐 4 轮
		bits:       bits,
		halfBits:   bits / 2,
		halfMask:   (1 << (bits / 2)) - 1,
		visualMult: defaultMult,
		a:          uint64(r.Int63n(1000000000) + 1), // 随机参数 a
		b:          uint64(r.Int63n(1000000000) + 1), // 随机参数 b
	}

	for _, opt := range opts {
		opt(c)
	}

	// 安全检查：visualMult 必须大于 maxVal，否则 (ServerID, InternalID) 组合会冲突
	if c.visualMult <= maxVal {
		return nil, errors.New("visualMult must be greater than 2^bits to avoid ID collision")
	}

	return c, nil
}

// Encode 将 (ServerID, InternalID) 编码为 -> PublicID
func (c *Cipher) Encode(serverID int64, internalID int64) (int64, error) {
	// 1. 安全检查：输入的 ID 不能超过 bits 定义的范围
	maxVal := int64(1 << c.bits)
	if internalID >= maxVal {
		return 0, errors.New("internalID exceeds the bit limit")
	}

	// 2. Feistel 加密
	obfuscated := c.feistelEncrypt(uint64(internalID))

	// 3. 视觉拼接: ServerID * Mult + Obfuscated
	// 例如: 100 * 10000000 + 823451 = 100823451
	publicID := serverID*c.visualMult + int64(obfuscated)

	return publicID, nil
}

// EncodePlain 将 (ServerID, InternalID) 编码为 -> PublicID (不混淆)
func (c *Cipher) EncodePlain(serverID int64, internalID int64) (int64, error) {
	// 1. 安全检查：输入的 ID 不能超过 bits 定义的范围
	maxVal := int64(1 << c.bits)
	if internalID >= maxVal {
		return 0, errors.New("internalID exceeds the bit limit")
	}

	// 2. 直接使用原始 ID (不加密)
	
	// 3. 视觉拼接: ServerID * Mult + InternalID
	publicID := serverID*c.visualMult + internalID

	return publicID, nil
}

// Decode 将 PublicID 解码为 -> (ServerID, InternalID)
func (c *Cipher) Decode(publicID int64) (int64, int64) {
	// 1. 拆解 ServerID 和 混淆部分
	serverID := publicID / c.visualMult
	obfuscated := publicID % c.visualMult

	// 2. Feistel 解密
	// 注意：如果 publicID 是非法的（比如混淆部分超过了 bits 范围），解密结果将不可预知，但不会报错
	internalID := c.feistelDecrypt(uint64(obfuscated))

	return serverID, int64(internalID)
}

// feistelEncrypt 核心加密逻辑
func (c *Cipher) feistelEncrypt(val uint64) uint64 {
	left := val >> c.halfBits
	right := val & c.halfMask

	for i := 0; i < c.rounds; i++ {
		// round function: F(R)
		fVal := (right*c.a + c.b) & c.halfMask
		newRight := left ^ fVal

		left = right
		right = newRight
	}

	return (left << c.halfBits) | right
}

// feistelDecrypt 核心解密逻辑 (过程必须是 Encrypt 的严格逆序)
func (c *Cipher) feistelDecrypt(val uint64) uint64 {
	left := val >> c.halfBits
	right := val & c.halfMask

	for i := 0; i < c.rounds; i++ {
		// Encrypt 逻辑回顾:
		// fVal = F(right)
		// newRight = left ^ fVal
		// left = right
		// right = newRight

		// Decrypt 逻辑推导 (已知 left=Ln, right=Rn):
		// 因为 Ln = R(n-1) 且 Rn = L(n-1) ^ F(R(n-1))
		// 所以 R(n-1) = left
		// 且 L(n-1) = Rn ^ F(Ln) = right ^ F(left)

		fVal := (left*c.a + c.b) & c.halfMask
		prevLeft := right ^ fVal
		prevRight := left

		left = prevLeft
		right = prevRight
	}

	return (left << c.halfBits) | right
}
