# Prometheus Stack

基于 Docker Compose 一键部署的轻量级服务器监控告警栈：**Prometheus + Grafana + Alertmanager + Node Exporter + 自定义 Go Exporter**。

适合个人 Linux 主机的资源监控、学习可观测性体系，以及作为运维/后端项目的实战练手仓库。

> **当前演进版本**：已移除 `node-a`/`node-b` 模拟容器，改为监控 3 台真实 CentOS 虚机（`node1/2/3:9100`）与真实 Go 业务服务 [ClipLoop](https://github.com/88bo11/ClipLoop)（`192.168.229.11:8902`），告警聚焦业务 SLO（5xx 错误率、Redis 降级率、降级兜底失效），并配合 [ops-v2](https://github.com/88bo11/ops-v2) 的 healer 做自动重启恢复。三节点主机看板通过 Grafana provisioning 自动加载（`grafana/dashboards/multi-node.json`）。除了集成社区标准组件，本项目还独立开发了一个基于 Go 标准库的自定义 Exporter，负责进程存活、端口监听、时间同步、磁盘使用率等巡检类指标。

## 架构概览

```
                    +------------------+
                    |   Node Exporter  |  <- 采集主机 CPU/内存/磁盘/网络指标
                    |  (host:9100)     |
                    +--------+---------+
                             | pull (每15s)
                             v
+---------------+     +------------------+      +-----------------+
|    Grafana    |<----|    Prometheus    |----->|  Alertmanager   |
|  可视化看板    |查询 |  指标存储+告警规则 | 推送 |  告警去重/路由   |
|  (host:3000)  |     |   (host:9090)    |      |  (host:9093)    |
+---------------+     +------------------+      +-----------------+
       ^                    ^        ^
       | pull               | pull   | pull (每15s)
       |             +------+------+  +-------------------+
       |             | Ops Exporter|  | 3 台 VM 的 9100   |
       |             | (host:9105) |  | + ClipLoop 8902    |
       |             +-------------+  +-------------------+
```

- **Node Exporter**：暴露主机硬件与系统指标（`/metrics`），`pid: host` 直接共享宿主机 PID namespace
- **三节点主机与业务目标**：通过 `targets/nodes.json`（`file_sd_configs`）动态下发，包含 node1/2/3 的 `:9100` 与 ClipLoop 的 `:8902`
- **Ops Exporter**：自研 Go Exporter，暴露巡检类指标（磁盘使用率、nginx 进程、80 端口、NTP 同步）
- **Prometheus**：定时拉取指标、存储时序数据、按规则判定告警
- **Grafana**：可视化看板，通过 PromQL 查询 Prometheus
- **Alertmanager**：接收 Prometheus 推送的告警，负责分组、抑制、静默与通知

## 目录结构

```
prometheus-grafana-monitor/
├── docker-compose.yml          # 服务编排：5 个监控容器及端口/数据卷/挂载
├── prometheus/
│   ├── prometheus.yml          # Prometheus 主配置：抓取目标、规则文件路径
│   └── alert_rules.yml         # 告警规则：实例存活、CPU 与 ClipLoop 业务 SLO
├── alertmanager/
│   └── alertmanager.yml        # 告警路由：去重、分组、通知渠道
├── targets/
│   └── nodes.json              # file_sd 动态抓取目标列表
├── exporter/                   # 自定义 Go Exporter 源码
│   ├── Dockerfile              # 多阶段构建镜像（Go 编译 -> 精简运行镜像）
│   ├── go.mod                  # Go 模块依赖（仅用标准库）
│   ├── main.go                 # HTTP 服务与指标输出框架
│   └── metrics.go              # 采集逻辑：磁盘/进程/端口/时间同步
├── .github/workflows/ci.yml    # CI：go build + go vet
└── README.md
```

## 快速开始

### 1. 环境准备

安装 Docker（含 Compose 插件）：

```bash
curl -fsSL https://get.docker.com | sh
sudo systemctl start docker && sudo systemctl enable docker
docker compose version   # 验证安装
```

国内拉取镜像建议配置加速器（`/etc/docker/daemon.json`），源时效性强，失效就换：

```json
{
  "registry-mirrors": ["https://docker.1ms.run", "https://dockerproxy.net"]
}
```

免 sudo 使用 Docker（可选但推荐）：

```bash
sudo usermod -aG docker $USER
# 注销重新登录（或关闭终端重开）后生效
groups   # 输出中包含 docker 即生效
```

### 2. 启动

项目包含需要本地编译的自定义 Go Exporter（`build: ./exporter`），首次或修改 Go 代码后启动需带 `--build`：

```bash
git clone git@github.com:88bo11/prometheus-grafana-monitor.git
cd prometheus-grafana-monitor
docker compose config --quiet       # 语法校验，无声即 OK
docker compose build --no-cache ops-exporter
docker compose up -d --force-recreate
docker compose ps                   # 7 个容器均为 Up 即成功
```

> 只修改挂载的配置文件（如 `prometheus.yml`）时无需 `--build`，`docker compose restart <服务名>` 即可生效；改了 `exporter/` 下的 Go 代码或 `Dockerfile` 才必须重新 build 镜像。

### 3. 访问服务

| 服务 | 地址 | 说明 |
|------|------|------|
| Prometheus | http://localhost:9090 | Status -> Targets 确认全部 UP |
| Grafana | http://localhost:3000 | 初始账号 admin / admin |
| Alertmanager | http://localhost:9093 | 查看当前告警与静默规则 |
| Node Exporter | http://localhost:9100/metrics | 原始主机指标文本 |
| Ops Exporter | http://localhost:9105/metrics | 自定义巡检指标文本 |

### 4. 导入 Grafana 看板

1. 登录 Grafana -> **Connections -> Data sources -> Add data source -> Prometheus**
2. URL 填 `http://prometheus:9090`（容器网络用服务名），点击 **Save & test**
3. **Dashboards -> New -> Import**，输入看板 ID **1860**（Node Exporter Full），选择刚建的数据源
4. 巡检指标建议：磁盘使用率用 Gauge（70 黄 / 85 红阈值），三个存活类用 Stat（0 红 / 1 绿），Legend 填 `{{instance}}`

## Ops Exporter 指标说明

`exporter/` 使用纯 Go 标准库（`net/http` + `syscall` + UDP）实现，不依赖任何第三方监控库，暴露 4 个 gauge：

| 指标 | 含义 | 实现方式 |
|------|------|----------|
| `disk_usage_percent` | 宿主机根分区使用率 | `Statfs("/host/rootfs")`，容器内 `Statfs("/")` 只能看到自己的 overlay |
| `nginx_process_up` | nginx 进程存活 | 扫描 `/host/proc/*/comm` |
| `port_80_up` | 80 端口是否 LISTEN | 解析 `/host/proc/1/net/tcp{,6}`，st=`0A` 即监听 |
| `time_sync_ok` | NTP 时间同步（偏差<5s） | 主动发 SNTP 探测包到 NTP 服务器并比对本机时钟 |

容器里要"看到"宿主机，`docker-compose.yml` 给 ops-exporter 配了：

```yaml
pid: host                   # 共享宿主机 PID namespace
volumes:
  - /proc:/host/proc:ro     # 进程列表
  - /:/host/rootfs:ro       # 磁盘统计
```

两个踩过的坑，记录在此：

1. **`/proc/net/tcp` 按"读取者的 netns"动态生成**。容器直读挂载的 `/host/proc/net/tcp` 只能看到自己 netns 的连接表，宿主机端口看不见；改读 `/host/proc/1/net/tcp`（1 号进程在宿主机 netns）才能拿到真实监听表。Node Exporter 启动即 panic 的 `readlink /host/proc/self: no such file or directory` 也是同类问题：`pid: host` 下容器自己的 `/proc` 就是宿主机 procfs，不必再 bind mount 一份。
2. **WSL2 里 systemd-timesyncd 永远不启动**。`systemd-detect-virt` 把 WSL 归为容器，`ConditionVirtualization=!container` 永不满足，不会留下 `/run/systemd/timesync/synchronized` 标记文件。所以时间同步检测做成主动 SNTP 探测，环境无关，哪里都能跑。

## 核心配置说明

### 抓取配置（prometheus/prometheus.yml）

```yaml
scrape_configs:
  - job_name: "prometheus"
    static_configs:
      - targets: ["localhost:9090"]        # 自监控
  - job_name: "nodes"
    file_sd_configs:                       # 目标列表外置到 targets/nodes.json
      - files: ["/etc/prometheus/targets/*.json"]
        refresh_interval: 30s              # 目标变更 30s 内自动感知
```

`targets/nodes.json` 示例（容器网络内直接用服务名）：

```json
[
  { "targets": ["192.168.229.11:8902"], "labels": { "env": "vm", "service": "cliploop" } },
  { "targets": ["node-exporter:9100"], "labels": { "env": "wsl" } },
  { "targets": ["ops-exporter:9105"], "labels": { "env": "wsl" } }
]
```

### 告警规则（prometheus/alert_rules.yml）

```yaml
- alert: InstanceDown        # 实例宕机
  expr: up == 0
  for: 1m
- alert: HighCpuUsage        # CPU 超 80%
  expr: 100 - (avg by(instance) (irate(node_cpu_seconds_total{mode="idle"}[2m])) * 100) > 80
  for: 2m
- alert: NginxDown           # nginx 进程消失
  expr: nginx_process_up == 0
  for: 1m
- alert: Port80Down          # 80 端口未监听
  expr: port_80_up == 0
  for: 1m
- alert: TimeSyncLost        # NTP 同步失败
  expr: time_sync_ok == 0
  for: 10m
- alert: DiskUsageHigh       # 磁盘超 85%
  expr: disk_usage_percent > 85
  for: 5m
```

`for` 表示指标持续满足条件才真正触发，避免瞬时毛刺误报。

### 告警路由（alertmanager/alertmanager.yml）

```yaml
route:
  group_by: ["alertname"]     # 同名告警合并成一条通知
  group_wait: 30s             # 等 30s 再发，攒齐同类告警
  group_interval: 5m          # 同组告警发送间隔
  repeat_interval: 4h         # 未恢复每 4 小时重复提醒
receivers:
  - name: 'webhook'           # 接钉钉/飞书/企业微信机器人，或 webhook.site 临时地址先测通
    webhook_configs:
      - url: 'https://your-webhook-url-here'
        send_resolved: true   # 恢复时也发通知
```

## YAML 语法速查

本项目所有配置均为 YAML，核心规则只有三条：

1. **键值对**：`key: value`，冒号后必须有空格
2. **缩进表层级**：只能用空格，禁止 Tab；同层级空格数必须一致
3. **列表**：用 `- ` 开头，同一列表项左对齐

```yaml
server:
  port: 9090        # 缩进 2 空格，表示 port 属于 server
targets:
  - node-exporter:9100   # 列表项 1
  - prometheus:9090      # 列表项 2
```

## 常见问题（FAQ）

### Q1: `permission denied ... docker.sock`

普通用户没有操作 Docker 守护进程的权限。将用户加入 docker 组并**重新登录**：

```bash
sudo usermod -aG docker $USER
# 关闭终端重开（组的变更必须重新登录会话才加载）
groups   # 确认输出包含 docker
```

> 临时救急可用 `sudo docker compose up -d`，但数据卷属主会变成 root，最终仍建议按上面彻底解决。

### Q2: `dial tcp: lookup xxx: no such host` / 镜像拉取失败

镜像加速器失效。先用 `curl -sS -m 5 -o /dev/null -w '%{http_code}\n' https://<源域名>/v2/` 探测（200/401/403 都算活着），替换 `/etc/docker/daemon.json` 的 `registry-mirrors` 后重启 Docker。Docker Desktop 在 Settings -> Docker Engine 里改。

### Q3: `the attribute version is obsolete`

Docker Compose V2 已不需要文件顶部的 `version: '3.8'` 声明，删除该行即可消除警告。

### Q4: node-exporter 启动即 panic `failed to open /proc/self`

`pid: host` 下容器自己的 `/proc` 就是宿主机 procfs，不需要也不应该再挂载一份 `/proc`（bind mount 的 procfs 会导致 `readlink /host/proc/self` 报 no such file）。正确写法：

```yaml
node-exporter:
  pid: host
  volumes:
    - /:/rootfs:ro
  command:
    - '--path.rootfs=/rootfs'
    - '--collector.filesystem.mount-points-exclude=^/(sys|proc|dev|host|etc)($$|/)'
```

> `command` 里的 `$$` 是 Compose 的转义写法（单个 `$` 会被当作变量），不要写成单个 `$`。在 WSL2 / Docker Desktop 下采到的部分指标来自其 VM，本地学习演示不影响使用。

### Q5: 容器内修改了 Go 代码但指标没变

改 `exporter/` 下源码后必须重建镜像，且注意 Compose 构建缓存：

```bash
docker compose build --no-cache ops-exporter
docker compose up -d --force-recreate ops-exporter
```

另外检查 `COPY . .` 是否把旧二进制也拷了进去（本仓库已用 `.gitignore` 排除编译产物）。

### Q6: 想停止 / 彻底清理

```bash
docker compose down            # 停止并删除容器（保留数据卷）
docker compose down -v         # 连数据卷一起删除（Grafana 配置会丢失）
docker compose logs -f prometheus   # 跟踪查看某服务日志
```

## 后续路线图

- [ ] Alertmanager 接入钉钉 / 邮件 / Webhook 真实通知渠道
- [ ] Prometheus 数据持久化 Volume 与保留策略调优
- [ ] 用 cAdvisor 补充容器级监控
- [ ] 自定义 Exporter 引入 `prometheus/client_golang`，支持 Counter/Histogram 等更复杂指标
- [ ] 增加 Blackbox Exporter 做 HTTP 拨测告警
- [ ] Ops Exporter 的进程名 / 端口做成可配置参数，而不是写死 nginx 和 80
