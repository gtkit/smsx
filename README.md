# smsx

一个面向 Go 的通用短信发送封装库。

根模块、五个厂商子模块和独立 demo 均要求 Go 1.27 或更新版本。

目标很明确：

- 业务代码只依赖统一接口，不直接依赖厂商 SDK
- 通过注册机制按需接入厂商
- 谁使用谁导入，未使用的厂商不会污染根模块依赖
- 支持运行时按逻辑路由切换 provider

当前已支持：

- 阿里云 `providers/aliyun`
- 腾讯云 `providers/tencent`
- 华为云 `providers/huawei`
- 百度云 `providers/baidu`
- 云片 `providers/yunpian`

## 设计特点

- 根模块 `github.com/gtkit/smsx` 只提供抽象、错误、注册中心和路由器
- 每个厂商都在独立子模块里
- 业务侧通过逻辑路由名发送短信，例如 `primary`、`backup`
- 业务侧传的是逻辑模板键，例如 `login_code`
- 每个 provider 自己负责把逻辑模板键映射成厂商模板 ID、签名、参数顺序或 HTTP 请求格式

## 目录结构

```text
smsx/
├── config.go
├── errors.go
├── factory.go
├── interface.go
├── router.go
├── providers/
│   ├── aliyun/
│   ├── tencent/
│   ├── huawei/
│   ├── baidu/
│   └── yunpian/
└── cmd/demo/
```

## 核心接口

```go
type SMSClient interface {
    Send(ctx context.Context, phone string, templateID string, params map[string]string) error
}

type ProviderBuilder interface {
    Build(cfg any) (SMSClient, error)
}

type ProviderConfig struct {
    Driver string
    Config any
}

type Config struct {
    Default   string
    Providers map[string]ProviderConfig
}
```

这里的 `templateID` 实际语义是“逻辑模板键”，不是厂商原始模板 ID。

## 安装方式

根模块：

```bash
go get github.com/gtkit/smsx
```

按需安装需要的 provider 子模块，例如：

```bash
go get github.com/gtkit/smsx/providers/aliyun
go get github.com/gtkit/smsx/providers/tencent
```

如果你只用阿里云，就只安装阿里云 provider，不需要安装其他厂商。

## 快速开始

下面是最小可用示例：

```go
package main

import (
    "context"
    "log"

    smsprovider "github.com/gtkit/smsx"
    aliyunprovider "github.com/gtkit/smsx/providers/aliyun"
    tencentprovider "github.com/gtkit/smsx/providers/tencent"
)

func main() {
    if err := smsprovider.RegisterProvider("aliyun", aliyunprovider.Builder{}); err != nil {
        log.Fatal(err)
    }
    if err := smsprovider.RegisterProvider("tencent", tencentprovider.Builder{}); err != nil {
        log.Fatal(err)
    }

    router, err := smsprovider.NewRouter(smsprovider.Config{
        Default: "primary",
        Providers: map[string]smsprovider.ProviderConfig{
            "primary": {
                Driver: "aliyun",
                Config: aliyunprovider.Config{
                    AccessKeyID:     "aliyun-ak",
                    AccessKeySecret: "aliyun-sk",
                    RegionID:        "cn-hangzhou",
                    DefaultSignName: "测试签名",
                    Templates: map[string]aliyunprovider.Template{
                        "login_code": {
                            Code: "SMS_123456789",
                        },
                    },
                },
            },
            "backup": {
                Driver: "tencent",
                Config: tencentprovider.Config{
                    SecretID:        "tencent-secret-id",
                    SecretKey:       "tencent-secret-key",
                    Region:          "ap-guangzhou",
                    SDKAppID:        "1400000000",
                    DefaultSignName: "测试签名",
                    Templates: map[string]tencentprovider.Template{
                        "login_code": {
                            ID:         "1234567",
                            ParamOrder: []string{"code"},
                        },
                    },
                },
            },
        },
    })
    if err != nil {
        log.Fatal(err)
    }

    err = router.Send(context.Background(), "primary", "13800000000", "login_code", map[string]string{
        "code": "123456",
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

## 使用流程

典型使用顺序如下：

1. 导入你需要的 provider 子模块
2. 调用 `smsprovider.RegisterProvider(...)` 注册 builder
3. 创建 `smsprovider.Router`
4. 通过 `router.Send(...)` 或 `router.GetClient(...)` 发送

业务层不需要写厂商 `if/else`。

## 路由模型

这里有两个不同概念：

- `driver`
  厂商类型，例如 `aliyun`、`tencent`、`huawei`
- 逻辑路由名
  业务里的通道名，例如 `primary`、`backup`、`marketing`

例如：

```go
cfg := smsprovider.Config{
    Default: "primary",
    Providers: map[string]smsprovider.ProviderConfig{
        "primary": {
            Driver: "aliyun",
            Config: aliyunprovider.Config{...},
        },
        "backup": {
            Driver: "tencent",
            Config: tencentprovider.Config{...},
        },
    },
}
```

业务侧只关心调用 `primary` 还是 `backup`，不需要关心底层厂商是谁。

## 配置的两种写法

`ProviderConfig.Config` 字段接受两种形式，任选其一。

**一、provider 的配置结构体**（编译期检查字段名和类型）：

```go
Config: aliyunprovider.Config{
    AccessKeyID: "ak",
    Templates:   map[string]aliyunprovider.Template{"login_code": {Code: "SMS_123456"}},
}
```

**二、与 provider 无关的数据**（`map[string]any`）：

```go
Config: map[string]any{
    "access_key_id": "ak",
    "templates": map[string]any{
        "login_code": map[string]any{"code": "SMS_123456"},
    },
}
```

第二种写法的用处是**调用方不必导入 provider 包**。provider 的导入因此只剩注册那一行，
可以集中在程序入口，而读取配置、组装路由的代码保持与厂商无关——服务从自己的配置文件里
读出 `driver: huawei` 和一份配置数据，直接交给库，不需要为每家厂商写一个 `switch`
分支去构造对应的配置结构体。

```go
// 入口文件：唯一导入 provider 的地方，只为注册
import huaweiprovider "github.com/gtkit/smsx/providers/huawei"

smsprovider.RegisterProvider("huawei", huaweiprovider.Builder{})

// 其余代码：不导入任何 provider 包
// raw 来自 YAML / JSON / 环境变量，形如 map[string]any
router, err := smsprovider.NewRouter(smsprovider.Config{
    Default: "primary",
    Providers: map[string]smsprovider.ProviderConfig{
        "primary": {Driver: cfg.Driver, Config: cfg.Raw},
    },
})
```

键名规则：

- 每个字段的键名见下方各 provider 的配置说明，取自其结构体的 `json` 标签（snake_case）
- **写错的键会让构造直接失败**，并在错误里指出是哪个键。忽略它的话，一个凭据或模板
  会静默地始终不生效，而故障要到真正发送时才出现
- `time.Duration` 字段（如华为云的 `timeout`）接受 `"30s"` 这类时长字符串，也接受纳秒整数
- 大整数（如云片的模板 ID）按原值解析，不会因中间表示而丢精度

## 各 provider 配置说明

### 阿里云

导入：

```go
import aliyunprovider "github.com/gtkit/smsx/providers/aliyun"
```

配置结构：

```go
cfg := aliyunprovider.Config{
    AccessKeyID:     "aliyun-ak",
    AccessKeySecret: "aliyun-sk",
    RegionID:        "cn-hangzhou",
    Endpoint:        "",
    DefaultSignName: "测试签名",
    Templates: map[string]aliyunprovider.Template{
        "login_code": {
            Code: "SMS_123456789",
        },
        "notice": {
            Code:     "SMS_987654321",
            SignName: "单独签名",
        },
    },
}
```

说明：

- `DefaultSignName` 是默认签名
- 模板里可单独覆盖 `SignName`
- `params` 会被序列化为阿里云模板参数 JSON

与 provider 无关的写法所用的键名：

| 配置键 | 类型 |
|---|---|
| `access_key_id` | `string` |
| `access_key_secret` | `string` |
| `region_id` | `string` |
| `endpoint` | `string` |
| `default_sign_name` | `string` |
| `templates` | `map[string]Template` |

模板项的键名：

| 模板键 | 类型 |
|---|---|
| `code` | `string` |
| `sign_name` | `string` |

示例发送：

```go
err := router.Send(ctx, "primary", "13800000000", "login_code", map[string]string{
    "code": "123456",
})
```

### 腾讯云

导入：

```go
import tencentprovider "github.com/gtkit/smsx/providers/tencent"
```

配置结构：

```go
cfg := tencentprovider.Config{
    SecretID:        "secret-id",
    SecretKey:       "secret-key",
    Region:          "ap-guangzhou",
    SDKAppID:        "1400000000",
    DefaultSignName: "测试签名",
    ExtendCode:      "",
    SessionContext:  "",
    SenderID:        "",
    Templates: map[string]tencentprovider.Template{
        "login_code": {
            ID:         "1234567",
            ParamOrder: []string{"code"},
        },
        "notice": {
            ID:         "7654321",
            SignName:   "单独签名",
            ParamOrder: []string{"name", "time"},
        },
    },
}
```

说明：

- 腾讯云模板参数是有序的，所以必须配置 `ParamOrder`
- `params` 会按 `ParamOrder` 转成 `[]string`
- 模板里可覆盖默认签名

与 provider 无关的写法所用的键名：

| 配置键 | 类型 |
|---|---|
| `secret_id` | `string` |
| `secret_key` | `string` |
| `region` | `string` |
| `sdk_app_id` | `string` |
| `default_sign_name` | `string` |
| `extend_code` | `string` |
| `session_context` | `string` |
| `sender_id` | `string` |
| `templates` | `map[string]Template` |

模板项的键名：

| 模板键 | 类型 |
|---|---|
| `id` | `string` |
| `sign_name` | `string` |
| `param_order` | `[]string` |

示例发送：

```go
err := router.Send(ctx, "backup", "13800000000", "notice", map[string]string{
    "name": "张三",
    "time": "10:30",
})
```

### 华为云

导入：

```go
import huaweiprovider "github.com/gtkit/smsx/providers/huawei"
```

配置结构：

```go
cfg := huaweiprovider.Config{
    AppKey:    "app-key",
    AppSecret: "app-secret",
    Endpoint:  "https://smsapi.cn-north-4.myhuaweicloud.com:443/sms/batchSendSms/v1",
    Templates: map[string]huaweiprovider.Template{
        "login_code": {
            ID:         "tpl-123",
            Channel:    "1069000000",
            ParamOrder: []string{"code", "minutes"},
        },
    },
}
```

说明：

- 当前实现走华为云官方国内短信 HTTP API
- `Channel` 对应发送通道号
- `ParamOrder` 会转成有序数组，再序列化成 `templateParas`
- 可选 `Signature` 和 `StatusCallback`

与 provider 无关的写法所用的键名：

| 配置键 | 类型 |
|---|---|
| `app_key` | `string` |
| `app_secret` | `string` |
| `endpoint` | `string` |
| `timeout` | `time.Duration` |
| `templates` | `map[string]Template` |

模板项的键名：

| 模板键 | 类型 |
|---|---|
| `id` | `string` |
| `channel` | `string` |
| `signature` | `string` |
| `param_order` | `[]string` |
| `status_callback` | `string` |

示例发送：

```go
err := router.Send(ctx, "huawei-primary", "13800000000", "login_code", map[string]string{
    "code":    "123456",
    "minutes": "5",
})
```

### 百度云

导入：

```go
import baiduprovider "github.com/gtkit/smsx/providers/baidu"
```

配置结构：

```go
cfg := baiduprovider.Config{
    AccessKeyID:     "baidu-ak",
    SecretAccessKey: "baidu-sk",
    Endpoint:        "",
    Templates: map[string]baiduprovider.Template{
        "login_code": {
            ID:          "sms-tpl-1",
            SignatureID: "sign-1",
        },
    },
}
```

说明：

- 当前实现走百度云官方 Go SDK
- 默认客户端将 `Send` 的上下文传给 HTTP 请求和 SDK 重试等待。调用方期限和 SDK 默认的 1200 秒上限取较早者，取消和超时原因可通过 `errors.Is` 判断。取消本地请求时，云端可能已经受理短信。
- `ID` 对应模板 ID
- `SignatureID` 对应签名 ID
- `params` 会直接映射成 SDK 的 `ContentVar`

与 provider 无关的写法所用的键名：

| 配置键 | 类型 |
|---|---|
| `access_key_id` | `string` |
| `secret_access_key` | `string` |
| `endpoint` | `string` |
| `templates` | `map[string]Template` |

模板项的键名：

| 模板键 | 类型 |
|---|---|
| `id` | `string` |
| `signature_id` | `string` |

示例发送：

```go
err := router.Send(ctx, "baidu-primary", "13800000000", "login_code", map[string]string{
    "code": "123456",
})
```

### 云片

导入：

```go
import yunpianprovider "github.com/gtkit/smsx/providers/yunpian"
```

配置结构：

```go
cfg := yunpianprovider.Config{
    APIKey:  "yunpian-api-key",
    BaseURL: "https://sms.yunpian.com/v2/sms/tpl_single_send.json",
    Templates: map[string]yunpianprovider.Template{
        "login_code": {
            ID: 1001,
            VarMapping: map[string]string{
                "#code#": "code",
                "#min#":  "minutes",
            },
        },
    },
}
```

说明：

- 当前实现走云片模板短信 HTTP API
- 内部使用 `github.com/gtkit/httpc` 做传输层
- `VarMapping` 表示“云片模板占位符 -> 业务参数名”
- provider 会自动拼装 `tpl_value`

与 provider 无关的写法所用的键名：

| 配置键 | 类型 |
|---|---|
| `api_key` | `string` |
| `base_url` | `string` |
| `templates` | `map[string]Template` |

模板项的键名：

| 模板键 | 类型 |
|---|---|
| `id` | `int64` |
| `var_mapping` | `map[string]string` |

示例发送：

```go
err := router.Send(ctx, "yunpian-primary", "13800000000", "login_code", map[string]string{
    "code":    "123456",
    "minutes": "5",
})
```

## 动态切换 provider

可以通过更新 Router 配置实现逻辑路由切换：

```go
err := router.UpdateConfig(smsprovider.Config{
    Default: "primary",
    Providers: map[string]smsprovider.ProviderConfig{
        "primary": {
            Driver: "tencent",
            Config: tencentprovider.Config{
                SecretID:        "secret-id",
                SecretKey:       "secret-key",
                Region:          "ap-guangzhou",
                SDKAppID:        "1400000000",
                DefaultSignName: "测试签名",
                Templates: map[string]tencentprovider.Template{
                    "login_code": {
                        ID:         "1234567",
                        ParamOrder: []string{"code"},
                    },
                },
            },
        },
    },
})
if err != nil {
    panic(err)
}
```

行为说明：

- Router 首次访问某个逻辑路由时才构建 client
- 已构建 client 会缓存复用
- `UpdateConfig` 只会失效配置发生变化的路由
- 未变化的路由会继续复用原有 client

## 手动注入自定义 client

如果你不想走 registry，也可以手动注入一个实现了 `SMSClient` 的 client：

```go
type mockClient struct{}

func (mockClient) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
    return nil
}

router, err := smsprovider.NewRouter(smsprovider.Config{})
if err != nil {
    panic(err)
}

if err := router.Register("mock", mockClient{}); err != nil {
    panic(err)
}
```

这个用法常见于：

- 单元测试
- 本地联调
- 对接内部短信网关

## 错误处理

根包定义了统一错误：

- `smsprovider.ErrProviderNotFound`
- `smsprovider.ErrProviderAlreadyRegistered`
- `smsprovider.ErrRouteNotFound`
- `smsprovider.ErrInvalidConfig`
- `smsprovider.ErrTemplateNotFound`
- `smsprovider.ErrInvalidArgument`
- `smsprovider.ErrSendFailed`

建议这样判断：

```go
if errors.Is(err, smsprovider.ErrTemplateNotFound) {
    // 模板未配置
}

if errors.Is(err, smsprovider.ErrSendFailed) {
    // 厂商发送失败
}
```

## 推荐的项目接入方式

建议业务项目里单独做一层初始化：

```go
func NewSMSRouter() (*smsprovider.Router, error) {
    if err := smsprovider.RegisterProvider("aliyun", aliyunprovider.Builder{}); err != nil && !errors.Is(err, smsprovider.ErrProviderAlreadyRegistered) {
        return nil, err
    }

    return smsprovider.NewRouter(...)
}
```

这样业务代码只拿 `router.Send(...)` 即可，不要在业务逻辑里散落 provider 配置和注册逻辑。

## 更多配置示例

下面给几个更接近实际项目的模板配置方式。

### 验证码模板

适合登录、注册、找回密码。

阿里云：

```go
Templates: map[string]aliyunprovider.Template{
    "login_code": {
        Code: "SMS_100000001",
    },
}
```

腾讯云：

```go
Templates: map[string]tencentprovider.Template{
    "login_code": {
        ID:         "1000001",
        ParamOrder: []string{"code"},
    },
}
```

华为云：

```go
Templates: map[string]huaweiprovider.Template{
    "login_code": {
        ID:         "tpl-login",
        Channel:    "1069000000",
        ParamOrder: []string{"code", "minutes"},
    },
}
```

百度云：

```go
Templates: map[string]baiduprovider.Template{
    "login_code": {
        ID:          "sms-tpl-login",
        SignatureID: "sign-login",
    },
}
```

云片：

```go
Templates: map[string]yunpianprovider.Template{
    "login_code": {
        ID: 10001,
        VarMapping: map[string]string{
            "#code#": "code",
            "#min#":  "minutes",
        },
    },
}
```

### 通知类模板

适合订单、发货、预约提醒。

```go
map[string]string{
    "name":   "张三",
    "time":   "2026-04-18 10:30",
    "amount": "99.00",
}
```

腾讯云 / 华为云这类有序模板，建议把 `ParamOrder` 显式写全：

```go
ParamOrder: []string{"name", "time", "amount"}
```

百度云 / 阿里云这种可直接映射键值的 provider，可以直接按模板变量名传 `params`。

### 主备双通道路由

推荐把“主通道”和“备通道”都配好，但业务永远只调逻辑路由名：

```go
cfg := smsprovider.Config{
    Default: "primary",
    Providers: map[string]smsprovider.ProviderConfig{
        "primary": {
            Driver: "aliyun",
            Config: aliyunCfg,
        },
        "backup": {
            Driver: "tencent",
            Config: tencentCfg,
        },
    },
}
```

如果你需要切换，只改配置，不改业务发送代码。

## 生产环境最佳实践

- 只在应用启动时注册 provider。不要在请求路径里重复调用 `RegisterProvider`。
- `Router` 应该做成长生命周期对象，复用它的缓存，不要每次发送前重新 `NewRouter`。
- 用逻辑路由名，不要在业务里直接出现 `aliyun`、`tencent` 这种厂商判断。
- 模板键保持业务语义稳定，例如 `login_code`、`order_paid`、`delivery_notice`，不要把厂商模板 ID 暴露到业务层。
- 对腾讯云、华为云这类有序模板，`ParamOrder` 必须和控制台模板变量顺序一致，否则参数会错位。
- 对云片，`VarMapping` 建议和模板占位符一一对应，避免隐式拼接字符串。
- 发送前统一规范手机号格式。不同厂商对国内手机号和 E.164 的容忍度不同，业务侧最好提前标准化。
- 所有敏感信息都应来自配置中心或环境变量，不要硬编码在代码里。
- `ErrTemplateNotFound`、`ErrInvalidConfig`、`ErrSendFailed` 要分开处理，前两类通常是配置问题，后一类才是下游发送失败。
- 如果你要做高可用，不要在 provider 内部写厂商回退逻辑，应该在你的业务层或调度层基于 `Router` 和路由配置做主备切换。
- 每个 provider 子模块都应单独跑测试，再跑根模块测试，避免工作区通过但子模块单独失败。

## 开发与验证

从仓库根目录在独立模块模式下运行测试和依赖检查。

```bash
GOWORK=off go test ./...
make test
make tool
```

拆分后的 demo 使用已发布的核心和厂商版本。进入其目录即可独立构建。

```bash
(cd cmd/demo && GOWORK=off go build .)
```

运行 demo 前，通过 `ALIYUN_ACCESS_KEY_ID` 和 `ALIYUN_ACCESS_KEY_SECRET` 配置默认路由的凭据。切换为腾讯云路由时，使用 `TENCENTCLOUD_SECRET_ID` 和 `TENCENTCLOUD_SECRET_KEY`。

`make tool` 对根模块、五个厂商模块和 demo 逐一运行 `go mod tidy -diff` 和静态检查。修改依赖时，在对应模块内运行 `GOWORK=off go mod tidy` 更新 `go.mod` 和 `go.sum`。

`make check` 使用 `govulncheck` 与 `golangci-lint` 内置的 gosec 检查各模块。

### 分批发版

1. 核心使用 `make release-patch` 或 `make release-minor` 发布。这两个命令只更新核心版本并推送对应的核心标签。
2. 新版核心可从 `proxy.golang.org` 下载后，更新五个厂商模块的核心依赖，并逐模块运行 `GOWORK=off go mod tidy`。提交依赖清单和校验和后，用 `make release-providers CORE_VERSION=v1.1.1 PROVIDER_VERSION=v1.1.1` 发布五个厂商。命令中的两个版本号分别指定依赖的核心版本和该批厂商的标签版本，请替换为实际版本。该入口核对依赖版本并从公开代理下载核心，检查通过后一次推送五个厂商标签。
3. 等阿里云和腾讯云的新版本可下载后，再更新 `cmd/demo` 的核心及这两个厂商依赖，整理模块并验证构建。demo 随仓库维护，无需单独打标签。

发布入口要求工作区干净。可用 `make -n release-patch` 或 `make -n release-providers CORE_VERSION=v1.1.1 PROVIDER_VERSION=v1.1.1` 预览命令。若核心发布已生成本地版本提交和标签但推送失败，复查该提交和标签后，重试推送同一批引用。厂商批次可在原候选提交上以相同参数重试。

验证 OpenSpec：

```bash
openspec validate add-registry-based-smsxs --type change --strict --json --no-interactive
openspec validate add-huawei-baidu-yunpian-providers --type change --strict --json --no-interactive
```

## 注意事项

- 当前模板和示例默认面向国内短信场景
- 各厂商模板、签名、通道号、模板变量顺序必须和控制台配置保持一致
- `Router` 会缓存已构建 client，不要在高频路径里反复新建 Router
- 如果你只需要一个厂商，就只导入并注册那一个 provider

## 版本

当前库版本见 `version.go`。
## Runtime Notes

- `Router` snapshots provider configs on `NewRouter` and `UpdateConfig`.
- `map[string]any` 配置中的嵌套 map、切片和数组在配置生效时复制。带类型的空配置指针会返回 `ErrInvalidConfig`。
- Built-in providers clone nested template maps and slices before caching route config.
- Concurrent `GetClient` calls for the same logical route share a single in-flight build.
- If route config changes while a client is being built, the stale build result is discarded and the router retries with the latest config.
- Huawei provider treats non-success per-recipient result statuses as send failures.

## Custom Provider Notes

If your custom provider config contains nested `map` or `slice` fields, implement:

```go
type ProviderConfigCloner interface {
    CloneSMSProviderConfig() any
}
```

This allows the router to keep an immutable runtime snapshot of provider config values.
