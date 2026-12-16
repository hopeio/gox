# gox

[![Go Reference](https://pkg.go.dev/badge/github.com/hopeio/gox.svg)](https://pkg.go.dev/github.com/hopeio/gox)
[![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[中文文档](README.zh-CN.md)

```bash
go get github.com/hopeio/gox@latest
```

A modular Go library of production building blocks. **Every directory is its own package** —
import the task engine, the ID generator, the HTTP client or the zero-copy string helper
without dragging in the rest. 120 packages, stdlib-like APIs, generics throughout.

```go
import (
	"github.com/hopeio/gox/idgen"
	"github.com/hopeio/gox/scheduler"
)
```

## Why it exists

The standard library is excellent and incomplete for day-to-day services. Every team ends up
re-implementing the same pieces: a worker pool with backpressure, Snowflake IDs, JSON that can
swap backends, an LRU/ARC cache, GORM paging with tracing, a fluent HTTP client, a zap
wrapper, struct → flag/env binding, tag-driven request binding, an SSRF-safe dialer, OpenAPI
generation from types.

gox collects those pieces as independent packages, and keeps them cheap on hot paths:
reflection metadata (struct field plans, tag settings, GORM condition fields) is parsed once
and cached per type, tag parsing avoids intermediate slices, and the string/byte helpers are
zero-copy.

## Highlights

### Task engine — `scheduler`

```go
eng := scheduler.NewEngine[string](16, scheduler.WithMaxPending[string](2048))
eng.ErrHandlerRetryTimes(3).
	Limiter(rate.Limit(100), 100).
	KindRandSpeedLimit(1, time.Second, 3*time.Second)

eng.Run(&scheduler.Task[string]{
	Key:      "crawl:home",
	Priority: 10,
	Run: func(ctx context.Context) ([]*scheduler.Task[string], error) {
		// returning tasks fans out; keys already queued are de-duplicated
		return nil, nil
	},
})
```

- Generic over the key type (`uint64 | string | byte | int | int32 | uint32 | int64`);
  a priority heap decides what runs next and duplicate keys are dropped while queued.
- Worker pool with dynamic `AddWorker` and fixed workers (`NewFixedWorker`,
  `AddFixedTasks`) for periodic jobs.
- Rate control: token-bucket `Limiter`, fixed/random interval tickers, and per-`Kind`
  limits (`SkipKind`, `KindLimiter`, `KindSpeedLimit`).
- Backpressure: `WithMaxPending` caps in-flight tasks, so the ready heap cannot grow without
  bound; workers are never blocked by it.
- Error policy is pluggable: requeue until success, retry N times, dump to a file, or your
  own handler; every task keeps its execution log and counters.
- `Run` returns when the queue drains; `Stop` / `StopAfter` / `WithContext` / `OnStop` drive
  the lifecycle. `Poller`, `Parallel` and `RetryRun` cover the small cases.
- The monitor loop prints a one-line progress summary to stdout every interval (5s by
  default, `MonitorInterval` to change).

### IDs — `idgen`

```go
node := idgen.NewSnowflake(1, 10) // node id, node bit width
_ = node.Generate()               // uint64

id := idgen.UniqueID()            // 16-byte random id
_ = id.Base58()                   // also Hex / Base32 / Base62 / Base64 / Bytes, JSON-safe

_ = idgen.NewOrderedID()          // monotonically increasing uint64
```

### JSON with a swappable backend — `encoding/json`

```go
data, err := jsonx.Marshal(payload)      // same API as encoding/json
s, err := jsonx.MarshalToString(payload)
err = jsonx.UnmarshalFromString(s, &payload)
```

```bash
go build -tags sonic    # bytedance/sonic, amd64 only
go build -tags go_json  # goccy/go-json
```

Without a tag it is `encoding/json`. The package also has allocation-free scanners
(`DecodeInt`, `DecodeString`, `DecodeBool`, `Unquote`) for poking at a payload without
unmarshalling it.

### In-process cache — `container/cache`

```go
store := cache.New(4096).
	Expiration(10 * time.Minute).
	LoaderFunc(func(key any) (any, time.Duration, error) { return load(key) }).
	EvictedFunc(func(k, v any) { … }).
	LRU() // or LFU() / ARC() / Simple()

_ = store.Set("sess:"+id, sess, cache.DefaultExpiration)
v, err := store.Get("sess:" + id) // a miss goes through the loader exactly once
```

LRU / LFU / ARC / simple map, per-entry TTL plus a janitor, `SetNX`, atomic
`Increment`/`Decrement` for every numeric type, hit/miss statistics, added/evicted/clear
callbacks. Loader calls are de-duplicated with an internal singleflight group, so a stampede
on a cold key runs the loader once; `GetIFPresent` does not wait for an in-flight load.

### HTTP client — `net/http/client`

```go
cli := client.New().
	BaseUrl("https://api.example.com").
	Timeout(5 * time.Second).
	RetryTimes(3).
	AddHeader("X-Trace", traceID).
	DisableLog()

var user User
err := cli.Get("/users/1", nil, &user)          // param → query, response → JSON

err = cli.PostRequest("/users").
	ContentType(client.ContentTypeJson).
	Do(&CreateUser{Name: "a"}, &user)
```

- Fluent client: base URL, headers, timeout, retries with interval and a retry hook, proxy
  control, custom request/response (un)marshalers, an access log with levels, streaming and
  raw variants (`DoStream`, `DoRaw`, `DoAs[RESP]`, `DoResponse`).
- Package-level `Get` / `Post` / `Put` / `Delete` / `GetStream` / `Download` for one-offs.
- Downloads: resume over `Range` into a `.downloading` temp file, overwrite/continue modes,
  retries, attachment handling; plus M3U8 downloaders (`client/m3u8`, `client/m3u8/refresh`)
  and an HTTP/3 client (`client/http3`).

### SSRF gate — `net/http/safedial`

```go
policy := safedial.Policy{AllowPrivate: false} // + Allow / Deny prefixes, or AllowFunc
httpClient := policy.Client(10 * time.Second)  // gate in Dialer.Control, no redirects
```

When a URL comes from a user or an operator, validating it is not enough: redirects and DNS
rebinding both bypass a URL check. `safedial` gates the **address actually about to be
dialed**, so loopback, link-local (cloud metadata at `169.254.169.254`), multicast and — by
default — private ranges are refused; `ValidateURL` covers the static part (scheme, host).

### OpenAPI from types — `net/http/openapi`

```go
api := openapi.NewAPI("orders")
api.Post("/users").
	HasRequestModel(openapi.ModelOf[CreateUser]()).
	HasResponseModel(200, openapi.ModelOf[User]()).
	HasTags([]string{"users"})

spec, err := api.Spec()                          // *openapi3.T
_ = openapi.WriteToFile("./apidoc", "orders", spec)
openapi.Openapi(mux, "/openapi", "./apidoc")     // serve it; Redoc is available too
```

Routes, parameters, models (with enum/nullable/description options and custom schema hooks)
and doc comments from the source packages are turned into an OpenAPI 3 document — no
annotations to maintain, no second source of truth.

### SQL and GORM — `database/sql`, `database/sql/gorm`, `database/redis`

```go
type OrderQuery struct {
	UserID int    `sqlcond:"column:user_id;operate:="`
	Status string `sqlcond:"column:status;operate:in"`
}

page := &sqlx.List{Pagination: sqlx.Pagination{No: 1, Size: 50}, Sort: sqlx.Sorts{{Field: "id"}}}
orders, total, err := gormx.FindList[Order](db, page) // filters + count + page + sort

db = db.Where(gormx.AndConditionBy(q))               // struct → clause.Expression
db.Use(gormx.NewOTelPlugin(gormx.WithDBSystem("postgresql")))
```

- `sqlx` holds the shared vocabulary: `List`, `Pagination`, `Sorts`, `FilterExprs`, `Cursor`,
  `Json` / `Null` / array column types, soft-delete helpers.
- `gormx` turns it into queries: `FindList[T]` (count on its own session, then page + sort),
  reflective conditions from `sqlcond` tags (cached per field), exists/delete-by-primary
  helpers, a zap-backed GORM logger, JSON/date serializers, a model generator, and an
  OpenTelemetry plugin (spans, duration/row metrics, optional query variables).
- `database/redis` adds a command access log in the same shape as the GORM one — elapsed,
  command, rows, caller, trace/span — with a slow-command threshold, plus hash ↔ struct
  encoding.
- `database/sql/mysql` and `database/sql/postgres` carry dialect constants and DB-stat
  collectors.

### Tags and binding — `kvstruct`, `structtag`

`kvstruct` maps `map[string]string` / `map[string][]string` / getters onto structs by tag,
with per-type cached field metadata, custom converters, alias tags and unknown-key policy.
It is the binding layer behind [mix](https://github.com/hopeio/mix) requests and
[initialize](https://github.com/hopeio/initialize) flags. `structtag` parses
`key:value;key:value` setting tags straight into a struct or a map — no regex, no
intermediate slices — and parses full struct tags when you need every key.

### Process plumbing — `log`, `eflag`

```go
type Options struct {
	Addr string `flag:"name:addr;short:a;env:ADDR;default::8080;usage:listen address"`
}
var opt Options
_ = eflag.Bind(os.Args, &opt)     // or eflag.AddFlag(cobraCmd.Flags(), &opt)

log.SetDefaultLogger(log.NewProductionConfig("orders").NewLogger())
log.Infow("up", zap.String("addr", opt.Addr))
log.RawJson("body", raw)          // embed JSON without re-encoding it
log.Context(ctx)                  // trace / span fields from the context
```

`log` wraps zap with a global default, development/production configs, a custom encoder, an
OpenTelemetry bridge, stack/no-caller variants, and range checks such as
`ValueLevelNotify` ("this timeout is suspiciously large"). `eflag` turns a struct into pflag
flags with env fallbacks and ignores unknown flags, so one binary can host several
subcommands.

### Sequences — `iter`, `slices`, `maps`, `types`

```go
result := iter.NewStream(slices.Values(nums)). // stdlib slices.Values
	Filter(func(n int) bool { return n%2 == 0 }).
	Map(func(n int) int { return n * n }).
	Collect()
```

`iter` is a full stream library on `iter.Seq`: map/filter/flatMap/peek/distinct/sorted/
limit/skip/until, fold/reduce, group/partition/zip/chunk, min/max/mean/median, any/all/none,
channel and `Seq2` adapters. `slices` and `maps` are the eager equivalents (set operations by
key, dedup, statistics, safe conversions). `types` holds the shared vocabulary — `Option`,
`Result`, `Pair`, `Tuple`, `Ref`, function shapes, numeric casts — and `types/constraints`
the generic constraints.

### Containers, reflection, zero-copy

- `container`: heap (constraint-, comparator- and index-based), doubly linked list, linked
  list, skip list, Redis-style ziplist, queue and ring queue, stack and min-stack, set,
  bitmap (`BitVec`, `Bitmap`, GC stack maps), consistent hash, B-tree, red-black tree, and a
  radix tree with URL parameters.
- `reflect`: Go runtime type internals (`Type`, `Iface`, `Itab`, `Eface`, map iterators),
  pointer/func helpers, `reflect/aop` proxies.
- `unsafe` and `strings`: zero-copy `ToBytes` / `FromBytes`, `Cast` / `CastSlice`,
  `NoEscape`, plus typed string parsers, case conversion and formatting.

### Media, encodings, SDKs

- `media/image`: stitching by overlap, contrast, masks, grayscale;
  `media/image/{color,qrcode,raw,svg}`: color conversion, QR codes, raw BGR frames, SVG
  shapes; `media/video`: MP4 duration and box headers.
- `encoding`: base58/base62, binary packing, streaming Excel export, M3U8 parsing, msgpack,
  wire-level protobuf decoding, and a Gerber (PCB) parser with an SVG processor.
- `sdk`: ffmpeg / libheif / libjxl / mp4box command wrappers (HEIC, JXL, AVIF, AV1, WebP),
  GoCV helpers, chromedp, DingTalk and WeCom robots, Cloudflare DDNS, Node and Go toolchain
  helpers.
- `math`: bit casts, decimals, statistics, random text, and a 2D/3D geometry package (points,
  arcs, polygons, affine matrices, matrix inversion).

### Everything else

`net` (IP discovery and conversion), `net/url`, `net/mail` (SMTP), `net/http` (header
constants, recorder, gzip, upload, file watcher, middleware, debug handlers), `os/fs`
(copy/move/walk/dedup/sync/MD5/parallel search/download), `os/fs/watch`, `os/exec`, `os/win`,
`io` (rate-limited readers/writers), `time` (time types, encodings, tickers), `crypto`
(AES ECB/CBC, MD5, TLS configs), `sync` (pool, atomic helpers, mutex-wrapped containers, ring
queue), `text/encoding` (GBK ↔ UTF-8, pinyin, ASCII), `terminal` (progress bar, ANSI styles
and gradients), `mock` (struct fakes), `runtime` (goroutine id, caller frames, pprof
helpers), `cmp`, `archive/zip`.

## Package map

| Path | Role |
|---|---|
| `.` | tiny generics: `Pointer`, `Nil`, `Zero`, `Match`, `TernaryOperator` |
| **Concurrency & scheduling** | |
| `scheduler` | generic task engine, poller, parallel runner, retries |
| `sync` | pool, atomic helpers, CAS nodes, wait-group state |
| `sync/{heap,list,map,queue,stack}` | mutex-wrapped containers |
| `sync/queue/ringqueue` | bounded ring queue |
| `runtime`, `runtime/pprof` | goroutine id, caller frames, memory/stack dumps, profile files |
| **Data structures** | |
| `container` | container interfaces (`Store`, `Get`, `Set`, `Collector`, …) |
| `container/cache` | LRU / LFU / ARC / simple cache with TTL, loader, singleflight, stats |
| `container/heap`, `heap/cmpfunc`, `heap/idxless` | heaps by constraint, comparator or index |
| `container/list`, `list/linkedlist`, `list/skiplist`, `list/ziplist` | lists |
| `container/queue`, `queue/ringqueue` | queues |
| `container/stack`, `stack/minstack` | stacks |
| `container/set` | generic set |
| `container/bitmap` | `BitVec`, `Bitmap`, GC stack maps |
| `container/consistenthash` | consistent hashing ring |
| `container/tree/{btree,rbtree,radixtree}` | B-tree, red-black tree, URL radix tree |
| `container/node` | shared node types |
| **IDs, encoding, text** | |
| `idgen` | Snowflake, unique and ordered IDs |
| `encoding` | codec interfaces and formats |
| `encoding/json` | JSON with selectable backend (`sonic`, `go_json`) |
| `encoding/{base58,base62,binary}` | short encodings, integer packing |
| `encoding/excel` | streaming Excel export |
| `encoding/gerber`, `gerber/svg` | Gerber parser and SVG processor |
| `encoding/m3u8` | M3U8 playlists |
| `encoding/msgpack`, `encoding/protobuf` | msgpack, wire-level protobuf |
| `strings`, `unsafe` | zero-copy conversions, typed parsers, unsafe views |
| `text/encoding`, `/ascii`, `/pinyin`, `/unicode` | charset detection and conversion, pinyin, unicode helpers |
| `text/template` | shared template registry |
| `structtag`, `kvstruct` | struct tag parsing, tag-driven binding |
| **Collections & types** | |
| `iter`, `slices`, `maps` | streams and generic collection helpers |
| `types`, `types/constraints` | `Option` / `Result` / `Pair` / `Tuple`, function shapes, constraints |
| `types/request`, `types/response` | shared request/response list shapes |
| `cmp` | comparators and key-based equality |
| `math`, `math/{bits,decimal,geom,rand}` | numerics, bit casts, decimals, geometry, random text |
| **Networking & HTTP** | |
| `net` | local/private/external IPs, IPv4 ↔ uint32 |
| `net/url` | query parameters by tag, URL resolution |
| `net/mail` | SMTP mail with a template |
| `net/http` | header/content-type constants, recorder, gzip, upload, file watcher, middleware, debug handlers |
| `net/http/client`, `/http3`, `/m3u8`, `/m3u8/refresh` | fluent client, HTTP/3, M3U8 downloaders |
| `net/http/openapi` | OpenAPI 3 generation and Redoc |
| `net/http/safedial` | outbound address gate (SSRF) |
| **Storage** | |
| `database/sql` | list/pagination/sort/filter vocabulary, column types, SQL builders |
| `database/sql/gorm` | paging, reflective conditions, logger, serializers, OTel plugin, generator |
| `database/sql/{mysql,postgres}` | dialect constants, DB-stat collectors |
| `database/redis` | command access log, hash ↔ struct |
| **OS, IO, time, crypto** | |
| `os`, `os/exec`, `os/win`, `os/shm` | process helpers, shell commands, Windows API, Windows shared memory |
| `os/fs`, `os/fs/path`, `os/fs/watch` | file operations, path helpers, fsnotify wrapper |
| `io` | rate-limited reader/writer, `WriterToCloser`, limited writer |
| `time` | time types, encodings, tickers, zero-time helpers |
| `crypto/{aes,md5,tls}` | AES ECB/CBC, MD5, TLS configs |
| `archive/zip` | directory compression |
| **Reflection** | |
| `reflect`, `reflect/aop` | runtime type internals, value helpers, proxies |
| **Media & SDKs** | |
| `media/image`, `/color`, `/qrcode`, `/raw`, `/svg` | image stitching and analysis, colors, QR codes, raw frames, SVG |
| `media/video` | MP4 duration and boxes |
| `sdk/{ffmpeg,libheif,libjxl,mp4box,gocv,chromedp}` | media toolchains and browser automation |
| `sdk/{dingtalk,qyweixin,cloudflare,node,go}` | chat robots, DDNS, toolchain helpers |
| **Terminal, mocks, tools** | |
| `terminal`, `terminal/style` | progress bar, ANSI colors and gradients |
| `mock` | struct fakes from tags |
| `tools/{ddns,gerber,goat,proxy,x509}` | standalone commands: DDNS, Gerber analysis, C→Go assembly translator, CORS reverse proxy, self-signed certificates |

Import subpackages explicitly, e.g. `github.com/hopeio/gox/scheduler`.

## Requirements and build notes

- Go 1.27 or newer.
- `sdk/gocv` needs OpenCV through cgo (`pkg-config opencv4`); `sdk/ffmpeg`, `sdk/libheif`,
  `sdk/libjxl` and `sdk/mp4box` shell out to those binaries; `sdk/chromedp` needs a Chrome
  or Chromium. The rest of the module is pure Go.
- `os/win` and `os/shm` are Windows-only.

## License

[MIT](LICENSE). Parts derived from other projects keep their own terms: `LICENSE-Apache`
(Apache-2.0), `container/cache/LICENSE` (MIT, gcache), `encoding/m3u8/LICENSE`,
`net/http/openapi/License` (MIT) and `tools/goat/LICENSE` (Apache-2.0) — check the subtree
file when you redistribute it.
