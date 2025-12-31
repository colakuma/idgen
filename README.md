# idgen - 分布式唯一 ID 生成器

`idgen` 是一个用 Go 语言编写的分布式唯一 ID 生成库。它结合了 Redis 的原子自增特性和 Feistel 置换加密算法，旨在生成既唯一、又具有视觉格式化效果、且可选混淆（看起来随机）的 ID。

> **注意：本项目代码由 AI 辅助生成。**

## 核心特性

*   **分布式序列：** 利用 Redis 的 `INCR` 命令确保在分布式环境下生成的序列号绝对唯一且单调递增。
*   **ID 混淆 (加密)：** 实现了一个改进的 Feistel 密码算法，可以将连续的自增序列映射为看起来随机的数字。这对于保护业务数据（如用户增长率、订单总量）非常有用。
*   **视觉格式化：** 生成的 ID 结构为 `ServerID * VisualMult + Sequence`，方便通过 ID 直接识别所属的服务器或分片（Shard）。
*   **独立计数：** 每个 `ServerID` 和 `typeName` 的组合都拥有独立的 Redis 计数器，互不干扰。
*   **高度可定制：**
    *   支持设置 Redis Key 前缀。
    *   支持配置序列位宽（Bits）、混淆种子（Seed）和视觉倍数（VisualMult）。
    *   支持针对不同业务类型（Type）选择是否启用混淆。

## 快速开始

### 安装

```bash
go get github.com/colakuma/idgen
```

### 使用示例

```go
package main

import (
	"context"
	"fmt"
	"github.com/colakuma/idgen"
	"github.com/redis/go-redis/v9"
)

func main() {
	// 1. 初始化 Redis 客户端
	rdb := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
	})

	// 2. 创建生成器
	gen, _ := idgen.New(rdb,
		idgen.WithPrefix("my_app"),       // 设置 Redis Key 前缀
		idgen.WithBits(20),               // 序列占用 20 位 (约 100 万)
		idgen.WithVisualMult(1000000),    // ServerID 左移 100 万
		idgen.WithSeed(123456),           // 混淆种子
		idgen.WithEncryptedTypes("user"), // "user" 类型启用混淆
		idgen.WithPlainTypes("order"),   // "order" 类型保持原始顺序
	)

	ctx := context.Background()

	// 3. 生成 ID
	// 参数顺序: context, serverID, typeName
	userID, _ := gen.NextID(ctx, 101, "user")
	orderID, _ := gen.NextID(ctx, 101, "order")

	fmt.Printf("Generated User ID: %d\n", userID)
	fmt.Printf("Generated Order ID: %d\n", orderID)
}
```

## Redis Key 设计

生成的 Redis Key 格式如下：
*   **无前缀：** `id_seq:{serverID}:{typeName}`
*   **有前缀：** `{prefix}:id_seq:{serverID}:{typeName}`

这种设计确保了在多服务、多 ServerID、多业务类型的情况下，计数器能够完全隔离。

## 配置选项 (Functional Options)

*   `WithPrefix(string)`: 设置所有 Redis Key 的前缀。
*   `WithBits(uint)`: 设置内部序列的位宽（必须为偶数）。
*   `WithVisualMult(int64)`: 设置 ServerID 的偏移倍数。
*   `WithSeed(int64)`: 设置 Feistel 算法的随机种子。
*   `WithEncryptedTypes(...string)`: 注册需要加密混淆的业务类型。
*   `WithPlainTypes(...string)`: 注册保持原始自增顺序的业务类型。

## 开发与测试

本项目使用 `miniredis` 进行单元测试，无需依赖外部 Redis 环境即可运行：

```bash
go test -v ./...
```

## 开源协议

本项目采用 [MIT](LICENSE) 协议开源。
