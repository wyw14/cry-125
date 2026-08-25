基于 Go 实现的 CavernAir 项目，一款压缩空气储能盐穴联控服务，协调充放气、井口流路与压力安全状态。

服务使用本地文件保存事件与快照，通过 JSON API 暴露盐穴、会话、井口、管汇、压力包络和紧急放空状态。

运行 `go run ./cmd/cavernair` 启动服务，默认监听 `127.0.0.1:21225`，可通过 `CAVERNAIR_ADDR` 和 `CAVERNAIR_DATA_DIR` 覆盖监听地址与数据目录。
