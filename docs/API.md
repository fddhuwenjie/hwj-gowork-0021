# API 说明

服务使用 JSON 请求和响应，默认监听 `:8080`。

## 主要接口

- `POST /buoys`：登记浮标。
- `POST /sensors`：登记传感器及其量程、单位和漂移阈值。
- `POST /sensors/{id}/reference-measurements`：录入参考测量。
- `POST /sensors/{id}/field-measurements`：录入现场测量并计算漂移。
- `POST /field-measurements/{id}/review`：复核现场测量；重复复核返回冲突。
- `POST /sensors/{id}/calibrate`：完成待校准传感器的校准。
- `GET /sensors/pending?threshold=0.5`：按漂移阈值查询待校准传感器。

时间字段使用 RFC3339 格式。漂移严格大于传感器阈值时才视为超限，现场测量时间不得早于所关联的最新参考测量时间。
