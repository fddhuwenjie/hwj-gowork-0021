# 部署说明

本项目提供标准 Docker 环境，镜像中保留完整源码和 Go 工具链。

构建 amd64 镜像：

```bash
./build_docker.sh ocean-buoy-drift:local linux/amd64
```

构建 arm64 镜像：

```bash
./build_docker.sh ocean-buoy-drift:local-arm64 linux/arm64
```

进入离线容器验证：

```bash
docker run --rm --network none ocean-buoy-drift:local go test ./...
```

启动服务时可在容器内执行 `go run ./cmd/buoy-drift-service`，默认监听 `8080` 端口。
