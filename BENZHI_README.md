# 本质评测环境说明

## 项目

- 项目编号：`hwj-gowork-0021`
- 项目名称：海洋浮标传感器漂移复核服务
- 项目说明：海洋浮标传感器漂移复核服务，采用标准库 HTTP JSON 接口和内存存储的中等偏下 Go 项目

## 固定环境

- Go toolchain：`go1.26.5`
- go.mod language version：`go 1.21`
- GOTOOLCHAIN：`local`
- 支持平台：`linux/amd64`、`linux/arm64`
- Docker 基础镜像：`golang:1.26.5-bookworm`
- Docker manifest：`golang@sha256:53eeac89074db483fdf0ab3be1df32bf6e47562263d2d0d6baa7f26acb4957dd`

## 构建

```bash
./build_benzhi_docker.sh hwj-gowork-0021:benzhi-amd64 linux/amd64
./build_benzhi_docker.sh hwj-gowork-0021:benzhi-arm64 linux/arm64
```

## 运行

```bash
docker run --rm -it --network none hwj-gowork-0021:benzhi-amd64 bash
```

## 容器内验证

```bash
go version
go env GOTOOLCHAIN GOPROXY GOMODCACHE GOCACHE
go test ./...
go vet ./...
go build ./...
```

---

# 项目 README 同步内容

# 海洋浮标传感器漂移复核服务

这是一个使用 Go 标准库实现的海洋浮标传感器漂移复核服务，提供浮标与传感器登记、参考测量录入、现场测量录入、漂移计算、复核确认以及按阈值查询待校准传感器等能力。

## 功能特性

- **浮标登记**：登记海洋浮标的基本信息。
- **传感器登记**：登记属于某个浮标的传感器，包含量程、单位和漂移阈值。
- **参考测量录入**：为传感器录入参考测量值及时间。
- **现场测量录入**：为传感器录入现场测量值及时间，自动与最近参考测量计算漂移，超过阈值时传感器进入待校准状态。
- **复核确认**：对现场测量进行复核，每个现场测量只能复核一次。
- **传感器校准**：完成校准后将传感器状态恢复为正常，旧超限记录保留但不影响当前状态。
- **按阈值查询待校准传感器**：查询漂移值超过指定阈值的待校准传感器。

## 技术栈

- Go 1.21+
- 标准库 `net/http`、`encoding/json`、`sync`
- 内存存储，支持并发访问
- 可注入时钟，便于测试

## 项目结构

```
.
├── cmd
│   └── buoy-drift-service
│       └── main.go
├── internal
│   ├── model
│   │   └── types.go
│   ├── store
│   │   ├── memory.go
│   │   └── memory_test.go
│   ├── service
│   │   ├── service.go
│   │   └── service_test.go
│   └── httpapi
│       ├── handler.go
│       └── handler_test.go
├── go.mod
└── README.md
```

## 快速开始

### 运行服务

```bash
go run ./cmd/buoy-drift-service
```

服务默认监听 `:8080`。

### 示例请求

#### 登记浮标

```bash
curl -X POST http://localhost:8080/buoys \
  -H "Content-Type: application/json" \
  -d '{"id":"buoy-1","name":"黄海一号","latitude":36.05,"longitude":120.25}'
```

#### 登记传感器

```bash
curl -X POST http://localhost:8080/sensors \
  -H "Content-Type: application/json" \
  -d '{"id":"sensor-1","buoy_id":"buoy-1","range":"0-35","unit":"°C","threshold":0.5}'
```

#### 录入参考测量

```bash
curl -X POST http://localhost:8080/sensors/sensor-1/reference-measurements \
  -H "Content-Type: application/json" \
  -d '{"value":20.0,"time":"2025-01-01T00:00:00Z"}'
```

#### 录入现场测量

```bash
curl -X POST http://localhost:8080/sensors/sensor-1/field-measurements \
  -H "Content-Type: application/json" \
  -d '{"value":20.8,"time":"2025-01-02T00:00:00Z"}'
```

#### 复核现场测量

```bash
curl -X POST http://localhost:8080/field-measurements/{field_measurement_id}/review \
  -H "Content-Type: application/json" \
  -d '{"reviewer":"张工"}'
```

#### 校准传感器

```bash
curl -X POST http://localhost:8080/sensors/sensor-1/calibrate
```

#### 查询待校准传感器（阈值 0.5）

```bash
curl "http://localhost:8080/sensors/pending?threshold=0.5"
```

## 测试

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

所有测试均使用内存存储和固定时钟，无外部依赖。

## 设计说明

- **状态管理**：传感器状态只有 `normal`（正常）和 `pending_calibration`（待校准）两种。当漂移超过阈值时，自动切换为待校准；完成校准后恢复为正常。
- **参考测量选择**：现场测量自动关联该传感器最近一次（时间最新）的参考测量，并要求现场时间不早于参考时间。
- **漂移计算**：漂移 = |现场测量值 - 参考测量值|，严格超过阈值才算超限。
- **复核唯一性**：每个现场测量记录只能被复核一次，重复复核返回 `409 Conflict`。
- **可注入时钟**：服务内部使用 `Clock` 接口获取当前时间，便于测试时间相关逻辑。
