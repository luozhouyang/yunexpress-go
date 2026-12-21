# yunexpress-go

云途开放平台（YunExpress OpenAPI）Go SDK：覆盖官网 68 个接口的强类型封装，零第三方依赖，要求 Go 1.22+。

## 特性

- **68 个强类型 API**：覆盖 8 个服务分组（Direct / Issue / File / Tracking / Fee / Basic / B2B / Return），请求与响应均由 `internal/spec/catalog.json` 生成。
- **OAuth2 Token 管理**：`client_credentials` 自动获取 token，进程内缓存、过期前提前刷新，并发请求单飞（只触发一次 token 请求）。
- **HMAC-SHA256 签名**：按实际发送的 request target 与原始 body 字节计算 `Base64(HMAC-SHA256(appSecret, content))`，支持 GET query、JSON body 与 multipart 上传。
- **文件上传**：`client.File.Upload` 走文件网关，自动构造 multipart/form-data（字段名 `file`）。
- **类型化错误**：`APIError` / `AuthError` / `DecodeError` / `ResponseTooLargeError`，可配合 `errors.As` 判断，错误不携带请求头与密钥。
- **安全默认值**：默认不跟随重定向、响应大小上限 32 MiB、自定义网关地址必须 HTTPS（仅回环地址允许 HTTP）。
- **零第三方依赖**：仅使用 Go 标准库；仅对“token 失效”自动刷新并重放一次，不对 429 / 5xx / 网络错误自动重试。
- **原始调用兜底**：`client.Do` 可发送任意已签名请求，访问未生成封装或需要原始响应的场景。

## 安装

```bash
go get github.com/luozhouyang/yunexpress-go
```

包名为 `yunexpress`：

```go
import "github.com/luozhouyang/yunexpress-go"
```

## 快速开始

### 通过环境变量创建客户端

`ConfigFromEnv()` 读取 `YUNEXPRESS_ENV`（未设置时默认 `sandbox`）、`YUNEXPRESS_APP_ID`、`YUNEXPRESS_APP_SECRET`、`YUNEXPRESS_SOURCE_KEY`，以及可选的 `YUNEXPRESS_BASE_URL`、`YUNEXPRESS_FILE_BASE_URL`、`YUNEXPRESS_ACCEPT_LANGUAGE`。

```bash
export YUNEXPRESS_ENV=sandbox
export YUNEXPRESS_APP_ID="your sandbox app id"
export YUNEXPRESS_APP_SECRET="your sandbox app secret"
export YUNEXPRESS_SOURCE_KEY="your source key"
export YUNEXPRESS_ACCEPT_LANGUAGE="zh-CN"
```

```go
client, err := yunexpress.NewFromEnv()
```

也可以直接构造 `Config`：

```go
client, err := yunexpress.New(yunexpress.Config{
    Environment:    yunexpress.EnvSandbox,
    AppID:          os.Getenv("YUNEXPRESS_APP_ID"),
    AppSecret:      os.Getenv("YUNEXPRESS_APP_SECRET"),
    SourceKey:      os.Getenv("YUNEXPRESS_SOURCE_KEY"),
    AcceptLanguage: "zh-CN",
})
if err != nil {
    log.Fatal(err)
}
defer client.CloseIdleConnections()
```

### 调用示例

以下示例使用实际生成的类型与 `yunexpress.Ptr` 指针辅助函数：

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"

    "github.com/luozhouyang/yunexpress-go"
)

func main() {
    client, err := yunexpress.New(yunexpress.Config{
        Environment:    yunexpress.EnvSandbox,
        AppID:          os.Getenv("YUNEXPRESS_APP_ID"),
        AppSecret:      os.Getenv("YUNEXPRESS_APP_SECRET"),
        SourceKey:      os.Getenv("YUNEXPRESS_SOURCE_KEY"),
        AcceptLanguage: "zh-CN",
    })
    if err != nil {
        log.Fatal(err)
    }
    defer client.CloseIdleConnections()

    ctx := context.Background()

    // 基础服务：查询国家简码（无参方法仍可传 CallOption）
    countries, err := client.Basic.ListCountries(ctx, yunexpress.WithAcceptLanguage("zh-CN"))
    if err != nil {
        log.Fatal(err)
    }
    if countries.Result != nil && len(countries.Result.List) > 0 {
        fmt.Println(countries.Result.List[0].CountryName)
    }

    // 费用服务：运费试算
    prices, err := client.Fee.TrialPrice(ctx, &yunexpress.TrialPriceRequest{
        CountryCode: yunexpress.Ptr("US"),
        Weight:      yunexpress.Ptr(1.2),
    })
    if err != nil {
        log.Fatal(err)
    }
    if len(prices.Result) > 0 {
        fmt.Println(prices.Result[0].ProductCode, prices.Result[0].CalculateAmount, prices.Result[0].Currency)
    }

    // 直发服务：单票寄件
    created, err := client.Direct.CreatePackage(ctx, &yunexpress.CreatePackageRequest{
        CustomerOrderNumber: yunexpress.Ptr(fmt.Sprintf("ORDER-%d", time.Now().UnixNano())),
        ProductCode:         yunexpress.Ptr("S1002"),
        WeightUnit:          yunexpress.Ptr("KG"),
        SizeUnit:            yunexpress.Ptr("CM"),
        Receiver: &yunexpress.CreatePackageRequestReceiver{
            FirstName:    yunexpress.Ptr("Test"),
            CountryCode:  yunexpress.Ptr("US"),
            City:         yunexpress.Ptr("Los Angeles"),
            Province:     yunexpress.Ptr("CA"),
            PostalCode:   yunexpress.Ptr("90001"),
            AddressLines: []string{"123 Test Street"},
        },
        Packages: []yunexpress.CreatePackageRequestPackagesItem{
            {Weight: yunexpress.Ptr(0.2)},
        },
        DeclarationInfo: []yunexpress.CreatePackageRequestDeclarationInfoItem{
            {
                NameEn:     yunexpress.Ptr("Test Goods"),
                Quantity:   yunexpress.Ptr(int64(1)),
                UnitPrice:  yunexpress.Ptr(10.0),
                UnitWeight: yunexpress.Ptr(0.2),
            },
        },
    })
    if err != nil {
        log.Fatal(err)
    }
    if created.Result != nil && created.Result.WaybillNumber != nil {
        fmt.Println("waybill:", *created.Result.WaybillNumber)
    }
}
```

> 请求结构体字段全部为指针并使用 `omitempty`：`nil` 不发送该字段；需要发送空字符串/零值时显式使用 `yunexpress.Ptr("")`、`yunexpress.Ptr(0)`。

## 环境

| 环境 | 常量 | API 网关 `BaseURL` | 文件网关 `FileBaseURL` |
| --- | --- | --- | --- |
| 沙箱 | `yunexpress.EnvSandbox`（`"sandbox"`） | `https://openapi-sbx.yunexpress.cn` | `https://openapi-file-sbx.yunexpress.cn` |
| 生产 | `yunexpress.EnvProduction`（`"production"`） | `https://openapi.yunexpress.cn` | `https://openapi-file.yunexpress.cn` |

- Token 接口：`POST {API 网关}/openapi/oauth2/token`，JSON 请求体包含 `grantType`（`client_credentials`）、`appId`、`appSecret`、`sourceKey`；token 接口不需要 `token` / `date` / `sign` 请求头。沙箱与生产使用各自环境的 AppID/AppSecret，`sourceKey` 来自控制台用户信息。
- 68 个接口中只有 `File.Upload`（`POST /v1/file/upload`）走文件网关，其余走 API 网关。
- `New` 要求显式指定 `Environment`（`sandbox` 或 `production`，不区分大小写）；`ConfigFromEnv` 在 `YUNEXPRESS_ENV` 未设置时默认 `sandbox`。

## 配置项

`Config` 字段、默认值与校验规则：

| 字段 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `Environment` | `Environment` | 是 | 无（`ConfigFromEnv` 默认 `sandbox`） | `EnvSandbox` 或 `EnvProduction`；其他值返回 `ErrInvalidConfig` |
| `AppID` | `string` | 是 | — | 应用 AppID；为空返回 `ErrMissingConfig` |
| `AppSecret` | `string` | 是 | — | 应用 AppSecret；为空返回 `ErrMissingConfig` |
| `SourceKey` | `string` | 是 | — | SourceKey；为空返回 `ErrMissingConfig` |
| `BaseURL` | `string` | 否 | 按环境取 API 网关 | 自定义 API 网关地址；必须是 HTTPS（`localhost` / `127.0.0.1` / `::1` 允许 HTTP），不允许 userinfo/query |
| `FileBaseURL` | `string` | 否 | 按环境取文件网关 | 自定义文件网关地址；校验规则同 `BaseURL` |
| `HTTPClient` | `*http.Client` | 否 | 自动创建：`Timeout` 为 `Timeout`，重定向不跟随 | 自定义客户端；其自身的 `Timeout` 与 `CheckRedirect` 行为仍会生效，同时 SDK 仍会应用 `Config.Timeout` 的单次请求上下文超时 |
| `Timeout` | `time.Duration` | 否 | `30s` | 每次调用（含 token 获取与重试）的上下文截止时间，使用自定义 `HTTPClient` 时同样生效；负数返回 `ErrInvalidConfig` |
| `AcceptLanguage` | `string` | 否 | 空（不发送请求头） | 常用值：`zh-CN` / `en-US` / `zh-HK`；影响错误消息与部分基础数据 |
| `TokenRefreshSkew` | `time.Duration` | 否 | `60s` | token 提前刷新量；负数返回 `ErrInvalidConfig`；若 token 有效期不大于 skew，则提前量为有效期的一半 |

其他行为：

- 响应体大小上限固定为 32 MiB，超限返回 `*ResponseTooLargeError`；token 响应上限 1 MiB。
- `Config.String()` 与 `Config.GoString()` 会把 `AppSecret`、`SourceKey` 显示为 `[REDACTED]`。
- `WithAcceptLanguage(lang)` 按次覆盖 `Accept-Language`；传入空字符串会在该次请求中移除该请求头。
- 默认 HTTP 客户端不跟随重定向，3xx 响应按非 2xx 错误返回。

## 服务分组

共 8 个分组、68 个类型化接口（完整清单见 [docs/API_CATALOG.md](docs/API_CATALOG.md)）：

| 分组 | 接口数 | 方法示例 |
| --- | ---: | --- |
| `Direct` | 11 | `client.Direct.CreatePackage(ctx, &yunexpress.CreatePackageRequest{...})`、`GetOrderInfo`、`GetOrderLabel`、`CancelOrder`、`HoldOrder`、`ModifyOrderWeight`、`GetPOD`、`GetSender`、`GetShippingDoc`、`GetLastMile`、`GetPickupPoints` |
| `Issue` | 15 | `client.Issue.GetOptions(ctx, &yunexpress.GetOptionsRequest{...})`、`GetIssueOrderDetail`、`GetReceiveAddress(ctx)`、`Handle`、`ModifyDeclarationInfo`、`ChangeWaybillNumber`、`CustomerFeedback`、`Feedback`、`MarkRead`、`ReForecast`、`Release`、`RetryDelivery`、`ReturnSupply`、`SelectSolution`、`WarehouseProcess` |
| `File` | 1 | `client.File.Upload(ctx, &yunexpress.UploadRequest{...})` |
| `Tracking` | 8 | `client.Tracking.GetTrack(ctx, &yunexpress.GetTrackRequest{...})`、`GetAllTrack`、`SubscribeByOrder`、`GetSubscribeByOrderData`、`SubscribeByShipping`、`GetSubscribeByShippingData`、`UnsubscribeByOrder`、`UnsubscribeByShipping` |
| `Fee` | 3 | `client.Fee.TrialPrice(ctx, &yunexpress.TrialPriceRequest{...})`、`GetFeeDetails`、`ListBillDetails` |
| `Basic` | 8 | `client.Basic.ListCountries(ctx)`、`ListProducts(ctx, &yunexpress.ListProductsRequest{...})`、`CancelDeclarationBatch`、`UploadDeclarationBatch`、`CPSCEFiling`、`DisableIOSS`、`RegisterIOSS`、`RegisterVAT` |
| `B2B` | 12 | `client.B2B.CreateOrder(ctx, &yunexpress.CreateOrderRequest{...})`、`TrialPrice(ctx, &yunexpress.B2BTrialPriceRequest{...})`、`CancelOrder(ctx, &yunexpress.B2BCancelOrderRequest{...})`、`GetCategory(ctx)`、`ListProducts(ctx, &yunexpress.B2BListProductsRequest{...})`、`HoldOrder`、`GetOrderInfo`、`GetLabel`、`GetLastMile`、`GetPickupAddress`、`GetSelfWarehouses`、`GetWarehouseAddress` |
| `Return` | 10 | `client.Return.CreateOrder(ctx, &yunexpress.ReturnCreateOrderRequest{...})`、`CancelOrder(ctx, &yunexpress.ReturnCancelOrderRequest{...})`、`ListProducts(ctx)`、`GetOrderDetail`、`GetLabels`、`Operate`、`Transfer`、`GetTransferDetail`、`ListSendTypes`、`ListWarehouses` |

说明：

- 方法统一接收 `context.Context`，返回 `(*XxxResponse, error)`；无请求参数的方法只接收 `ctx` 和可选 `...CallOption`。
- **类型命名与冲突前缀**：不同服务的同名类型会按实际生成结果加服务前缀以避免冲突。例如 `Direct.CancelOrder` 使用 `CancelOrderRequest`，而 `B2B.CancelOrder` / `Return.CancelOrder` 使用 `B2BCancelOrderRequest` / `ReturnCancelOrderRequest`；`B2B.CreateOrder` 使用 `CreateOrderRequest`，`Return.CreateOrder` 使用 `ReturnCreateOrderRequest`；`Basic.ListProducts` 使用 `ListProductsRequest`，`B2B.ListProducts` 使用 `B2BListProductsRequest`。请以 `service_*_gen.go` / `models_*_gen.go` 中的实际类型名为准。
- 响应统一嵌入 `Envelope`（`T`、`Success`、`Code`、`Message`、`Masg`、`RequestID`、`Detail`）。多数接口的业务数据位于 `resp.Result`；少数接口（如 `Basic.ListProducts`、`B2B.ListProducts`、`B2B.GetSelfWarehouses`）的列表位于强类型 `resp.Detail` 字段；其他顶层字段（如 `B2B.GetOrderInfo` 的 `Sender`）也会生成对应字段。
- 官网 Schema 与示例对标量类型描述不一致时，相关字段会生成 `FlexString`、`FlexInt64`、`FlexFloat64` 或 `FlexBool`（均可兼容解析字符串/数字等变体并输出规范 JSON 类型），详见 `internal/spec/catalog.json` 的 `corrections`。

## 鉴权与签名

- **Token 获取与缓存**：首次业务请求前自动调用 token 接口获取 `accessToken` / `expiresIn`，按 `now + expiresIn - skew` 计算过期时间并缓存在内存；有效期内复用，到期前提前刷新。并发调用会合并为一次 token 请求（single-flight），等待者支持各自的 `context` 取消。
- **公共请求头**：每个业务请求携带 `token`、`date`（13 位毫秒时间戳）、`sign`；JSON 请求带 `Content-Type: application/json;charset=utf-8`；上传带 multipart 的 `Content-Type`；`Accept-Language` 可选。
- **签名串**：将字段按名称字典序排序后以 `&` 连接：`date={date}&method={method}&uri={uri}`；仅当请求体非空时加入 `body={rawBody}`（排序后为 `body=...&date=...&method=...&uri=...`）。
- **uri 取值**：`path`，或带 query 时的 `path + "?" + url.Values.Encode()`（即线上实际发送的 request target）。当前实现中 **GET query 参与签名**；JSON 使用实际发送的字节；multipart 上传使用包含 boundary 的完整 multipart body 字节签名。签名与发送使用同一份 body 字节。
- **签名算法**：`Sign(appSecret, dateMs, method, requestTarget, body) = Base64(HMAC-SHA256(appSecret, SignContent(...)))`，使用 AppSecret 作为 HMAC-SHA256 密钥，UTF-8 编码与标准 Base64。
- **Token 失效重放**：网关返回 `0200401002`（invalid/expired token，HTTP 401 或 2xx 且 `success` 不为 true）时，客户端使该缓存 token 失效并重新获取，自动重放请求一次；每次重放重新生成 `token` / `date` / `sign`。第二次仍失败则直接返回错误。
- **时钟偏差**：服务端允许约 300 秒的时钟偏差；请保持运行环境时钟同步（NTP），否则可能出现 `0200401102` 签名无效/过期错误。
- 也可直接调用导出的纯函数 `yunexpress.SignContent` 与 `yunexpress.Sign` 排查或自建签名逻辑。

## 错误处理

所有错误可通过 `errors.As` / `errors.Is` 判断：

| 类型 | 触发场景 | 主要字段 |
| --- | --- | --- |
| `*APIError` | 非 2xx HTTP 响应；或 2xx 但 `success=false` / 业务错误码 | `Op`、`HTTPStatus`、`Code`、`Message`、`RequestID`、`RawBody`（截断至 4 KiB） |
| `*AuthError` | 获取 token 失败（HTTP 错误、响应无 `accessToken`、`expiresIn` 缺失或 ≤0、响应过大等） | `HTTPStatus`、`Code`、`Message`、`RawBody` |
| `*DecodeError` | 2xx 但响应体为空、非 JSON 或反序列化失败 | `Op`、`HTTPStatus`、`Err`（`Unwrap` 返回它）、`Body`（截断摘要） |
| `*ResponseTooLargeError` | 响应体超过 32 MiB 上限 | `Op`、`Limit` |
| `ErrMissingConfig` / `ErrInvalidConfig` / `ErrInvalidUpload` | 配置缺失/非法、上传内容为空 | `errors.Is` 哨兵错误 |

```go
resp, err := client.Direct.CreatePackage(ctx, req)
if err != nil {
    var apiErr *yunexpress.APIError
    if errors.As(err, &apiErr) {
        log.Printf("op=%s http=%d code=%s msg=%s request_id=%s",
            apiErr.Op, apiErr.HTTPStatus, apiErr.Code, apiErr.Message, apiErr.RequestID)
        if yunexpress.IsTokenInvalid(err) { // 等价于 apiErr.TokenInvalid()
            log.Println("token 无效/过期（SDK 已自动刷新并重试一次）")
        }
    }

    var authErr *yunexpress.AuthError
    if errors.As(err, &authErr) {
        log.Printf("token 获取失败: http=%d code=%s msg=%s",
            authErr.HTTPStatus, authErr.Code, authErr.Message)
    }

    var decodeErr *yunexpress.DecodeError
    if errors.As(err, &decodeErr) {
        log.Printf("响应解析失败: op=%s err=%v", decodeErr.Op, decodeErr.Err)
    }

    var tooLarge *yunexpress.ResponseTooLargeError
    if errors.As(err, &tooLarge) {
        log.Printf("响应过大: op=%s limit=%d", tooLarge.Op, tooLarge.Limit)
    }

    if errors.Is(err, yunexpress.ErrInvalidUpload) {
        log.Println("上传内容为空")
    }
    return err
}
```

- `IsTokenInvalid(err)` / `(*APIError).TokenInvalid()` 仅当 `APIError.Code == "0200401002"` 时为真。
- 重试策略：SDK 只对 token 失效自动刷新并重放一次；**不会**自动重试 429、5xx、超时、网络错误或其他业务错误，避免重复下单，调用方需自行决定重试。`context.Canceled` / `context.DeadlineExceeded` 等上下文错误保持可用 `errors.Is` 判断。
- `APIError.Error()` 输出稳定格式，不包含 `AppSecret`、token 或 sign；`RawBody` 最多保留 4 KiB。

## 文件上传

```go
png, err := os.ReadFile("label.png")
if err != nil {
    log.Fatal(err)
}

uploaded, err := client.File.Upload(ctx, &yunexpress.UploadRequest{
    FileName:    "label.png",
    ContentType: "image/png",
    Content:     png,
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(*uploaded.Result.FileID)
```

- 上传走文件网关 `POST {FileBaseURL}/v1/file/upload`，multipart 字段名为 `file`；`FileName` 为空时默认为 `"file"`，`ContentType` 为空时默认为 `"application/octet-stream"`。
- 平台限制：文件不超过 4MB，支持格式 png / jpg / xlsx / docx（以服务端校验为准）；SDK 本地只校验 `Content` 非空（为空返回 `ErrInvalidUpload`），不预检格式与大小。
- 返回的 `uploaded.Result.FileID` 可用于异常工单等需要引用文件的接口。

## 原始调用 `Do`

需要调用未封装接口、查看原始响应或直接访问文件网关时，可使用 `client.Do`：

```go
res, err := client.Do(ctx, yunexpress.RawRequest{
    Method: http.MethodGet,
    Path:   "/v1/basic-data/products/getlist",
    Query:  url.Values{"country_code": {"US"}},
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(res.StatusCode, string(res.Body))
```

- `RawRequest` 字段：`Method`、`Path`（必须以 `/` 开头且不能包含 `?`）、`Query`、`JSONBody`、`Body`、`Headers`、`FileGateway`。
- `Do` 会自动获取 token、生成签名并处理 token 失效重放一次；与类型化方法不同，**非 2xx HTTP 响应会以 `*RawResponse` 返回而不返回 error**，响应信封/业务错误需调用方自行判断。`JSONBody` 未显式指定 `Content-Type` 时设为 `application/json;charset=utf-8`。
- 返回的 `RawResponse` 包含 `StatusCode`、`Header`、`Body`。

## 沙箱集成测试

> 说明：仓库不包含沙箱凭据，未配置时集成测试自动 skip。2026-12-21 已在沙箱验证 token 获取、GET 无参/带 query 签名（确认 `path?rawQuery` 入签）及响应解码；由于沙箱侧业务校验/服务异常，`TrialPrice`（无报价码 `02060004..02060016`）、`CreatePackage`（邮编校验 `02030010`）与 `UploadFile`（`0200110 未知异常`）在命中这些业务错误时以明确原因 skip，详见 `docs/yunexpress-go-implementation.md` 第 17 节。

集成测试位于 `integration_test.go`（构建标签 `integration`），会访问真实沙箱接口：创建并撤销一笔测试订单、上传一张 1x1 PNG，以及调用查询/试算接口。

1. 复制示例配置（`testdata/sandbox.local.json` 已在 `.gitignore` 中忽略）：

```bash
cp testdata/sandbox.example.json testdata/sandbox.local.json
```

2. 填入沙箱凭据（`environment` 必须为 `"sandbox"`）：

```json
{
  "environment": "sandbox",
  "appId": "your sandbox app id",
  "appSecret": "your sandbox app secret",
  "sourceKey": "your source key",
  "acceptLanguage": "zh-CN"
}
```

3. 运行：

```bash
go test -tags=integration ./... -run Sandbox -v
```

配置读取规则：

- 若设置 `YUNEXPRESS_SANDBOX_CONFIG`，从该路径读取 JSON；否则读取 `testdata/sandbox.local.json`。
- 配置文件不存在时，回退到环境变量：`YUNEXPRESS_ENV`（必须为 `sandbox`）、`YUNEXPRESS_APP_ID`、`YUNEXPRESS_APP_SECRET`、`YUNEXPRESS_SOURCE_KEY`，可选 `YUNEXPRESS_ACCEPT_LANGUAGE`。
- 配置文件与环境变量都不存在时，每个测试以 `t.Skip` 跳过并给出提示；若环境不是 `sandbox`（例如 `production`），测试直接 `t.Fatal`，不会调用生产网关。
- 测试失败信息与日志不会输出 `appSecret` / `sourceKey`。

测试用例与环境变量：

| 测试 | 说明 |
| --- | --- |
| `TestSandbox_ListCountries` | 调用 `Basic.ListCountries`（`WithAcceptLanguage("zh-CN")`），校验响应与结果非空 |
| `TestSandbox_ListProducts` | 以 `country_code=US` 调用 `Basic.ListProducts`，校验 `Detail` 非空 |
| `TestSandbox_TrialPrice` | 以 US / 1.2 调用 `Fee.TrialPrice`，校验响应与结果非空；命中沙箱无报价码 `02060004..02060016` 时以明确原因 skip |
| `TestSandbox_CreatePackage_GetOrderInfo_Cancel` | 使用唯一客户单号创建订单（产品码默认 `S1002`，可用 `YUNEXPRESS_SANDBOX_PRODUCT_CODE` 覆盖），校验 `waybill_number` 非空，查询详情并撤销；若中途失败，`t.Cleanup` 会尽力撤销已创建订单；命中沙箱邮编校验错误 `02030010` 时以明确原因 skip |
| `TestSandbox_GetOrderLabel` | 仅当设置 `YUNEXPRESS_SANDBOX_ORDER_NUMBER` 时调用 `Direct.GetOrderLabel`，否则 `t.Skip` |
| `TestSandbox_UploadFile` | 上传内嵌的 1x1 PNG（`sdk-test.png`，`image/png`），校验返回的 `fileId` 非空；命中沙箱文件服务错误 `0200110` 时以明确原因 skip |

- `YUNEXPRESS_SANDBOX_SKIP`：逗号分隔的子串列表；测试名包含任一子串（不区分大小写）时 `t.Skip`。例如跳过文件上传与面单：`YUNEXPRESS_SANDBOX_SKIP=UploadFile,GetOrderLabel`。
- 预期权限：沙箱应用需要具备所调用接口的权限（基础数据查询、运费试算、单票寄件/查询/撤单、文件上传；面单需提供已有订单号）。若返回 `0200403101`（接口权限限制），请在开放平台沙箱应用下申请对应接口权限，或使用 `YUNEXPRESS_SANDBOX_SKIP` 跳过无权限用例。
- 无配置时直接运行 `go test -tags=integration ./...` 会全部跳过（不会失败）；仅检查编译可运行 `go vet -tags=integration ./...`。

## 常见网关错误码

| 错误码 | 含义 | 排查建议 |
| --- | --- | --- |
| `0200401001` | 缺少 token | 业务请求头缺少 `token`。SDK 会自动注入，检查中间代理是否剥离了 `token` 请求头或是否使用了自定义传输层 |
| `0200401002` | token 无效/过期 | SDK 会自动刷新并重放一次。若仍出现，检查 `appId` / `appSecret` / `sourceKey` 是否正确、是否混用了沙箱与生产凭据，以及本机时间是否准确 |
| `0200401101` | 缺少签名 | 请求头缺少 `sign`（或 `date`）。检查代理/网关是否剥离了 `sign`、`date` 请求头 |
| `0200401102` | 签名无效/过期 | 核对 `appSecret` 是否与当前环境匹配；同步本机时钟（服务端允许约 300 秒偏差）；确认请求体未被代理改写 |
| `0200403001` | IP 限制 | 当前出口 IP 不在开放平台白名单/受限。在控制台配置出口 IP 白名单，确认测试机或服务器实际出口 IP |
| `0200403101` | 接口权限限制 | 应用未开通该接口权限，或沙箱应用调用了生产（反之亦然）。到控制台为对应环境应用申请接口权限 |
| `0200429001` | 请求过多（限流） | 降低请求频率/并发，退避后重试；SDK 不会自动重试限流响应 |
| `0200412002` | appId/appSecret 错误 | token 获取失败（返回 `*AuthError`）。核对沙箱/生产凭据与 `sourceKey`；不要把密钥写入日志 |

## 开发

```bash
# 重新生成全部 service_*_gen.go、models_*_gen.go 与 docs/API_CATALOG.md
go generate ./...

# 等价的手动调用
go run ./cmd/yunexpress-gen -spec internal/spec/catalog.json -out . -docs docs/API_CATALOG.md

# 单元测试（无网络）
go test ./...

# 静态检查与格式检查
go vet ./...
gofmt -l .
```

- `service_*_gen.go`、`models_*_gen.go` 与 `docs/API_CATALOG.md` 为生成产物，文件头标注 `Code generated by yunexpress-gen; DO NOT EDIT.`，**请勿手动编辑**。需要调整生成结果时，修改 `internal/spec/catalog.json` 或生成器 `cmd/yunexpress-gen`，再运行 `go generate ./...`。
- 手写核心文件：`config.go`、`client.go`、`auth.go`、`sign.go`、`transport.go`、`upload.go`、`errors.go`、`types.go`。

## License

MIT — see [LICENSE](LICENSE).
