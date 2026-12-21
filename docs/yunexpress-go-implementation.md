# 云途开放平台 Go SDK 实施文档（评审稿）

- 日期：2026-12-21
- 目标仓库：`yunexpress-go`
- 状态：待评审；评审通过后按本文档实施，本文档不包含实现代码。
- 调研来源：
  - 调用接口详解：`https://open.yunexpress.cn/openApi/doc?type=article&mid=1651108581694787586&pid=1651110094496354305&id=1651110652296843265`
  - 签名算法：`https://open.yunexpress.cn/openApi/doc?type=article&mid=1651108581694787586&pid=1651110094496354305&id=1651110700187406338`
  - API 字典：`https://open.yunexpress.cn/openApi/doc?type=dict&category=36&classify=16`
  - 另抓取了 OAuth2.0 认证、公共错误码、公共参数、Java/PHP/Python/.NET 示例、订阅说明、全部 68 个接口详情以及官方 Java SDK 1.0.0 字节码。

---

## 1. 结论摘要

为云途开放平台实现一个**零第三方依赖**的 Go SDK，包名 `yunexpress`，模块路径建议为 `github.com/luozhouyang/yunexpress-go`。

核心设计：

1. **底层能力手写**：配置、环境切换、OAuth2.0 token 获取与缓存、HMAC-SHA256 签名、HTTP 传输、错误映射、并发刷新、文件上传。
2. **业务接口代码生成**：将官网 68 个接口的 JSON Schema 固化为仓库内的规范快照 `internal/spec/catalog.json`，用 `cmd/yunexpress-gen` 生成全部请求/响应强类型与服务方法，保证 68 个接口全部覆盖且可重复生成。
3. **分组服务 API**：`client.Direct.CreatePackage(...)`、`client.Tracking.GetTrack(...)`、`client.Basic.ListCountries(...)` 等，兼顾可读性与可发现性。
4. **安全的默认行为**：默认校验 TLS（不复制官方 Java SDK 的跳过证书校验做法）；仅对“token 失效”做一次自动刷新重试；写操作不做网络错误自动重试；错误信息不泄露 AppSecret/token/sign。
5. **真实的沙箱验证**：单元测试用 `httptest` 覆盖鉴权、签名、缓存、错误码；带 `integration` build tag 的测试读取本地被 git 忽略的 `testdata/sandbox.local.json`，在沙箱验证 GET 查询签名、POST 下单、文件上传等关键假设。

范围：v1 覆盖 API 字典中的 68 个 HTTP 接口；**不包含**事件订阅回调的验签/解密（作为可选后续 `webhook` 子包），也不包含 CLI。

---

## 2. 调研结果（以官网当前内容为准）

### 2.1 文档站点的数据来源

官网是 Vue SPA，正文由以下后端接口提供（基址 `https://open.yunexpress.cn/openapi/api/openapi-api`，请求头带 `locale-language: zh-CN`、`businessLineCode: yt`）：

| 用途 | 请求 |
| --- | --- |
| 全部文档/文章树及正文 | `GET /document/commonConfig` |
| API 字典树 | `GET /document/api/dictionary`（可带 `category`、`classify`） |
| 单个 API 详情 | `GET /document/detail?interfaceId={id}` |
| 公共请求参数 | `GET /commonParameter/published` |

这些接口仅用于本次调研与后续刷新快照，**不会成为 SDK 运行时依赖**。

### 2.2 环境与服务地址

| 项目 | 沙箱 | 生产 |
| --- | --- | --- |
| API 网关 | `https://openapi-sbx.yunexpress.cn` | `https://openapi.yunexpress.cn` |
| 文件网关 | `https://openapi-file-sbx.yunexpress.cn` | `https://openapi-file.yunexpress.cn` |

- Token 接口：`POST {API 网关}/openapi/oauth2/token`。
- 68 个接口中 67 个使用 API 网关；仅 `POST /v1/file/upload`（`interfaceType=1`）使用文件网关。

### 2.3 鉴权（OAuth2.0 client_credentials）

请求：

```http
POST {host}/openapi/oauth2/token
Content-Type: application/json

{
  "grantType": "client_credentials",
  "appId": "{appId}",
  "appSecret": "{appSecret}",
  "sourceKey": "{sourceKey}"
}
```

成功响应（字段为驼峰）：

```json
{
  "expiresIn": 7200,
  "accessToken": "..."
}
```

- 业务接口通过请求头 `token: {accessToken}` 传递令牌。
- Token 接口不需要 `token`/`date`/`sign` 头。
- 沙箱与生产的 `appId`/`appSecret` 分开，`sourceKey` 相同（来自控制台“用户信息”）。

### 2.4 请求头与公共参数

所有业务接口的公共头：

| 头 | 必填 | 说明 |
| --- | --- | --- |
| `token` | 是 | OAuth2.0 获取的 accessToken |
| `date` | 是 | 当前毫秒时间戳，13 位；服务端允许 300 秒时钟偏差 |
| `sign` | 是 | 请求签名，Base64 字符串 |
| `Content-Type` | JSON 请求必填 | `application/json;charset=utf-8`；上传为 `multipart/form-data; boundary=...` |
| `Accept-Language` | 否 | `zh-CN`、`en-US`、`zh-HK`；影响错误消息与部分基础数据（如国家中文名） |

### 2.5 签名算法（文档 + 官方 Java SDK 1.0.0 交叉确认）

1. 组成有序键值对，按字段名升序排列后以 `&` 连接：
   - 无请求体（或无 body 的 GET）：`date={date}&method={method}&uri={uri}`
   - 有请求体：`body={rawBody}&date={date}&method={method}&uri={uri}`
2. 计算 `Base64(HMAC-SHA256(key = appSecret, message = 上述内容))`，UTF-8 编码，标准 Base64。
3. 官方 Java SDK 实际发送路径（`ZtHttpUtil`）使用**调用方传入的原始 body 字符串**参与签名，而不是重新序列化后的 JSON；因此 SDK 必须保证“参与签名的 body 字节”与“实际发送的 body 字节”完全一致。
4. 官方文档与 demo 中 HTTP 头名均为小写 `token`、`date`、`sign`，Go 的 `http.Header` 会规范化键名但线上传输大小写不敏感；请求头值需保持原样。

### 2.6 全部接口统计

共 **68** 个接口、7 个一级分类：

| 服务分组（Go） | 官网分类 | 接口数 | 说明 |
| --- | --- | ---: | --- |
| `Direct` | 直发服务 | 11 | 下单、改重、撤单、拦截、面单/发货证明/签收证明、详情、发件人、末端派送商 |
| `Issue` | 异常订单 | 15 | 异常工单处理与查询 |
| `File` | 异常订单 / 文件上传 | 1 | `POST /v1/file/upload`，multipart，文件网关 |
| `Tracking` | 轨迹服务 | 8 | 轨迹查询、按运单/按产品订阅与读取 |
| `Fee` | 费用服务 | 3 | 运费试算、扣费详情、账单明细 |
| `Basic` | 基础服务 | 8 | 国家、物流产品、IOSS/VAT、CPSC、报关批次 |
| `B2B` | B2B 大货服务 | 12 | B2B 下单/修改/标签/查询/基础信息/试算 |
| `Return` | 退件服务 | 10 | 退件订单、转运、标签、产品/仓库/寄送方式 |

按 HTTP 方法：POST 39 个（38 个 JSON + 1 个 multipart），GET 29 个（24 个带 query，5 个无参数）。
完整清单见附录 A。

### 2.7 文档数据中的不一致与脏数据（实现必须兼容）

| 现象 | 例子 | SDK 处理策略 |
| --- | --- | --- |
| query 参数名带前导空格 | `GET /v1/basic-data/products/getlist`、`GET /v1/basic-data/b2b/products/getlist` 的 `" country_code"` | 快照规范化与生成代码统一 `TrimSpace`，JSON tag 使用 `country_code` |
| 响应字段名带前导空格 | 轨迹查询部分字段 `" label_code"`、`" label_name"` | 生成器 TrimSpace 字段名与 JSON tag |
| 路径拼写固定保留 | `/v1/precondition-service/ioss/diable` | 不改写路径，按官网原样调用 |
| 响应信封不统一 | 52 个有 `code,msg,result,success,t`；6 个缺 `success`；3 个只有 `result,success,t`；1 个写成 `masg`；3 个用 `detail` | 使用统一嵌入 `Envelope` + 每接口 `Result` 字段；解码宽松处理字符串/数字 |
| `t` 类型不统一 | 有的 string，有的 integer/number | 自定义 `Timestamp` 同时解析字符串或数字 |
| `code` 类型与成功值不统一 | 成功值出现 `"00000000"`、`"0"`、`"200"`；个别示例为 `4100001` 但 `success=true` | 优先信任 `success` 布尔；详见 9 节错误判定 |
| query 缺少 `type` | 43 个 query 参数中 21 个没有 type | 缺省按 string 生成；有 `number` 的生成数值字段并以稳定格式编码 |
| `waybill_numbers` 描述与示例冲突 | GET 描述“以英文逗号隔开”，示例却写 JSON 数组字符串 | 按描述生成 `string`，文档注释写明逗号分隔；沙箱验证 |
| 文件上传缺少字段 Schema | `reqBody = {"fieldName":"root","properties":{}}` | 根据官网调试页实现确定 multipart 字段名为 `file` |
| 本地化/示例脏数据 | `reqQuery` 中 required 是字符串 `"1"`/`"0"`；部分 GET 接口 `reqBodyType` 标为 json 但实际无 body | 规范化时将 required 转 bool；GET 只发送 query；POST JSON 才发送 body |

---

## 3. 目标与非目标

### 3.1 目标

- 云途开放平台 68 个接口 100% 有类型化 Go 方法，请求/响应字段有不丢失的 JSON tag 与文档注释。
- OAuth token 自动获取、内存缓存、过期前提前刷新、并发去重、401 token 失效自动重取并重放一次。
- 签名严格按官方算法实现且易于用测试向量验证；关键签名取值（尤其 GET query 是否入签）由沙箱测试确认。
- 支持调用方注入 `context.Context`、自定义 `*http.Client`、超时、`Accept-Language`、自定义网关地址（测试/代理）。
- 错误可编程判断（HTTP 状态、业务 code、网关错误码、request_id），并保留必要原文但脱敏。
- 零第三方依赖（仅 Go 标准库）；生成代码可重复、可校验。
- 测试完备：无网络单元测试 + 可选沙箱集成测试。

### 3.2 非目标（v1 不做）

- 不实现事件订阅回调服务端（`X-Openapi-Request-Timestamp` / `X-Openapi-Signature` 校验、AES 解密、ACK 应答）；文档中保留出处，后续可作为独立 `webhook` 包。
- 不实现 CLI、Mock 服务、自动重试队列、本地 token 持久化。
- 不封装业务侧幂等/状态机；不替调用方生成或校验订单合法性（除必要的参数与 JSON 序列化）。
- 不做自动下载/解析面单 PDF；接口返回 JSON（URL 或 label 字符串），按响应模型返回。

---

## 4. 需要评审确认的决策（默认推荐项）

| # | 决策点 | 推荐方案 | 备选 |
| --- | --- | --- | --- |
| 1 | 模块路径与包名 | module `github.com/luozhouyang/yunexpress-go`，package `yunexpress` | 其他仓库路径 |
| 2 | 接口覆盖方式 | 68 个接口全部由规范快照生成强类型 | 只手写核心接口 + 泛化调用 |
| 3 | API 风格 | 分组服务：`client.Direct.CreatePackage`；另提供底层原始调用兜底 | 全部平铺在 `Client` 上 |
| 4 | Go 版本 | `go 1.22`（当前环境 1.27.5 验证），仅用标准库 | 跟随当前 1.27 |
| 5 | 事件回调 | v1 不做，预留独立子包 | v1 一起做 `webhook` 验签/解密 |
| 6 | 沙箱配置 | 集成测试读取 `testdata/sandbox.local.json`（git 忽略），支持同名环境变量覆盖 | 只支持环境变量 |
| 7 | 错误返回 | 非 2xx 或业务失败统一返回 `*APIError`；同时保留 typed `Response` 的 `Envelope` | 返回响应结构 + bool 不返回 error |

如无异议按推荐方案执行；第 1、6 项请确认。

---

## 5. 架构与文件结构

```
yunexpress-go/
├── go.mod                          # module github.com/luozhouyang/yunexpress-go, go 1.22
├── README.md                       # 安装、配置、示例、沙箱测试说明
├── config.go                       # Config、Environment、ConfigFromEnv、校验
├── client.go                       # Client、New、分组服务初始化、原始调用 Do
├── auth.go                         # token 请求、缓存、singleflight 刷新、失效
├── sign.go                         # 签名内容构造、HMAC-SHA256 + Base64
├── transport.go                    # 组装请求、headers、JSON/GET/multipart 发送、响应读取
├── errors.go                       # APIError、AuthError、DecodeError、解析与脱敏
├── types.go                        # Timestamp、FlexString、Envelope、公共类型
├── service_direct_gen.go           # 生成的 Direct 服务方法与元数据
├── models_direct_gen.go            # 生成的 Direct 请求/响应模型
├── service_issue_gen.go / models_issue_gen.go
├── service_tracking_gen.go / models_tracking_gen.go
├── service_fee_gen.go   / models_fee_gen.go
├── service_basic_gen.go / models_basic_gen.go
├── service_b2b_gen.go   / models_b2b_gen.go
├── service_return_gen.go/ models_return_gen.go
├── service_file_gen.go  / models_file_gen.go
├── internal/spec/
│   ├── catalog.json                # 抓取并规范化后的 68 个接口契约快照
│   └── catalog_test.go             # 快照完整性、示例可解析性测试
├── cmd/yunexpress-gen/
│   └── main.go                     # 从 catalog.json 生成 service_*/models_* 代码
├── testdata/
│   └── sandbox.example.json        # 占位示例（真实配置 sandbox.local.json 被忽略）
├── docs/
│   ├── yunexpress-go-implementation.md  # 本文档
│   └── API_CATALOG.md              # 生成的全部接口清单（含文档链接/权限点/错误码数量）
├── integration_test.go             # //go:build integration 沙箱契约测试
├── *_test.go                       # 各核心模块单元测试
└── .gitignore                      # 忽略 testdata/sandbox.local.json、临时文件等
```

依赖方向：`service_*_gen.go` → `client.go/transport.go` → `auth.go/sign.go/errors.go/types.go`。生成代码不依赖生成器；`cmd/yunexpress-gen` 只依赖标准库与 `internal/spec`。

---

## 6. 公共 API 设计

### 6.1 配置与客户端创建

```go
package yunexpress

type Environment string

const (
    EnvSandbox    Environment = "sandbox"
    EnvProduction Environment = "production"
)

type Config struct {
    Environment      Environment   // 必填：sandbox 或 production
    AppID            string        // 必填
    AppSecret        string        // 必填
    SourceKey        string        // 必填
    BaseURL          string        // 可选；默认按 Environment 取 API 网关，测试/代理可覆盖
    FileBaseURL      string        // 可选；默认按 Environment 取文件网关
    HTTPClient       *http.Client  // 可选；默认新客户端，Timeout 使用下方值
    Timeout          time.Duration // 可选；默认 30s
    AcceptLanguage   string        // 可选：zh-CN / en-US / zh-HK
    TokenRefreshSkew time.Duration // 可选；默认 60s，token 提前刷新
}

func New(cfg Config) (*Client, error)
func ConfigFromEnv() (Config, error) // YUNEXPRESS_ENV / YUNEXPRESS_APP_ID / YUNEXPRESS_APP_SECRET / YUNEXPRESS_SOURCE_KEY，可选 YUNEXPRESS_BASE_URL / YUNEXPRESS_FILE_BASE_URL / YUNEXPRESS_ACCEPT_LANGUAGE
```

- 校验：Environment 合法、AppID/AppSecret/SourceKey 非空；非本机地址必须 HTTPS（防止明文传输密钥）。
- `Config.String()`/`GoString()` 对 AppSecret 脱敏；错误信息不回显请求头与密钥。
- `Client` 并发安全，进程内复用；持有 token 缓存与 HTTP 客户端。

### 6.2 Client 与分组服务

```go
type Client struct {
    Direct   *DirectService
    Issue    *IssueService
    File     *FileService
    Tracking *TrackingService
    Fee      *FeeService
    Basic    *BasicService
    B2B      *B2BService
    Return   *ReturnService
    // 内部字段：config、httpClient、tokenCache、clock 等
}

func (c *Client) CloseIdleConnections() // 透传 http.Client，可选
func (c *Client) Do(ctx context.Context, req RawRequest) (*RawResponse, error) // 原始调用兜底
```

使用示例（目标形态）：

```go
client, err := yunexpress.New(yunexpress.Config{
    Environment:    yunexpress.EnvSandbox,
    AppID:          os.Getenv("YUNEXPRESS_APP_ID"),
    AppSecret:      os.Getenv("YUNEXPRESS_APP_SECRET"),
    SourceKey:      os.Getenv("YUNEXPRESS_SOURCE_KEY"),
    AcceptLanguage: "zh-CN",
})
if err != nil { return err }

countries, err := client.Basic.ListCountries(ctx)
price, err := client.Fee.TrialPrice(ctx, &yunexpress.TrialPriceRequest{
    CountryCode: yunexpress.Ptr("US"),
    Weight:      yunexpress.Ptr(1.2),
})
order, err := client.Direct.CreatePackage(ctx, &yunexpress.CreatePackageRequest{
    ProductCode:         yunexpress.Ptr("S1002"),
    CustomerOrderNumber: yunexpress.Ptr("ORDER-20261221-001"),
    Receiver:            &yunexpress.CreatePackageRequestReceiver{ /* ... */ },
    // ...
})
var apiErr *yunexpress.APIError
if errors.As(err, &apiErr) {
    log.Printf("yunexpress code=%s requestId=%s msg=%s", apiErr.Code, apiErr.RequestID, apiErr.Message)
}
```

### 6.3 生成的服务方法形态

每个接口一个方法，统一签名：

```go
func (s *DirectService) CreatePackage(ctx context.Context, req *CreatePackageRequest) (*CreatePackageResponse, error)

func (s *BasicService) ListCountries(ctx context.Context, opts ...CallOption) (*ListCountriesResponse, error)
```

- 有请求参数（query 或 body/form）的方法接收 `*XxxRequest`；所有可选 query 的接口也允许传 `nil` 表示不传任何参数。无参数接口只接收 `ctx, opts...`。
- `CallOption` 支持按次覆盖 `Accept-Language`（v1 保持最小：`WithAcceptLanguage(lang)`）。
- 生成方法体内只做：组装 query（必要时）、调用内部 `c.doJSON(ctx, meta, req, opts...)`，返回 typed response。
- 提供泛型辅助 `func Ptr[T any](v T) *T`。

响应模型统一嵌入 `Envelope`：

```go
type Envelope struct {
    T         Timestamp  `json:"t"`
    Success   *bool      `json:"success,omitempty"`
    Code      FlexString `json:"code,omitempty"`
    Message   string     `json:"msg,omitempty"`
    RequestID string     `json:"request_id,omitempty"`
    Detail    any        `json:"detail,omitempty"`
}

type CreatePackageResponse struct {
    Envelope
    Result *CreatePackageResult `json:"result,omitempty"`
}
```

- `Envelope` 字段统一，即使文档某接口未声明 `success` 或 `code`，调用方也可安全读取。
- 接口特定的 `result` 按 Schema 生成：object → `*XxxResult`；array → `[]XxxResultItem`；string → `*string`；无 result → 不生成该字段。少数接口以顶层 `detail` 返回业务数据时同样生成强类型 `Detail` 字段（覆盖嵌入的 `Envelope.Detail`）；其他非 Envelope 顶层字段（如 `B2B.GetOrderInfo` 的 `sender`）也会生成字段，避免数据丢失。
- 需要原始响应 JSON 时通过 `Do` 返回的 `RawResponse` 获取，不放进每个生成模型。

### 6.4 类型与命名约定

- 基础类型映射：`string→string`，`integer→int64`，`number→float64`，`boolean→bool`；未声明类型或 object 无 properties → `any`（空数组项按 `any`）；`nullable` 或非 required → 指针。官网同一字段在 Schema 与示例中数字/字符串不一致时，快照用 `x-go-type` 标记生成 `FlexString`、`FlexInt64`、`FlexFloat64`、`FlexBool`（均可双向兼容解析并输出规范 JSON 类型）。
- 请求字段：标量/对象字段使用指针 + `omitempty`，避免“零值是否发送”的二义性（部分接口空字符串有“自动生成”语义，必须显式传 `Ptr("")` 才会发送）。数值/布尔同理，`nil` 时序列化省略；数组字段使用 `[]T`（nil 省略）；无约束对象/`any` 直接使用 `any`。
- 响应字段：依据 Schema 是否 required/nullable 决定是否指针；未声明 required 的一律指针，保证缺失/null 不 panic。
- 嵌套类型命名：`{Method}Request`、`{Method}Request{FieldPath}`、`{Method}Result`、`{Method}Result{FieldPath}`；字段路径按 CamelCase 拼接（如 `CreatePackageRequestReceiver`、`CreatePackageRequestPackagesItem`、`GetTrackResultTrackInfoTrackEventsItem`）。不做跨接口类型合并，避免错误耦合。**跨服务方法重名处理**：为避免同一包内类型名冲突，若某方法名在多个服务中出现，按 catalog 服务顺序保留第一个无前缀名称，其余加服务前缀（实际生成结果：`CancelOrderRequest` / `B2BCancelOrderRequest` / `ReturnCancelOrderRequest`，`TrialPriceRequest` / `B2BTrialPriceRequest`，`ListProductsRequest` / `BasicListProductsResponse` / `B2BListProductsRequest` 等）；`File.Upload` 的请求类型为手写 `UploadRequest`。
- Go 名称处理：snake_case 转大驼峰；常见缩写大写（`ID`、`URL`、`IOSS`、`VAT`、`CPSC`、`B2B`、`POD`、`SKU`、`HS`、`EORI`）；前导/尾随空格先 TrimSpace；若转换后字段重名，追加语义后缀并保持 JSON tag 原样；非法标识符加 `Field` 前缀。
- 枚举：字段保留 string/int64 基础类型，枚举约束与备注写入字段注释；v1 不生成枚举常量（降低生成器复杂度与命名冲突风险，后续可按需补充）。
- 每个生成字段的 doc comment 保留官网中文描述、约束/枚举备注与文档 ID；每个方法注释包含 API 名称、说明、方法+路径、文档链接。

---

## 7. 鉴权与签名实现规范

### 7.1 Token 获取与缓存

- 令牌获取函数：向 `{baseURL}/openapi/oauth2/token` 发 POST JSON，请求体字段使用驼峰 `grantType/appId/appSecret/sourceKey`（与官网文档一致，不用下划线）。
- 解析响应：`accessToken` 必须非空；`expiresIn` 单位秒；按 `now + expiresIn - skew` 计算过期时间（默认 skew 60s；若 `expiresIn <= skew` 取 `expiresIn/2` 作为提前量，至少 0）。`expiresIn` 缺失或 ≤0 时返回 `AuthError`（沙箱确认是否实际会缺失；如会缺失再降级为 300s）。
- 缓存：进程内内存缓存；`sync.Mutex` + 单飞（in-flight channel）。并发请求仅触发一次 token HTTP 请求，等待者感知自己的 `ctx.Done()`。
- 失效：仅当响应为 401 且匹配 token 失效码 `0200401002`（或扩展确认的 token 失效错误）时，比较当前缓存是否仍等于本次使用的 token，然后失效并重新获取，**最多重放一次**；第二次失败直接返回错误，避免死循环。签名错误（`0200401102`）不重试，提示检查时钟/签名。
- token 请求同样受 `ctx`、HTTP 客户端超时约束；token 错误体尽量解析 `code/message` 返回 `AuthError`。

### 7.2 签名实现

公开可测试的纯函数：

```go
// Sign 返回 Base64(HMAC-SHA256(appSecret, content))。
// requestTarget 默认为线上实际发送的 path[?rawQuery]，body 为实际发送的字节。
func Sign(appSecret string, dateMs int64, method, requestTarget string, body []byte) string
func SignContent(dateMs int64, method, requestTarget string, body []byte) string
```

规则：

- 用结构化键值列表 + 按键名显式排序（`body`、`date`、`method`、`uri`），不要依赖 map 遍历顺序。
- `body` 仅在 `len(body) > 0` 时加入；空 body 不生成 `body=`。
- 值按原始字符串直接拼接，不做 URL 再编码；GET 的 raw query 使用最终发送到线上的编码结果。
- 必须使用同一份 `[]byte` 生成签名并写入请求体（`http.NewRequestWithContext` + `bytes.NewReader(bodyBytes)`），杜绝两次序列化差异。
- `date` 为 13 位毫秒时间戳（`now.UnixMilli()`）。
- 每次请求（包括 401 重放）重新取 `date`、`token`、`sign`。

### 7.3 GET query 是否入签（关键沙箱验证项）

官网资料存在矛盾：

- 签名文档：加签字段为“请求时间戳、请求方式、请求地址、请求体”，`uri` 示例为 `/api/test`；
- 官方 Java SDK `ZtHttpUtil.getApi`：签名时只使用 `URI.getPath()`（不含 query）；
- 官方 Java SDK 工具类 `ZTApiSDKUtil.getRequestUri/getSignatureContent` 与官网调试前端：传入的是带 query 的完整地址（`requestPath = formatPath + reqQueryInput`）。

**实施方案**：默认签名 `path + "?" + rawQuery`（与线上实际 request-target 一致）；将“query 是否参与签名”集中在内部 signer 的可切换构造中（不暴露为稳定公共配置）。在 M1 结束后**第一时间**用沙箱 GET 接口验证（`Fee.TrialPrice` 与 `Basic.ListProducts?country_code=US`）：

- 若含 query 签名通过：固定为默认行为并记录测试向量。
- 若仅 path 签名通过：内部切为 path-only 签名，更新集成测试与文档；`uri` 一律取实际发送的 escaped path。
- 若两者都失败：用官网“签名验证”控制台比对并记录实际 canonical 格式，再修正测试向量。

POST 使用实际发送的 JSON 字节；GET 不发送 body。表单上传的 multipart body 是否参与签名同样按沙箱结果确定（见 8.1）。

### 7.4 请求发送流程

```
调用 typed method
  → 组装 query（url.Values / 有序编码）
  → 序列化 JSON（若有 body；一次性 []byte）
  → ensureToken（缓存/单飞获取）
  → 生成 headers：token / date / sign / Content-Type / Accept-Language
  → 发送 HTTP 请求（context + 自定义 http.Client）
  → 读取响应（上限保护，如 32MiB）
  → HTTP 状态/信封/JSON 解码
  → 返回 typed response 或错误
```

- 请求 query 编码：使用 Go `url.Values.Encode()`（键排序、标准转义）；签名里的 query 必须与实际发送的完全一致。对数字类型使用 `strconv.FormatFloat(v, 'f', -1, 64)`（或 `strconv.FormatInt`），避免 `1.2` 变成 `1.200000`。
- `Accept-Language`：来自 Config；`WithAcceptLanguage` 按次覆盖；空则不发送。
- 重定向：SDK 默认客户端不跟随重定向（或禁止跨域转发敏感头），3xx 作为非 2xx 错误处理；若调用方传入自定义 `HTTPClient`，尊重其 `CheckRedirect` 设置并在文档说明。
- 重试策略：仅 token 失效 401 自动重放一次；不自动重试 429、超时、5xx、连接错误，避免重复下单；调用方可自行重试。
- 响应大小限制：使用 `io.LimitReader(resp.Body, maxResponseBytes+1)`，超限返回 `ResponseTooLargeError`。
- `date` 使用可注入时钟（内部 `clock` 字段，默认 `time.Now`），便于测试签名时间与过期逻辑。

---

## 8. 特殊接口与边缘情况

### 8.1 文件上传（`File.Upload`）

- 地址：`POST {FileBaseURL}/v1/file/upload`（文件网关）。
- 官方调试页与错误码约束：表单字段名 `file`；≤4MB；允许格式 png/jpg/xlsx/docx（以服务端校验为准，SDK 不做强制阻断，仅透传并可在文档提示）。
- API 设计：

```go
type UploadRequest struct {
    FileName    string
    ContentType string
    Content     []byte // 便于签名与重试；4MB 上限场景足够
}

func (s *FileService) Upload(ctx context.Context, req *UploadRequest, opts ...CallOption) (*UploadResponse, error)
```

- 使用 `mime/multipart` 构造 body，字段名 `file`；`Content-Type` 由 `multipart.Writer.FormDataContentType()` 生成；保留原始 `FileName`。
- **待沙箱确认**：上传请求的签名是否包含 multipart 原始 body（含 boundary），还是按空 body 仅签 path。实现上将 multipart body 构造成 `[]byte`，signer 先按“签名原始 body 字节”发送测试；失败则切换为 `body=nil` 仅签 path，并用集成测试锁定。无论哪种，token/date/sign 头都需携带。
- 上传返回 `result.fileId`，供异常工单“反馈/资料上传”等接口引用。

### 8.2 面单/证明类接口

`Direct.GetOrderLabel`、`GetShippingDoc`、`GetPOD`、`B2B.GetLabel`、`Return.GetLabels` 均返回 JSON（包含 `url` 或 `label_url`），不返回二进制流；SDK 不内置下载。文档注明“文档描述文件为 PDF，但接口响应示例为 URL，按实际 JSON 类型返回”。

### 8.3 GET 多值/逗号参数

- `Tracking.GetSubscribeByOrderData` 的 `waybill_numbers` 按文档描述为英文逗号分隔字符串（最多 50 个）；生成字段为 `WaybillNumbers *string`，示例：
  `yunexpress.Ptr("YT2229521272164446,YT2229521272164447")`。
- 若沙箱证明必须传 JSON 数组字符串或数组编码，则在生成器规范中修正该字段类型并记录集成测试。

### 8.4 通用文件与错误码

- 每个接口的 `relationDetail.errorCodeList` 纳入 `catalog.json`，可由 `docs/API_CATALOG.md` 呈现或后续生成错误码常量；v1 运行时只依赖网关返回的 `code/message`，不内置全量错误码映射。
- 公共网关错误码（`0200401001` 缺少 token、`0200401002` token 无效/过期、`0200401101` 缺少签名、`0200401102` 签名无效/过期、`0200403001` IP 限制、`0200403101` 接口权限限制、`0200429001` 请求过多等）在 README 中列出并给出排查提示。

---

## 9. 错误处理设计

```go
type APIError struct {
    Op         string // 如 "Direct.CreatePackage" 或 POST /path
    HTTPStatus int
    Code       string // 规范化字符串，兼容数字或字符串响应
    Message    string
    RequestID  string
    RawBody    string // 截断（如最多 4KiB），已脱敏
}

type AuthError struct { // token 获取失败
    HTTPStatus int
    Code       string
    Message    string
    RawBody    string
}

type DecodeError struct { Op string; Err error }
type ResponseTooLargeError struct { Limit int64 }
var ErrMissingConfig = errors.New(...)
```

判定顺序：

1. 网络/上下文错误：直接返回（`context.Canceled`/`DeadlineExceeded` 保持可用 `errors.Is` 判断）。
2. HTTP 状态 ≥ 400：解析响应信封（容错），返回 `*APIError`。
3. HTTP 2xx 但 JSON 解码失败：返回 `*DecodeError`（包含状态码与截断后的 body 摘要）。
4. HTTP 2xx 且 `success == false`：返回 `*APIError`，`Code` 取 `code`，`Message` 取 `msg`（若空取 `detail` 的字符串化摘要）。
5. HTTP 2xx 且 `success == nil`：成功码集合 `{"", "0", "200", "00000000"}` 视为成功；其他 `code` 返回 `*APIError`（沙箱确认各接口失败信封后修正集合）。
6. 其他情况：解析成功，返回 typed response（`Success` 保留原始值）。

- `APIError.Error()` 格式稳定且不包含密钥/token/sign，例如：`yunexpress: POST /v1/order/package/create failed (HTTP 200, code 02030001, request_id ...): 接口异常`。
- 提供 `(*APIError).TokenInvalid() bool` 供调用方识别（内部 401 重放已处理）。
- 保证 `resp.Body` 总会关闭；读取错误全部返回。

---

## 10. 代码生成器设计

### 10.1 规范快照 `internal/spec/catalog.json`

- 来源：本次抓取的 `dict_all.json` + 68 个 `document/detail?interfaceId=...` + `commonParameter/published`。
- 内容：抓取时间、文档源地址、每个接口的 `id、category、subCategory、service、goMethod、name、method、path、interfaceType、query[]、requestSchema、responseSchema、requestExample、responseExample、errorCodes[]、updateTime`。
- 规范化在生成入库前完成：query 字段/响应字段 TrimSpace；required 统一 bool；无 type query 补 string；GET 忽略空 reqBody；保留所有原始描述、约束、示例。
- 生成快照为确定性 JSON（接口按服务与字典顺序、键排序），测试校验总数 68、服务分组数量、重复方法名、占位符。

### 10.2 生成器职责

`cmd/yunexpress-gen`：

1. 读取 `internal/spec/catalog.json`（可 `-spec` 指定）并校验结构。
2. 为每个服务生成 `service_{group}_gen.go`：`type XService struct { c *Client }`、方法、`OperationMeta`（method/path/service/name/docURL）与少量测试钩子。
3. 为每个服务生成 `models_{group}_gen.go`：请求/响应/嵌套结构、枚举常量、JSON tag、注释；响应嵌入 `Envelope`。
4. 生成 `docs/API_CATALOG.md`：全部接口表（含分类、方法、路径、Go 方法、文档链接、必填 query/body 字段数、错误码数量）。
5. 输出前用 `go/format` 格式化；文件头注释 `// Code generated by yunexpress-gen; DO NOT EDIT.`。
6. 生成结果可直接编译：方法体内调用内部 `c.do`；不会生成未定义的类型引用。

### 10.3 命名映射与覆盖

- 服务归属：按字典一级分类映射为 `Direct/Issue/Tracking/Fee/Basic/B2B/Return`；文件上传从异常订单切换到 `File`。
- 方法名采用附录 A 的显式映射表；未来新接口若未在映射表，按路径末段自动推导并检测重名（重名则报错，要求人工加映射，避免静默生成错误名称）。
- 新增/变更接口的刷新流程：运行调研抓取工具生成新 `catalog.json` → 跑 `go run ./cmd/yunexpress-gen` → 审阅 diff（特别是新增/重命名类型）→ 跑测试。抓取工具采用仓库内 Go 命令，不引入运行时依赖。

---

## 11. 测试策略

### 11.1 单元测试（无网络，默认 `go test ./...` 必跑）

| 模块 | 覆盖点 |
| --- | --- |
| `sign_test.go` | 固定签名向量：POST 有 body、POST 无 body、GET 带 query、中文/特殊字符 body、键排序；与独立实现比对；body 为空不含 `body=` |
| `auth_test.go` | token 请求 body/headers 正确；缓存命中；过期前 skew 刷新；50 并发只请求一次 token（`httptest` 计数）；等待者 ctx 取消；HTTP 失败/无 accessToken 返回 AuthError；失效逻辑 |
| `transport_test.go` | headers 精确（token/date/sign/Content-Type/Accept-Language）；JSON body 字节与签名一致；GET query 编码（空格、中文、数字最短格式、逗号）；context 取消/超时；响应上限；非 2xx；success=false；success 缺失场景；响应 JSON 畸形；不跟随跨域重定向 |
| `upload_test.go` | multipart 字段名 `file`、文件名、内容、boundary、文件网关 URL、公共头与签名策略；空文件/大文件行为 |
| `errors_test.go` | APIError 文案与 errors.As/Is；脱敏（不含 AppSecret/token/sign）；RawBody 截断；TokenInvalid 识别 |
| `example_decode_test.go` / `api_smoke_test.go` / catalog 测试 | 68 个接口元数据齐全、服务方法不重名；全部生成方法经反射 smoke 调用并校验 method/path/sign；所有有效请求/响应示例 JSON 反序列化到对应生成类型（`Issue.GetIssueOrderDetail` 的顶层数组脏示例在快照中标记 `responseExampleIssue` 并跳过）；关键结构体 JSON tag 正确（含 TrimSpace 后的 `country_code` 与轨迹 `label_code`）；生成器确定性/产物一致性由 `cmd/yunexpress-gen` 测试与 CI diff 校验 |

### 11.2 沙箱集成测试（`//go:build integration`）

配置文件：`testdata/sandbox.local.json`（`.gitignore` 忽略；仓库只提交 `sandbox.example.json`）：

```json
{
  "environment": "sandbox",
  "appId": "你的沙箱 App ID",
  "appSecret": "你的沙箱 App Secret",
  "sourceKey": "你的 SourceKey",
  "acceptLanguage": "zh-CN"
}
```

运行方式：

```bash
go test -tags=integration ./... -run Sandbox -v
```

配置读取优先级：环境变量 `YUNEXPRESS_SANDBOX_CONFIG` 指向的路径 → 默认 `testdata/sandbox.local.json` → 环境变量 `YUNEXPRESS_APP_ID/APP_SECRET/SOURCE_KEY` + `YUNEXPRESS_ENV=sandbox`；都缺失则测试明确 `t.Skip`。

用例与验证目标（按执行顺序）：

1. `Sandbox_ListCountries`：无参 GET，验证 token 获取、公共头、响应信封、`Accept-Language` 中文国家名。
2. `Sandbox_ListProducts`（`country_code=US`）：验证 GET query 编码与 query 是否入签（关键门禁，先于其他用例确认）。
3. `Sandbox_TrialPrice`：数值 query 编码（`weight=1.2` 等）与返回数组解析。
4. `Sandbox_CreatePackage_GetOrderInfo_Cancel`：下单（唯一 `customer_order_number` + 沙箱可用产品码）→ 查询详情 → 撤单/拦截清理；验证 POST 原始 body 签名、业务信封与 waybill 字段解析。
5. `Sandbox_GetOrderLabel`：校验 URL 型标签响应解析（不下载）。
6. `Sandbox_UploadFile`（可单独 `-run Upload`）：上传小型测试 PNG 到文件网关，验证 multipart 字段与 multipart 签名假设，返回 `fileId`。

- 若沙箱应用缺少某接口权限（403 `0200403101`），测试失败信息打印接口名与权限排查提示，不静默吞错；可用 `YUNEXPRESS_SANDBOX_SKIP` 指定逗号分隔用例名跳过无权限接口。
- 集成测试不写入任何真实生产地址；若检测到 `environment != sandbox` 直接拒绝运行。
- 时间戳测试：服务端返回 300s 时钟偏差错误时在 README 提示同步系统时间。

### 11.3 CI / 质量门禁

- `gofmt -l .` 无输出；`go vet ./...` 通过；`go test ./...` 通过。
- 生成一致性：重新运行生成器到临时目录，与仓库中生成文件比对无差异。
- 无第三方依赖（`go.mod` 无 require）。
- 覆盖率目标：核心包（sign/auth/transport/errors）≥ 85%；生成模型通过示例解析测试。

---

## 12. 实施步骤与里程碑

### M0 评审确认（本轮）
- 输出本文档；确认第 4 节 7 项决策。
- 产出物：已评审的实施文档。

### M1 项目骨架与核心传输层
- 创建 `go.mod`（`go 1.22`）、`.gitignore`、`README.md` 骨架。
- 实现 `config.go`、`sign.go`、`auth.go`、`transport.go`、`errors.go`、`types.go`、`client.go`（先不含业务方法）。
- 编写 11.1 中核心单元测试并通过。
- **提前沙箱验证**：用临时测试/小型命令验证 token、GET（含 query）签名、POST 签名与错误信封，锁定 7.3 的签名格式；如需要可向用户索取沙箱配置（`testdata/sandbox.local.json`）。
- 验收：`go test ./...` 通过；沙箱 GET + POST 最小调用成功。

### M2 规范快照与生成器
- 由本次调研结果生成 `internal/spec/catalog.json`（68 个接口规范化的 schema、示例、错误码）。
- 实现 `cmd/yunexpress-gen` 与快照/生成一致性测试。
- 先对 `Basic`、`Fee`、`Direct` 生成并编译通过。
- 验收：生成器可确定性输出；示例解析测试通过；无重名/悬空类型。

### M3 全量生成与文档
- 生成全部 8 个服务 `service_*_gen.go`/`models_*_gen.go` 与 `docs/API_CATALOG.md`。
- 补全 README：安装、配置、环境切换、每个分组的调用示例、错误处理、token/签名说明、常见错误码、沙箱测试说明。
- 实现 `File.Upload` 与集成测试用 `Do` 兜底。
- 验收：`go build ./...`、`go vet ./...`、`go test ./...` 通过；68 个方法全部存在且有元数据测试。

### M4 沙箱联调与兼容性修正
- 运行 `go test -tags=integration ./... -run Sandbox -v`，验证 11.2 全部用例。
- 根据结果修正：GET/query 签名、multipart 签名、错误信封成功码集合、查询参数格式；同步更新单元测试向量与文档“沙箱验证记录”。
- 验收：集成测试在沙箱通过（或用户明确跳过无权限接口并记录原因）；无待定实现假设。

### M5 收尾
- 跑全套质量门禁（格式化、vet、单测、生成 diff、集成测试）。
- 最终自检：68 接口覆盖、密钥不泄露、无第三方依赖、文档与代码一致。
- 交付评审总结与后续可选事项（webhook 子包、更多错误码常量）。

工作量粗估（不含等待沙箱权限）：M1 0.5–1 天，M2 1 天，M3 0.5–1 天，M4 0.5–1 天，M5 0.5 天；总计约 3–4 个工作日。

---

## 13. 风险与应对

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| GET query 是否入签的资料矛盾 | 所有带 query 的 GET 失败（29 个接口中的 24 个） | M1 立即沙箱验证；signer 集中处理；集成测试门禁 |
| multipart 上传签名方式未知 | 仅文件上传接口失败 | 构造完整 body 字节，先试原始 body 签名，再按沙箱结果切换空 body；集成测试 |
| 业务错误信封/成功码不统一 | 成功误判为错误或错误漏判 | 优先信任 `success`；缺失时兼容成功码集合；用沙箱错误场景校验（无效单号/缺 token 等） |
| 文档 Schema 脏数据（前导空格、缺 type、示例冲突） | 字段名/序列化错误 | 快照规范化规则 + 回归测试固定 `country_code`、`label_code`、`waybill_numbers` 等样本 |
| 沙箱权限不足或接口限流 | 集成测试受阻 | 测试前查询控制台权限；支持按用例跳过；不把无权限误判为 SDK 问题 |
| 系统时钟偏差 >300s | 签名过期 0200401102 | README 提示 NTP 同步；错误信息给出排查提示；不做盲目重试 |
| 密钥泄露 | 安全事故 | `sandbox.local.json` gitignore；Config 脱敏；日志/错误不输出 secret/token/sign；默认校验证书与 HTTPS |
| 官网文档持续更新 | 快照过期 | catalog 记录 updateTime 与抓取日期；生成器可重复刷新；变更以 diff 审阅 |

---

## 14. 附录 A：全部 68 个接口清单（Go 服务方法映射）

说明：`File.Upload` 为从“异常订单/文件上传”独立出的文件网关服务；其余服务归属对应官网一级分类。

| 服务 | 官网子分类 | 方法 | 路径 | 官网接口名 | Go 方法 |
| --- | --- | --- | --- | --- | --- |
| Direct | 订单创建 | POST | `/v1/order/package/create` | 单票寄件 | `Direct.CreatePackage` |
| Direct | 订单创建 | POST | `/v1/pickup/get` | 查询自提点列表 | `Direct.GetPickupPoints` |
| Direct | 订单修改 | POST | `/v1/order/weight/modify` | 修改运单预报重量 | `Direct.ModifyOrderWeight` |
| Direct | 订单修改 | POST | `/v1/order/cancel` | 撤销运单 | `Direct.CancelOrder` |
| Direct | 订单修改 | POST | `/v1/order/hold` | 拦截运单 | `Direct.HoldOrder` |
| Direct | 面单打印 | GET | `/v1/order/label/get` | 获取运单标签 | `Direct.GetOrderLabel` |
| Direct | 面单打印 | GET | `/v1/order/shipping-docs/get` | 获取发货证明 | `Direct.GetShippingDoc` |
| Direct | 面单打印 | GET | `/v1/order/pod/get` | 获取签收证明 | `Direct.GetPOD` |
| Direct | 订单查询 | GET | `/v1/order/info/get` | 查询运单详情 | `Direct.GetOrderInfo` |
| Direct | 订单查询 | GET | `/v1/order/sender/get` | 查询发件人 | `Direct.GetSender` |
| Direct | 订单查询 | POST | `/v1/order/last-mile/get` | 查询运单末端派送商 | `Direct.GetLastMile` |
| Issue | 异常处理 | POST | `/v1/issue/release` | 放行 | `Issue.Release` |
| Issue | 异常处理 | POST | `/v1/issue/handle` | 指定指令通用接口 | `Issue.Handle` |
| Issue | 异常处理 | POST | `/v1/issue/read` | 标记已读 | `Issue.MarkRead` |
| Issue | 异常处理 | POST | `/v1/issue/feedback` | 申报申诉、资料上传 | `Issue.Feedback` |
| Issue | 异常处理 | POST | `/v1/issue/warehouse-process` | 增值服务 | `Issue.WarehouseProcess` |
| Issue | 异常处理 | POST | `/v1/issue/change-waybill-number` | 换单 | `Issue.ChangeWaybillNumber` |
| Issue | 异常处理 | POST | `/v1/issue/return-supply` | 退回补充 | `Issue.ReturnSupply` |
| Issue | 异常处理 | POST | `/v1/issue/re-forecast` | 重新预报 | `Issue.ReForecast` |
| Issue | 异常处理 | POST | `/v1/issue/retry-delivery` | 重派 | `Issue.RetryDelivery` |
| Issue | 异常处理 | POST | `/v1/issue/select-solution` | 选择方案 | `Issue.SelectSolution` |
| Issue | 异常处理 | POST | `/v1/issue/customer-feedback` | 客户反馈 | `Issue.CustomerFeedback` |
| Issue | 异常处理 | POST | `/v1/issue/modify-declaration-info` | 修改申报信息 | `Issue.ModifyDeclarationInfo` |
| Issue | 服务查询 | GET | `/v1/issue/get-receive-address` | 查询客户揽收地址 | `Issue.GetReceiveAddress` |
| Issue | 服务查询 | GET | `/v1/issue/get-options` | 查询质控异常工单的可选方案 | `Issue.GetOptions` |
| Issue | 服务查询 | GET | `/v1/issue/get-order-detail` | 查询工单详情 | `Issue.GetIssueOrderDetail` |
| File | 文件上传 | POST | `/v1/file/upload` | 文件上传 | `File.Upload` |
| Tracking | 轨迹查询 | GET | `/v1/track-service/info/get` | 查询运单轨迹 | `Tracking.GetTrack` |
| Tracking | 轨迹查询 | GET | `/v1/track-service/getAllForOPenApi` | 查询运单轨迹（查询全程轨迹） | `Tracking.GetAllTrack` |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/subscribe-by-order` | 按运单号订阅轨迹 | `Tracking.SubscribeByOrder` |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/unsubscribe-by-order` | 按运单号取消轨迹订阅 | `Tracking.UnsubscribeByOrder` |
| Tracking | 轨迹订阅 | GET | `/v1/track-service/subscribe-by-order/get` | 获取按运单号轨迹订阅的数据 | `Tracking.GetSubscribeByOrderData` |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/subscribe-by-shipping` | 按物流产品订阅轨迹 | `Tracking.SubscribeByShipping` |
| Tracking | 轨迹订阅 | POST | `/v1/track-service/unsubscribe-by-shipping` | 按物流产品取消轨迹订阅 | `Tracking.UnsubscribeByShipping` |
| Tracking | 轨迹订阅 | GET | `/v1/track-service/subscribe-by-shipping/get` | 获取物流产品订阅轨迹的数据 | `Tracking.GetSubscribeByShippingData` |
| Fee | 运费试算 | GET | `/v1/price-trial/get` | 试算物流运费 | `Fee.TrialPrice` |
| Fee | 运费查询 | GET | `/v1/order/fee-details/get` | 获取运单扣费详情 | `Fee.GetFeeDetails` |
| Fee | 账单查询 | GET | `/v1/bill/details/list` | 获取账单明细列表 | `Fee.ListBillDetails` |
| Basic | 停用IOSS号 | POST | `/v1/precondition-service/ioss/diable` | 停用IOSS号 | `Basic.DisableIOSS` |
| Basic | CPSC电子申报 | POST | `/v1/cpsc/efiling` | 美国CPSC电子申报 | `Basic.CPSCEFiling` |
| Basic | 报关资料 | POST | `/v1/batch/cancel` | 作废报关批次 | `Basic.CancelDeclarationBatch` |
| Basic | 报关资料 | POST | `/v1/batch/upload` | 上传报关资料 | `Basic.UploadDeclarationBatch` |
| Basic | 基础信息 | GET | `/v1/basic-data/countries/getlist` | 查询国家简码 | `Basic.ListCountries` |
| Basic | 基础信息 | GET | `/v1/basic-data/products/getlist` | 查询物流产品 | `Basic.ListProducts` |
| Basic | IOSS注册 | POST | `/v1/precondition-service/ioss/register` | 注册IOSS号 | `Basic.RegisterIOSS` |
| Basic | VAT注册 | POST | `/v1/precondition-service/vat/register` | 注册VAT税号 | `Basic.RegisterVAT` |
| B2B | 订单创建 | POST | `/v1/order/b2b/create` | B2B下单 | `B2B.CreateOrder` |
| B2B | 订单修改 | POST | `/v1/order/b2b/hold` | 订单拦截 | `B2B.HoldOrder` |
| B2B | 订单修改 | POST | `/v1/order/b2b/cancel` | 订单取消 | `B2B.CancelOrder` |
| B2B | 面单打印 | GET | `/v1/order/b2b/label/get` | 获取标签 | `B2B.GetLabel` |
| B2B | 订单查询 | POST | `/v1/order/b2b/last-mile/get` | 查询运单末端派送商 | `B2B.GetLastMile` |
| B2B | 订单查询 | GET | `/v1/order/b2b/info/get` | 查询运单详情 | `B2B.GetOrderInfo` |
| B2B | 基础信息 | GET | `/v1/basic-data/b2b/products/getlist` | 查询物流产品 | `B2B.ListProducts` |
| B2B | 基础信息 | GET | `/v1/warehouse/b2b/category/get` | 查询二级地址类型 | `B2B.GetCategory` |
| B2B | 基础信息 | GET | `/v1/warehouse/b2b/address/get` | 查询仓库地址 | `B2B.GetWarehouseAddress` |
| B2B | 基础信息 | GET | `/v1/basic-data/b2b/products/getselfwarehouses` | 查询交货仓库 | `B2B.GetSelfWarehouses` |
| B2B | 基础信息 | GET | `/api/warehouse-info/get` | 查询揽收地址（仓库） | `B2B.GetPickupAddress` |
| B2B | 运费试算 | POST | `/v1/price-trial/get_V2` | 试算物流运费 | `B2B.TrialPrice` |
| Return | 订单创建 | POST | `/v1/openapi/order/add` | 创建退件订单 | `Return.CreateOrder` |
| Return | 订单查询 | GET | `/v1/openapi/order/detail` | 退件订单详情 | `Return.GetOrderDetail` |
| Return | 订单查询 | GET | `/v1/openapi/order/transferdetail` | 获取转运交易单详情 | `Return.GetTransferDetail` |
| Return | 订单修改 | POST | `/v1/openapi/order/cancel` | 退件订单取消 | `Return.CancelOrder` |
| Return | 订单修改 | POST | `/v1/openapi/order/operation` | 退件订单到仓处理 | `Return.Operate` |
| Return | 订单修改 | POST | `/v1/openapi/order/transfer` | 退件订单到仓处理(转运) | `Return.Transfer` |
| Return | 订单打印 | POST | `/v1/openapi/order/downloadlabels` | 获取运单标签 | `Return.GetLabels` |
| Return | 基础信息 | GET | `/v1/openapi/product/list` | 查询退件产品 | `Return.ListProducts` |
| Return | 基础信息 | GET | `/v1/openapi/product/warehouse-list` | 获取退件仓库列表 | `Return.ListWarehouses` |
| Return | 基础信息 | GET | `/v1/openapi/product/send-type-list` | 寄送方式查询 | `Return.ListSendTypes` |

## 15. 附录 B：参考文档与抓取定位

- 调用接口详解：`/openApi/doc?type=article&mid=1651108581694787586&pid=1651110094496354305&id=1651110652296843265`
- 签名算法：`/openApi/doc?type=article&mid=1651108581694787586&pid=1651110094496354305&id=1651110700187406338`
- OAuth2.0 认证：`/openApi/doc?type=article&mid=1651108581694787586&pid=1651110034228400130&id=1651110591705927682`
- 公共错误码：`/openApi/doc?type=article&mid=1651108581694787586&pid=1651110151492751361&id=1651110852369338369`
- API 字典（可展开各分类）：`/openApi/doc?type=dict&category=36&classify=16`
- 订阅配置：`/openApi/doc?type=article&mid=1651108581694787586&pid=1846791460256841730&id=1846791516116582401`
- 接收事件：`/openApi/doc?type=article&mid=1651108581694787586&pid=1846791460256841730&id=1860945188180955138`
- 沙箱获取说明（开发者接入指南）：`/openApi/doc?type=article&mid=1651108581694787586&pid=1651110265481351169`

关于事件回调：官网另有 POST 回调验签（`X-Openapi-Request-Timestamp` + Encrypt Key + 原始 body 做 SHA-256，与 `X-Openapi-Signature` 比对）、AES-CBC 解密事件、ACK 应答等规范，v1 不实现但接口边界清晰；如需要可在下一迭代新增独立 `webhook` 包，不污染 API 客户端。

---

## 16. 评审检查清单

请评审并确认：

- [ ] 模块路径/包名（决策 1）
- [ ] 全量 68 接口强类型生成是否接受（决策 2）
- [ ] 分组服务 API 风格与命名（决策 3、附录 A）
- [ ] Go 最低版本 1.22（决策 4）
- [ ] 事件 webhook 排除在 v1 外（决策 5）
- [ ] 沙箱配置文件路径与 JSON 字段格式（决策 6、11.2）
- [ ] 请求字段统一指针 + omitempty 的取舍是否接受（6.4）
- [ ] 仅 token 401 自动重放一次、其他不自动重试（7.4）
- [ ] 其他希望调整的范围/命名/超时/重试策略

评审通过后，按 M1 → M5 顺序实施；M1 结束后可先用你的沙箱凭据验证鉴权、GET/POST 签名和错误信封，再继续全量生成。
---

## 17. 实现落地记录（2026-12-21）

- 已实现核心层：`config.go`、`sign.go`、`auth.go`、`transport.go`、`errors.go`、`types.go`、`upload.go`、`client.go`、`doc.go`；无第三方依赖（`go.mod` 无 require）。
- 已提交规范化快照 `internal/spec/catalog.json`（68 个接口、278 个生成结构体、23 条 Schema/示例修正记录），生成器 `cmd/yunexpress-gen` 可从快照确定性重建 8 组服务、模型与 `docs/API_CATALOG.md`；`go generate ./...` 与 CI 生成一致性校验已配置。
- 已覆盖测试：签名/类型（含 Flex 类型）/配置（含 URL 校验）/鉴权缓存与并发单飞（含 leader 取消不拖垮 waiter）/传输/错误映射与脱敏/token 失效重放/上传/原始 Do/全部 68 个生成方法 smoke/typed query 与 JSON 请求体回归/请求与响应示例反序列化/catalog 完整性；`go test -race ./...`、`go vet ./...`、`go vet -tags=integration ./...`、`gofmt` 通过。
- 生成实际形态与评审稿的差异：重名类型采用服务前缀策略；请求数组字段使用 `[]T` 而非指针；未生成枚举常量（见 6.4）；`x-go-type` 兼容字段生成 `Flex*` 类型；顶层 `detail` 与 `sender` 等非 Envelope 字段生成强类型字段；`Envelope` 增加 `Masg` 字段以保留文档拼写变体；`APIError`/`AuthError` 的 `RawBody` 与 `Message` 会脱敏 token/sign/appSecret/sourceKey 等键值；token 失效重放除 HTTP 401 外也覆盖 2xx 且 `success` 非 true、`code=0200401002` 的信封。
- **Schema 与示例冲突的修正**：已按官网示例修正 `Basic.ListCountries`、`Direct.GetLastMile`、`Issue.SelectSolution`、`Tracking.GetTrack`、`Tracking.GetAllTrack`、`B2B.GetLastMile` 等结果形态，并用 `FlexString`/`FlexInt64`/`FlexFloat64`/`FlexBool` 兼容 `Direct.GetOrderInfo.sensitive_type`、`Tracking.GetTrack.track_Info.IsSignature`、`Tracking.GetSubscribeByOrderData.query_type`、`Fee.ListBillDetails.declared_value`、`Basic.RegisterIOSS.ioss_status`、`B2B.GetOrderInfo` 的申报数量/单价/单重、`Issue.ReForecast` 的申报数量/单价/单重、`Return.Operate.type`、`Basic.ListCountries.country_number` 等类型差异；修正明细见 `internal/spec/catalog.json` 的 `corrections` 字段。`Issue.GetIssueOrderDetail` 的 responseExample 是顶层数组脏数据（两个 envelope），保留原文并以 `responseExampleIssue` 标记，解码契约以 Schema 为准。
- **沙箱验证记录（2026-12-21，本地 `testdata/sandbox.local.json`，未入库）**：
  1. **Token 获取通过**；`Basic.ListCountries` PASS（`Accept-Language`、响应信封、`result.list` 解码）；`Basic.ListProducts`（`country_code=US`）PASS，**确认 GET `uri` 为 `path?rawQuery` 入签**、query 编码正确、强类型 `Detail` 解码正确。
  2. **POST 业务链路验证**：`Direct.CreatePackage` 已通过网关鉴权/签名并到达业务校验，沙箱对测试邮编（`90001`、`SW1A 1AA`、`10115`、`M5V 2T6`、`abc`、`postalcode`、`123456`）均返回 HTTP 400 `02030010 收件人邮编只能输入字母，数字和空格`（官网 requestExample 则返回 `020311004 接口异常`）；疑为沙箱校验问题。`ERROR` 信封解码已验证；集成测试遇 `02030010` 时以明确原因 skip。
  3. **File.Upload**：文件网关鉴权与 multipart 字段名 `file` 已验证（改为 `root`/`files` 返回 `Required request part 'file' is not present`）；有效 PNG/JPEG（含动态生成 PNG）返回 HTTP 400 `0200110 未知异常`，原始 body 签名与 path-only 签名均到达同一业务错误，无法据此区分 multipart 是否入签，当前保留原始 multipart body 签名；集成测试遇 `0200110` 时以明确原因 skip。
  4. **Fee.TrialPrice**：请求到达业务层，沙箱返回 HTTP 200 `02060015`（或 `02060012`）“未能推荐合适价格”；集成测试对 `02060004..02060016` 以无报价配置 skip，鉴权/签名/业务错误信封解码已验证。
  5. **待后续验证项**：成功下单→查询→撤单/面单完整链路（含 `GetOrderLabel` 需设置 `YUNEXPRESS_SANDBOX_ORDER_NUMBER`）、上传成功返回 `fileId`、`Tracking.GetAllTrack/GetTrack` 等未被集成测试覆盖接口的真实响应，以及 `Direct.GetLastMile` / `Tracking.GetSubscribeByOrderData.waybill_numbers` 等校正后请求格式。运行 `go test -tags=integration ./... -run Sandbox -v` 可复现上述结果。
