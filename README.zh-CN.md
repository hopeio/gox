# gox

[![Go Reference](https://pkg.go.dev/badge/github.com/hopeio/gox.svg)](https://pkg.go.dev/github.com/hopeio/gox)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md)

```bash
go get github.com/hopeio/gox@latest
```

模块化的 Go 生产级基础库。**每个目录都是独立包**——只引入任务引擎、ID 生成器、HTTP Client 或
零拷贝字符串工具，不会带上其余部分。共 120 个包，API 风格贴近标准库，全程泛型。

```go
import (
	"github.com/hopeio/gox/idgen"
	"github.com/hopeio/gox/scheduler"
)
```

## 为什么需要它

标准库很强，但日常服务仍然不够用。每个团队都会重复实现同一批东西：带背压的 worker、Snowflake
ID、可换后端的 JSON、LRU/ARC 缓存、带链路的 GORM 分页、流畅的 HTTP Client、zap 封装、结构体 →
flag/env 绑定、按 tag 绑请求、防 SSRF 的拨号器、从类型生成 OpenAPI。

gox 把这些能力拆成互相独立的包，并且在热路径上保持便宜：反射元数据（结构体字段计划、tag 设置、
GORM 条件字段）按类型解析一次并缓存，tag 解析不产生中间切片，字符串/字节互转零拷贝。

## 特色

### 任务引擎 —— `scheduler`

```go
eng := scheduler.NewEngine[string](16, scheduler.WithMaxPending[string](2048))
eng.ErrHandlerRetryTimes(3).
	Limiter(rate.Limit(100), 100).
	KindRandSpeedLimit(1, time.Second, 3*time.Second)

eng.Run(&scheduler.Task[string]{
	Key:      "crawl:home",
	Priority: 10,
	Run: func(ctx context.Context) ([]*scheduler.Task[string], error) {
		// 返回任务即扇出；已在队列中的 key 会被去重
		return nil, nil
	},
})
```

- key 类型泛型化（`uint64 | string | byte | int | int32 | uint32 | int64`）；用优先级堆决定下一个
  执行谁，队列中重复的 key 会被丢弃。
- worker 池支持动态 `AddWorker`，以及周期性的固定 worker（`NewFixedWorker`、`AddFixedTasks`）。
- 限速：令牌桶 `Limiter`、固定/随机间隔 ticker，以及按 `Kind` 的限速（`SkipKind`、`KindLimiter`、
  `KindSpeedLimit`）。
- 背压：`WithMaxPending` 限制在途任务数，就绪堆不会无限增长；它不会阻塞 worker。
- 错误策略可插拔：成功前一直重排、重试 N 次、落文件，或自定义 handler；每个任务保留执行日志
  与计数。
- 队列排空后 `Run` 返回；`Stop` / `StopAfter` / `WithContext` / `OnStop` 控制生命周期。小场景用
  `Poller`、`Parallel`、`RetryRun`。
- 监控循环每个间隔（默认 5s，可用 `MonitorInterval` 调整）会向 stdout 打印一行进度摘要。

### ID —— `idgen`

```go
node := idgen.NewSnowflake(1, 10) // 节点 id、节点位宽
_ = node.Generate()               // uint64

id := idgen.UniqueID()            // 16 字节随机 id
_ = id.Base58()                   // 另有 Hex / Base32 / Base62 / Base64 / Bytes，JSON 安全

_ = idgen.NewOrderedID()          // 单调递增的 uint64
```

### 可换后端的 JSON —— `encoding/json`

```go
data, err := jsonx.Marshal(payload)      // API 与 encoding/json 一致
s, err := jsonx.MarshalToString(payload)
err = jsonx.UnmarshalFromString(s, &payload)
```

```bash
go build -tags sonic    # bytedance/sonic，仅 amd64
go build -tags go_json  # goccy/go-json
```

不带 tag 时就是 `encoding/json`。包里还有不分配的扫描器（`DecodeInt`、`DecodeString`、
`DecodeBool`、`Unquote`），不用反序列化就能看 payload。

### 进程内缓存 —— `container/cache`

```go
store := cache.New(4096).
	Expiration(10 * time.Minute).
	LoaderFunc(func(key any) (any, time.Duration, error) { return load(key) }).
	EvictedFunc(func(k, v any) { … }).
	LRU() // 或 LFU() / ARC() / Simple()

_ = store.Set("sess:"+id, sess, cache.DefaultExpiration)
v, err := store.Get("sess:" + id) // 未命中时 loader 只会执行一次
```

LRU / LFU / ARC / 简单 map，逐条 TTL 加清理协程，`SetNX`，所有数值类型的原子
`Increment`/`Decrement`，命中/未命中统计，added/evicted/clear 回调。loader 调用由内置 singleflight
去重，冷 key 上的惊群只会跑一次 loader；`GetIFPresent` 不等待进行中的加载。

### HTTP Client —— `net/http/client`

```go
cli := client.New().
	BaseUrl("https://api.example.com").
	Timeout(5 * time.Second).
	RetryTimes(3).
	AddHeader("X-Trace", traceID).
	DisableLog()

var user User
err := cli.Get("/users/1", nil, &user)          // param → query，response → JSON

err = cli.PostRequest("/users").
	ContentType(client.ContentTypeJson).
	Do(&CreateUser{Name: "a"}, &user)
```

- 流畅式 Client：base URL、header、超时、带间隔和重试钩子的重试、代理控制、自定义请求/响应
  （反）序列化、带级别的访问日志，以及流式与原始变体（`DoStream`、`DoRaw`、`DoAs[RESP]`、
  `DoResponse`）。
- 一次性调用直接用包级 `Get` / `Post` / `Put` / `Delete` / `GetStream` / `Download`。
- 下载：通过 `Range` 断点续传，写入 `.downloading` 临时文件，覆盖/续传模式、重试、附件处理；
  另有 M3U8 下载器（`client/m3u8`、`client/m3u8/refresh`）和 HTTP/3 Client（`client/http3`）。

### SSRF 闸门 —— `net/http/safedial`

```go
policy := safedial.Policy{AllowPrivate: false} // 另有 Allow / Deny 前缀，或 AllowFunc
httpClient := policy.Client(10 * time.Second)  // 闸门在 Dialer.Control，不跟随重定向
```

当 URL 来自用户或运维时，只校验 URL 不够：重定向和 DNS rebinding 都能绕过。`safedial` 拦的是
**真正要拨号的那个地址**，所以回环、链路本地（云元数据 `169.254.169.254`）、多播以及默认情况下的
私网段都会被拒绝；`ValidateURL` 负责静态部分（scheme、host）。

### 从类型生成 OpenAPI —— `net/http/openapi`

```go
api := openapi.NewAPI("orders")
api.Post("/users").
	HasRequestModel(openapi.ModelOf[CreateUser]()).
	HasResponseModel(200, openapi.ModelOf[User]()).
	HasTags([]string{"users"})

spec, err := api.Spec()                          // *openapi3.T
_ = openapi.WriteToFile("./apidoc", "orders", spec)
openapi.Openapi(mux, "/openapi", "./apidoc")     // 对外提供；也有 Redoc
```

路由、参数、模型（带 enum/nullable/description 选项和自定义 schema 钩子）以及源码包里的文档注释
都会被转成 OpenAPI 3 文档——不用维护注解，也没有第二份事实来源。

### SQL 与 GORM —— `database/sql`、`database/sql/gorm`、`database/redis`

```go
type OrderQuery struct {
	UserID int    `sqlcond:"column:user_id;operate:="`
	Status string `sqlcond:"column:status;operate:in"`
}

page := &sqlx.List{Pagination: sqlx.Pagination{No: 1, Size: 50}, Sort: sqlx.Sorts{{Field: "id"}}}
orders, total, err := gormx.FindList[Order](db, page) // 过滤 + 计数 + 分页 + 排序

db = db.Where(gormx.AndConditionBy(q))               // 结构体 → clause.Expression
db.Use(gormx.NewOTelPlugin(gormx.WithDBSystem("postgresql")))
```

- `sqlx` 是共享词汇表：`List`、`Pagination`、`Sorts`、`FilterExprs`、`Cursor`、`Json` / `Null` /
  数组列类型、软删除辅助。
- `gormx` 把它们变成查询：`FindList[T]`（计数走独立 Session，再分页 + 排序）、按 `sqlcond` tag
  的反射条件（按字段缓存）、按主键 exists/delete、基于 zap 的 GORM logger、JSON/日期序列化器、
  模型生成器，以及 OpenTelemetry 插件（span、耗时/行数指标、可选查询变量）。
- `database/redis` 提供与 GORM 同形状的命令访问日志——耗时、命令、行数、调用方、trace/span——带慢
  命令阈值，另有 hash ↔ 结构体互转。
- `database/sql/mysql`、`database/sql/postgres` 提供方言常量和 DB 状态采集器。

### tag 与绑定 —— `kvstruct`、`structtag`

`kvstruct` 按 tag 把 `map[string]string` / `map[string][]string` / getter 映射到结构体，字段元数据
按类型缓存，支持自定义转换器、别名 tag 和未知键策略。它是 [mix](https://github.com/hopeio/mix)
请求绑定和 [initialize](https://github.com/hopeio/initialize) flag 绑定背后的那一层。`structtag`
把 `key:value;key:value` 形式的设置 tag 直接解析进结构体或 map——不用正则、不产生中间切片——需要
全部键时也能解析完整 struct tag。

### 进程基础设施 —— `log`、`eflag`

```go
type Options struct {
	Addr string `flag:"name:addr;short:a;env:ADDR;default::8080;usage:listen address"`
}
var opt Options
_ = eflag.Bind(os.Args, &opt)     // 或 eflag.AddFlag(cobraCmd.Flags(), &opt)

log.SetDefaultLogger(log.NewProductionConfig("orders").NewLogger())
log.Infow("up", zap.String("addr", opt.Addr))
log.RawJson("body", raw)          // 原样嵌入 JSON，不重新编码
log.Context(ctx)                  // 从 context 取 trace / span 字段
```

`log` 封装 zap：全局默认 logger、开发/生产配置、自定义 encoder、OpenTelemetry 桥接、stack /
no-caller 变体，以及 `ValueLevelNotify` 这类范围检查（「这个超时大得可疑」）。`eflag` 把结构体变成
pflag，并支持 env 兜底、忽略未知 flag，所以一个二进制可以承载多个子命令。

### 序列 —— `iter`、`slices`、`maps`、`types`

```go
result := iter.NewStream(slices.Values(nums)). // 标准库 slices.Values
	Filter(func(n int) bool { return n%2 == 0 }).
	Map(func(n int) int { return n * n }).
	Collect()
```

`iter` 是基于 `iter.Seq` 的完整流库：map/filter/flatMap/peek/distinct/sorted/limit/skip/until、
fold/reduce、group/partition/zip/chunk、min/max/mean/median、any/all/none，以及 channel 与 `Seq2`
适配。`slices`、`maps` 是即时版本（按 key 的集合运算、去重、统计、安全转换）。`types` 放共享
词汇——`Option`、`Result`、`Pair`、`Tuple`、`Ref`、函数形状、数值转换——`types/constraints` 放泛型
约束。

### 容器、反射、零拷贝

- `container`：堆（基于约束、比较器、索引三种）、双向链表、链表、跳表、Redis 风格 ziplist、队列与
  环形队列、栈与最小栈、集合、bitmap（`BitVec`、`Bitmap`、GC stack map）、一致性哈希、B 树、
  红黑树，以及带 URL 参数的基数树。
- `reflect`：Go 运行时类型内部结构（`Type`、`Iface`、`Itab`、`Eface`、map 迭代器）、指针/函数辅助、
  `reflect/aop` 代理。
- `unsafe` 与 `strings`：零拷贝 `ToBytes` / `FromBytes`、`Cast` / `CastSlice`、`NoEscape`，以及带
  类型的字符串解析、大小写转换和格式化。

### 媒体、编码、SDK

- `media/image`：按重叠区域拼接、对比度、蒙版、灰度；`media/image/{color,qrcode,raw,svg}`：颜色
  转换、二维码、原始 BGR 帧、SVG 图形；`media/video`：MP4 时长与 box 头。
- `encoding`：base58/base62、二进制打包、流式 Excel 导出、M3U8 解析、msgpack、wire 级 protobuf
  解码，以及 Gerber（PCB）解析器和 SVG 处理器。
- `sdk`：ffmpeg / libheif / libjxl / mp4box 命令封装（HEIC、JXL、AVIF、AV1、WebP）、GoCV 辅助、
  chromedp、钉钉与企业微信机器人、Cloudflare DDNS、Node 与 Go 工具链辅助。
- `math`：位转换、十进制、统计、随机文本，以及 2D/3D 几何（点、弧、多边形、仿射矩阵、矩阵求逆）。

### 其余

`net`（IP 发现与转换）、`net/url`、`net/mail`（SMTP）、`net/http`（header 常量、recorder、gzip、
上传、文件监听、中间件、debug 端点）、`os/fs`（复制/移动/遍历/去重/同步/MD5/并行查找/下载）、
`os/fs/watch`、`os/exec`、`os/win`、`io`（限速 reader/writer）、`time`（时间类型、编码、ticker）、
`crypto`（AES ECB/CBC、MD5、TLS 配置）、`sync`（对象池、原子辅助、带锁容器、环形队列）、
`text/encoding`（GBK ↔ UTF-8、拼音、ASCII）、`terminal`（进度条、ANSI 样式与渐变）、`mock`
（结构体假数据）、`runtime`（goroutine id、调用栈帧、pprof 辅助）、`cmp`、`archive/zip`。

## 包一览

| 路径 | 作用 |
|---|---|
| `.` | 微型泛型：`Pointer`、`Nil`、`Zero`、`Match`、`TernaryOperator` |
| **并发与调度** | |
| `scheduler` | 泛型任务引擎、poller、并行执行、重试 |
| `sync` | 对象池、原子辅助、CAS 节点、wait group 状态 |
| `sync/{heap,list,map,queue,stack}` | 带锁容器 |
| `sync/queue/ringqueue` | 有界环形队列 |
| `runtime`、`runtime/pprof` | goroutine id、调用栈帧、内存/栈打印、profile 文件 |
| **数据结构** | |
| `container` | 容器接口（`Store`、`Get`、`Set`、`Collector`…） |
| `container/cache` | LRU / LFU / ARC / 简单缓存，带 TTL、loader、singleflight、统计 |
| `container/heap`、`heap/cmpfunc`、`heap/idxless` | 按约束、比较器、索引的堆 |
| `container/list`、`list/linkedlist`、`list/skiplist`、`list/ziplist` | 链表类 |
| `container/queue`、`queue/ringqueue` | 队列 |
| `container/stack`、`stack/minstack` | 栈 |
| `container/set` | 泛型集合 |
| `container/bitmap` | `BitVec`、`Bitmap`、GC stack map |
| `container/consistenthash` | 一致性哈希环 |
| `container/tree/{btree,rbtree,radixtree}` | B 树、红黑树、URL 基数树 |
| `container/node` | 共享节点类型 |
| **ID、编码、文本** | |
| `idgen` | Snowflake、唯一 ID、有序 ID |
| `encoding` | 编解码接口与格式 |
| `encoding/json` | 可换后端的 JSON（`sonic`、`go_json`） |
| `encoding/{base58,base62,binary}` | 短编码、整数打包 |
| `encoding/excel` | 流式 Excel 导出 |
| `encoding/gerber`、`gerber/svg` | Gerber 解析与 SVG 处理 |
| `encoding/m3u8` | M3U8 播放列表 |
| `encoding/msgpack`、`encoding/protobuf` | msgpack、wire 级 protobuf |
| `strings`、`unsafe` | 零拷贝转换、类型化解析、unsafe 视图 |
| `text/encoding`、`/ascii`、`/pinyin`、`/unicode` | 字符集探测与转换、拼音、unicode 辅助 |
| `text/template` | 共享模板注册表 |
| `structtag`、`kvstruct` | struct tag 解析、按 tag 绑定 |
| **集合与类型** | |
| `iter`、`slices`、`maps` | 流与泛型集合辅助 |
| `types`、`types/constraints` | `Option` / `Result` / `Pair` / `Tuple`、函数形状、约束 |
| `types/request`、`types/response` | 共享的请求/响应列表形状 |
| `cmp` | 比较器与按 key 的相等判断 |
| `math`、`math/{bits,decimal,geom,rand}` | 数值、位转换、十进制、几何、随机文本 |
| **网络与 HTTP** | |
| `net` | 本机/私网/外网 IP，IPv4 ↔ uint32 |
| `net/url` | 按 tag 生成 query 参数、URL 解析 |
| `net/mail` | 带模板的 SMTP 邮件 |
| `net/http` | header/content-type 常量、recorder、gzip、上传、文件监听、中间件、debug 端点 |
| `net/http/client`、`/http3`、`/m3u8`、`/m3u8/refresh` | 流畅式 Client、HTTP/3、M3U8 下载器 |
| `net/http/openapi` | OpenAPI 3 生成与 Redoc |
| `net/http/safedial` | 出站地址闸门（SSRF） |
| **存储** | |
| `database/sql` | 列表/分页/排序/过滤词汇、列类型、SQL 构造 |
| `database/sql/gorm` | 分页、反射条件、logger、序列化器、OTel 插件、生成器 |
| `database/sql/{mysql,postgres}` | 方言常量、DB 状态采集 |
| `database/redis` | 命令访问日志、hash ↔ 结构体 |
| **OS、IO、时间、加密** | |
| `os`、`os/exec`、`os/win`、`os/shm` | 进程辅助、shell 命令、Windows API、Windows 共享内存 |
| `os/fs`、`os/fs/path`、`os/fs/watch` | 文件操作、路径辅助、fsnotify 封装 |
| `io` | 限速 reader/writer、`WriterToCloser`、限长 writer |
| `time` | 时间类型、编码、ticker、零值时间辅助 |
| `crypto/{aes,md5,tls}` | AES ECB/CBC、MD5、TLS 配置 |
| `archive/zip` | 目录压缩 |
| **反射** | |
| `reflect`、`reflect/aop` | 运行时类型内部结构、值辅助、代理 |
| **媒体与 SDK** | |
| `media/image`、`/color`、`/qrcode`、`/raw`、`/svg` | 图像拼接与分析、颜色、二维码、原始帧、SVG |
| `media/video` | MP4 时长与 box |
| `sdk/{ffmpeg,libheif,libjxl,mp4box,gocv,chromedp}` | 媒体工具链与浏览器自动化 |
| `sdk/{dingtalk,qyweixin,cloudflare,node,go}` | 机器人、DDNS、工具链辅助 |
| **终端、假数据、工具** | |
| `terminal`、`terminal/style` | 进度条、ANSI 颜色与渐变 |
| `mock` | 按 tag 生成结构体假数据 |
| `tools/{ddns,gerber,goat,proxy,x509}` | 独立命令：DDNS、Gerber 分析、C→Go 汇编翻译、跨域反向代理、自签证书 |

请显式 import 子包，例如 `github.com/hopeio/gox/scheduler`。

## 环境与构建说明

- Go 1.27 及以上。
- `sdk/gocv` 通过 cgo 依赖 OpenCV（`pkg-config opencv4`）；`sdk/ffmpeg`、`sdk/libheif`、
  `sdk/libjxl`、`sdk/mp4box` 调用对应二进制；`sdk/chromedp` 需要 Chrome 或 Chromium。模块其余
  部分是纯 Go。
- `os/win` 与 `os/shm` 仅支持 Windows。

## 许可证

[MIT](LICENSE)。源自其它项目的部分保留各自条款：`LICENSE-Apache`（Apache-2.0）、
`container/cache/LICENSE`（MIT，gcache）、`encoding/m3u8/LICENSE`、
`net/http/openapi/License`（MIT）、`tools/goat/LICENSE`（Apache-2.0）——再分发时请一并查看对应
子目录的文件。
