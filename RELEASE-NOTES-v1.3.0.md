# JT-Simulate v1.3.0 发布说明（Releases 填写文案）

> 标签（Tag）：`v1.3.0`　｜　标题（Release title）：`v1.3.0 · 国标对齐与安全加固 —— 76 项深度审计修复`
> 附件（Attach binaries）：上传 `release/` 目录下 5 个 zip 与对应 `.sha256` 校验文件

---

## ✨ 重磅新特性

- **内置本地演示平台（零依赖上手）**：无需安装任何外部平台，打开软件在仪表盘点击「一键体验完整闭环」，自动拉起内置演示端 + 创建示例设备 + 上报位置，30 秒跑通「模拟车 → 发位置 → 看报文」全流程。
- **独立 JT/T 809 下级平台仿真器**：主链路登录(0x1001)、连接保持(0x1005)、定位上报(0x1205)、报警(0x1300)，不再伪装成 808 报文。
- **设备管理效率三件套**：批量生成（手机号 big.Int 递增）、复选框批量启停/删除、关键字搜索；目标地址收藏（config.yaml `targets[]`）+ 一键 TCP 测通。
- **抓包级消息监控**：暂停滚屏、上行/下行与关键字筛选、点击报文弹出解析详情、500 条环形缓存、断线自动重连、导出 JSON 抓包日志。
- **压测全面升级**：停止按钮 + 3 档预设（冒烟/联调/高并发）+ 实时 QPS/延迟指标 + 风险预估提醒；建连延迟采样首次可用。
- **协议知识库上线**：`GET /api/v1/knowledge/protocols` 提供七大协议要点速查。

## 🔧 协议与国标对齐（14 项，最关键）

| 修复 | 说明 |
|---|---|
| 808-2019 版本标识位 | Bit 14 (0x4000)，此前误用 Bit 15 |
| 808-2019 手机号 | BCD[10]（20 位），头长 17 字节，此前整体错位 4 字节 |
| 808-2019 注册报文 | 制造商 11B / 型号 30B / 终端 ID 30B，无牌车 VIN 支持 |
| 808-2019 鉴权 | 补鉴权码长度字节 + IMEI(15B) + 软件版本(20B) |
| 0x0200 报警位 | 紧急/超速/疲劳按表 18 标准映射（uint32） |
| 消息 ID 常量表 | 0x8003=补传分包、0x8400=电话回拨、0x0900=透传等逐条校对 |
| GB/T 32960 | 时间改 6 字节二进制（此前 2026 年错编为 2038）、登入/实时/位置/整车结构 100% 对齐国标 |
| JT/T 809 | CRC-16/CCITT-FALSE (0xFFFF) + UTC 秒时间戳 + 版本检测重建 |
| JT/T 1078 | 0x9101 补 ServerIP/TCP/UDP 端口、0x9102 补至 4 字节 |
| 905/1045/1253 | 中文 GBK 编码、经纬度半球符号保留、长度溢出检查 |
| Golden Vectors | 新增国标字节级对照测试（CRC 0x29B1 校验值、GBK 0xBEA9、二进制时间等） |

## 🔒 安全加固（8 项）

- CORS 严格白名单（不再反射任意 Origin），WebSocket CheckOrigin 校验 + 上行 4KB 限制
- 服务模式未配置 `JT_SIMULATE_TOKEN` 时生成一次性随机令牌（不再有公开弱默认 token，日志不回显）
- `?token=` 查询参数仅限 WebSocket 握手；URL 中的 token 立即从地址栏清除
- HTTP Server 读写/空闲超时；Docker 镜像以非 root 用户运行
- 前端 XSS 全面修复：HTML 转义补齐引号、textContent 注入、事件委托替代内联 onclick 拼接
- 目标地址 host:port 校验，防内网扫描滥用

## 🐞 稳定性修复（12 项）

- HTTPS 下监控 WebSocket 100% 连不上的 URL 拼接 Bug
- 场景 send/location/wait 从「假执行」改为真实发包并等待平台应答
- 设备文件损坏时不再用坏数据覆盖唯一备份（`.corrupt.<时间戳>` 留档）
- 轨迹回放重复点停止不再 panic；Fuzzer 生成合法 hex 并捕获解码器 panic
- 压测/场景停止竞态消除（done channel 等待清理）；在线数 CAS 扣减不再出现负数
- 赤道/本初子午线坐标、极点除零、并发写超时、重连指数退避
- 默认车牌「京A12345」乱码修复

## ⚡ 性能优化（8 项）

- 0 个监控客户端时广播零解码开销；WebSocket 单次预序列化（N 客户端不再 N 次 marshal）
- 轨迹列表读取 `.meta.json` 轻量索引（此前每次刷新全量解析 20MB 文件）
- 压测可取消爬坡、并发池关闭、延迟采样；串行 Sleep 120 秒启动瓶颈消除
- 接收缓冲 sync.Pool 复用 + 原地滑动（万级连接内存大幅下降）
- 设备持久化紧凑 JSON + 防抖 10s maxWait 兜底
- 标签页隐藏自动暂停轮询；监控 DOM 上限保护

## 📦 下载

| 文件 | 平台 | 用法 |
|---|---|---|
| `jt-simulate-1.3.0-windows-amd64.zip` | Windows 10/11 x64 | 解压双击 `jt-simulate.exe`（桌面应用） |
| `jt-simulate-1.3.0-linux-amd64.zip` | Linux x64 | `./jt-simulate serve -c configs/config.yaml` |
| `jt-simulate-1.3.0-linux-arm64.zip` | Linux ARM64（飞腾/鲲鹏） | 同上 |
| `jt-simulate-1.3.0-darwin-amd64.zip` | macOS Intel | 同上 |
| `jt-simulate-1.3.0-darwin-arm64.zip` | macOS Apple Silicon | 同上 |

SHA256 校验见同名 `.sha256` 文件。服务模式启动后浏览器打开 `http://localhost:8095`。

## ⚠️ 升级说明

- 协议编解码修复改变了 808-2019/32960/809 报文字节布局，**与旧版本产物不兼容**，联调双方请同步升级。
- 服务模式请显式设置 `JT_SIMULATE_TOKEN`；未设置时每次启动生成随机令牌。
- 设备仿真请选择 JT/T 808、JT/T 809 或 GB/T 32960；1078/905/1045/1253 当前支持编解码与合规检查，仿真层暂未开放（界面已明确提示）。

**Full Changelog**: https://github.com/suoten/JT-Simulate/compare/v1.2.2...v1.3.0
