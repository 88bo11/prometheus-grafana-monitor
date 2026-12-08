
# Prometheus Stack

基于 Docker Compose 一键部署的轻量级服务器监控告警栈：**Prometheus + Grafana + Alertmanager + Node Exporter**。

适合个人 Linux 主机的资源监控、学习可观测性体系，以及作为运维/后端项目的实战练手仓库。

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
|  (host:3000)  |     |   (host:9090)    |      |   (host:9093)   |
+---------------+     +------------------+      +-----------------+
```

- **Node Exporter**：暴露主机硬件与系统指标（`/metrics`）
- **Prometheus**：定时拉取指标、存储时序数据、按规则判定告警
- **Grafana**：可视化看板，通过 PromQL 查询 Prometheus
- **Alertmanager**：接收 Prometheus 推送的告警，负责分组、抑制、静默与通知

## 目录结构

```
prometheus-stack/
├── docker-compose.yml          # 服务编排：定义 4 个容器及端口/数据卷/网络
├── prometheus/
│   ├── prometheus.yml          # Prometheus 主配置：抓取目标、规则文件路径
│   └── alert_rules.yml         # 告警规则：CPU 高、内存高、节点宕机等
├── alertmanager/
│   └── alertmanager.yml        # 告警路由：去重、分组、通知渠道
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

配置国内镜像加速器（否则拉取镜像可能超时）：

```bash
sudo tee /etc/docker/daemon.json << 'JSON'
{
  "registry-mirrors": [
    "https://docker.1ms.run",
    "https://docker.xuanyuan.me"
  ]
}
JSON
sudo systemctl restart docker
```

> 镜像加速源为第三方公益服务，时效性强。如全部失效，可在 Docker 的代理设置中配置本地代理，或自行寻找可用源替换。

免 sudo 使用 Docker（可选但推荐）：

```bash
sudo usermod -aG docker $USER
# 注销重新登录（或关闭终端重开）后生效
groups   # 输出中包含 docker 即生效
```

### 2. 启动

```bash
git clone <你的仓库地址>
cd prometheus-stack
docker compose up -d
docker compose ps        # 4 个容器均为 Up 即成功
```

### 3. 访问服务

| 服务 | 地址 | 说明 |
|------|------|------|
| Prometheus | http://localhost:9090 | Status -> Targets 确认全部 UP |
| Grafana | http://localhost:3000 | 初始账号 admin / admin |
| Alertmanager | http://localhost:9093 | 查看当前告警与静默规则 |
| Node Exporter | http://localhost:9100/metrics | 原始指标文本 |

### 4. 导入 Grafana 看板

1. 登录 Grafana -> **Connections -> Data sources -> Add data source -> Prometheus**
2. URL 填 `http://prometheus:9090`，点击 **Save & test**
3. **Dashboards -> New -> Import**，输入看板 ID **1860**（Node Exporter Full）
4. 选择刚才的 Prometheus 数据源，Import

稍等片刻即可看到 CPU / 内存 / 磁盘 / 网络的实时曲线。

## 核心配置说明

### 抓取配置（prometheus/prometheus.yml）

```yaml
scrape_configs:
  - job_name: "node"
    static_configs:
      - targets: ["node-exporter:9100"]   # 容器内网络直接用服务名
```

### 告警规则（prometheus/alert_rules.yml）

```yaml
groups:
  - name: host-alerts
    rules:
      - alert: HostHighCpuLoad
        expr: 100 - (avg(rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100) > 80
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "CPU 使用率持续超过 80%"
```

`for: 5m` 表示指标持续超标 5 分钟才真正触发告警，避免瞬时毛刺误报。

### 告警路由（alertmanager/alertmanager.yml）

```yaml
route:
  receiver: default
  group_by: ["alertname"]     # 同名告警合并成一条通知
  group_wait: 30s             # 等 30s 再发，攒齐同类告警
  repeat_interval: 4h         # 未解决的告警每 4 小时重复提醒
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

配置的镜像加速源已失效。测试可用源并替换 `/etc/docker/daemon.json` 中的 `registry-mirrors`，然后 `sudo systemctl restart docker`。

### Q3: `the attribute version is obsolete`

Docker Compose V2 已不需要文件顶部的 `version: '3.8'` 声明，删除该行即可消除警告。

### Q4: 想停止 / 彻底清理

```bash
docker compose down            # 停止并删除容器（保留数据卷）
docker compose down -v         # 连数据卷一起删除（Grafana 配置会丢失）
docker compose logs -f prometheus   # 跟踪查看某服务日志
```

## 后续路线图

- [ ] Alertmanager 接入钉钉 / 邮件 / Webhook 通知
- [ ] 用 cAdvisor 补充容器级监控
- [ ] Prometheus 数据持久化与保留策略调优
- [ ] 增加 Blackbox Exporter 做 HTTP 拨测告警