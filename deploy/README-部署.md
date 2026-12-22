# EduCloud 智慧教育资源共享平台 — 部署文档

> 目标部署形态：**单台 Linux 虚拟机 + 单节点 k3s**（轻量 Kubernetes，内置 Traefik Ingress、local-path 存储、ServiceLB）。
> 降级/备选方案：同一套镜像也可用 `deploy/docker-compose.yml` 全容器化运行（见第 6 节，已在本开发环境验证）。
>
> 部署物清单：
> | 路径 | 用途 |
> |---|---|
> | `deploy/Dockerfile.service` / `.minio` / `.nats` / `.web` | 8 个自建镜像构建文件 |
> | `deploy/nginx/default.conf.template` | Web 容器 nginx 配置（静态资源 + `/api` 反代网关） |
> | `deploy/build-images.sh` | 编译 Go 服务 + 前端 + 构建全部镜像 |
> | `deploy/make-bundle.sh` | 导出离线部署包 `dist/bundle/`（镜像 tar + 清单 + 脚本） |
> | `deploy/k8s/` | K8s 清单（kustomize）：命名空间、配置/密钥、中间件、5 服务 + HPA/PDB、Web + NodePort + Ingress |
> | `deploy/k8s/metrics-server/` | metrics-server（独立 kustomization，供 HPA 获取 CPU 指标） |
> | `deploy/install-k3s-offline.sh` | k3s 离线/在线安装脚本 |
> | `deploy/deploy-k3s.sh` | 一键部署脚本（apply 清单 + 自动配置 MinIO 对外地址 + 等待就绪） |
> | `deploy/seed-data.sh` | 通过网关 API 写入演示账号/资源/互动数据（幂等） |
> | `deploy/smoke-test.sh` | 端到端冒烟测试（77 项断言，退出时自动清理测试数据与 Redis 键） |
> | `deploy/stress/`（`baseline.js`/`writes.js`/`ratelimit.js`/`cleanup.sh`） | k6 读/写/限流压测脚本（均带阈值）与压测后清理脚本 |
> | `Makefile`（仓库根目录） | 统一入口：`make build/test/web-build/compose-up/images/seed/smoke/stress-*/k8s-validate/k8s-deploy/bundle/report` |

---

## 1. 环境要求（外部虚拟机）

| 项 | 最低 | 建议 |
|---|---|---|
| CPU | 2 核 | 4 核（HPA 扩容演练更有余量） |
| 内存 | 4 GB | 8 GB |
| 磁盘 | 20 GB | 40 GB（镜像约 1.2 GB + 镜像 tar 约 1.2 GB + PVC 16 GiB 申请量） |
| OS | Linux x86_64，systemd，内核 ≥ 5.4 | Ubuntu 22.04 / CentOS 7+ / Debian 12 |
| 网络 | 能访问内部 Harbor（`harbor.dev.lan`）或使用离线镜像包 | 与开发环境同网段的 `harbor.dev.lan` 可达 |
| 权限 | root / sudo | |

端口占用（需放行或确认空闲）：

| 端口 | 用途 |
|---|---|
| 30080 | Web 前端 + `/api` 网关（NodePort） |
| 30900 | MinIO S3 对外端口（NodePort，浏览器预签名直传/直下用） |
| 6443 | k3s API Server（集群内部用） |
| 80 / 443 | Traefik Ingress（可选，绑 `educloud.local` 时使用） |

> 说明：浏览器开启的页面经 `http://<虚拟机IP>:30080` 访问，前端把 `/api/*` 请求反代到集群内网关；预签名上传/下载 URL 由 resource 服务用 `MINIO_PUBLIC_ENDPOINT=<虚拟机IP>:30900` 生成（脚本自动按节点 IP patch 到 ConfigMap）。

---

## 2. 在开发环境准备离线部署包

```bash
cd /home/zhenghj/myProject

# 1) （源码有改动时）编译并构建 8 个镜像
bash deploy/build-images.sh

# 2) 导出离线包到 dist/bundle/（8 个自建镜像 + mysql/redis/metrics-server 共 11 个 tar）
bash deploy/make-bundle.sh

# 3) 打包 bundle 传输到虚拟机
tar -cf dist/bundle.tar -C dist bundle
# 拷贝 bundle.tar 到虚拟机，例如：
# scp dist/bundle.tar root@<VM_IP>:/opt/
```

`dist/bundle/` 结构：

```
bundle/
├── MANIFEST.txt
├── README-部署.md
├── images/          # 11 个镜像 tar（educloud/*、mysql、redis、metrics-server）
├── k8s/             # K8s 清单（含 metrics-server/ 子目录）
├── scripts/         # deploy-k3s.sh、install-k3s-offline.sh、docker-compose.yml、seed-data.sh、smoke-test.sh
└── k3s-airgap/      # 可选：k3s 二进制 + k3s-airgap-images-amd64.tar.zst + install.sh
```

**k3s 安装包获取**：本开发环境无公网，无法下载 k3s；请在可联网机器下载后放入 `dist/bundle/k3s-airgap/`（或直接拷贝到虚拟机）：

- k3s 二进制：<https://github.com/k3s-io/k3s/releases/download/v1.31.5+k3s1/k3s>
- airgap 镜像：<https://github.com/k3s-io/k3s/releases/download/v1.31.5+k3s1/k3s-airgap-images-amd64.tar.zst>
- 安装脚本：<https://get.k3s.io>（保存为 `install.sh`）

> 若虚拟机可联网，也可以跳过离线包，直接在线安装：`curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server --write-kubeconfig-mode 644" sh -`。

---

## 3. 在虚拟机上安装 k3s（单节点）

```bash
# 解压离线包
cd /opt && tar -xf bundle.tar && cd bundle

# 安装 k3s（离线包方式；若 k3s-airgap/ 为空且可联网则使用在线方式）
sudo bash scripts/install-k3s-offline.sh /opt/bundle

# 验证
sudo k3s kubectl get nodes -o wide      # STATUS=Ready
# 如需普通用户免 sudo 使用 kubectl：
mkdir -p ~/.kube && sudo cp /etc/rancher/k3s/k3s.yaml ~/.kube/config && sudo chown $USER ~/.kube/config
```

### 3.1 Harbor 证书信任（仅当 k3s 从 Harbor 拉取镜像时需要）

`harbor.dev.lan` 使用自签证书（CN=harbor.dev.lan，有效期至 2034）。k3s 的 containerd 不会读系统 CA，需通过 `registries.yaml` 指定：

```bash
# 1) 从 Harbor 获取证书（开发环境可执行同样命令得到相同证书）
echo | openssl s_client -connect harbor.dev.lan:443 -servername harbor.dev.lan 2>/dev/null \
  | openssl x509 -outform PEM | sudo tee /etc/rancher/k3s/harbor-ca.crt >/dev/null

# 2) 配置 containerd 镜像仓库
sudo tee /etc/rancher/k3s/registries.yaml >/dev/null <<'EOF'
mirrors:
  harbor.dev.lan:
    endpoint:
      - "https://harbor.dev.lan"
configs:
  "harbor.dev.lan":
    tls:
      ca_file: /etc/rancher/k3s/harbor-ca.crt
EOF

# 3) 重启 k3s 使配置生效
sudo systemctl restart k3s
```

> 若虚拟机所在网络无法直连 `harbor.dev.lan`（DNS 解析不到/不通），请使用**离线镜像包**（第 4.1 步）导入全部镜像，无需访问 Harbor。

---

## 4. 导入镜像并部署

### 4.1 导入镜像（二选一）

**A. 离线导入（推荐，不依赖 Harbor）**

```bash
cd /opt/bundle
for f in images/*.tar; do
  echo "==> $f"
  sudo k3s ctr images import "$f"
done
```

**B. 直接拉取 Harbor 镜像**

全部镜像都在 `images/*.tar` 中已按原名保存；其中 `educloud/*:latest` 是本项目自建镜像，Harbor 匿名只读账号无推送权限，若 Harbor 中没有 `educloud/*` 仓库则必须走 A 方式离线导入；`mysql`/`redis`/`metrics-server` 可确认 Harbor 中已有后直接拉取。

### 4.2 一键部署

```bash
cd /opt/bundle
sudo bash scripts/deploy-k3s.sh --seed
```

脚本按以下顺序执行（也可手动逐步执行）：

1. `kubectl apply -k k8s/` — 创建命名空间 `educloud`、ConfigMap/Secret、MySQL/Redis/MinIO/NATS、5 个微服务（各 2 副本，含 HPA/PDB/探针/反亲和）、Web（2 副本 + NodePort 30080 + Ingress）。
2. 取节点 InternalIP，将 ConfigMap `educloud-config` 的 `MINIO_PUBLIC_ENDPOINT` patch 为 `<节点IP>:30900`，并 `rollout restart deployment/resource`。
3. `kubectl apply -k k8s/metrics-server/` — 安装 metrics-server（kube-system），HPA 依赖它读取 CPU 使用率。
4. 等待各 Deployment/StatefulSet rollout 完成。
5. `--seed` 时执行 `seed-data.sh` 写入演示数据。

> 手动执行版：
> ```bash
> kubectl apply -k k8s/
> kubectl -n educloud patch configmap educloud-config --type merge \
>   -p '{"data":{"MINIO_PUBLIC_ENDPOINT":"<节点IP>:30900"}}'
> kubectl -n educloud rollout restart deployment/resource
> kubectl apply -k k8s/metrics-server/
> kubectl -n educloud get deploy,sts,svc,hpa,pdb,pods -o wide
> GATEWAY=http://<节点IP>:30080 bash scripts/seed-data.sh
> ```

---

## 5. 验证

```bash
# 1) Pod 全部 Running/Ready；HPA 显示 TARGETS 非 <unknown>
sudo k3s kubectl -n educloud get pods -o wide
sudo k3s kubectl -n educloud get hpa
# 若 TARGETS 为 <unknown>：等待 1~2 分钟让 metrics-server 采集，或检查
#   kubectl -n kube-system logs deploy/metrics-server
#   kubectl top pods -n educloud

# 2) 端到端冒烟测试（77 项：注册登录/上传预签名/参数与对象键校验/审核状态机/通知去重/检索/下载/收藏/评论/禁用用户 token 失效/管理员保护/账号自助改密改资料/在线预览/健康聚合与 TraceId/登录专项限流/探针等）
GATEWAY=http://<节点IP>:30080 bash scripts/smoke-test.sh

# 3) 浏览器访问
#    http://<节点IP>:30080
#    演示账号：admin / admin123（管理员）；demo_teacher_wang / demo123456；demo_student_chen / demo123456
#    可选 Ingress：在客户端 hosts 加 "<节点IP> educloud.local"，访问 http://educloud.local/
```

预期核心对象：
- 命名空间 `educloud` 内（共 42 个对象）：Namespace、ConfigMap、Secret 各 1；3 个 StatefulSet（mysql/redis/minio）；7 个 Deployment（gateway/auth/resource/search/notification/web/nats，其中 5 个业务服务与 web 各 2 副本）；11 个 Service（含 NodePort web 30080、minio-external 30900）；5 个 HPA；1 个 PDB；1 个 Ingress；11 个 NetworkPolicy（1 个默认拒绝入站 + 10 个按服务最小放行）。metrics-server 独立 8 个对象。

---

## 6. 备选方案：全容器化 Docker Compose（单机降级）

不需要 k3s 时，同一套镜像可用 compose 直接运行（更简单，无 HPA，但同样完成容器化与微服务编排）：

```bash
# 导入镜像（若未在离线包，可在 bundle 目录执行）
for f in images/*.tar; do docker load -i "$f"; done

cd /opt/bundle/scripts
# 设置浏览器可达的 MinIO 地址（默认 127.0.0.1:9000，远程访问需改为虚拟机 IP）
export MINIO_PUBLIC_ENDPOINT=<VM_IP>:9000
docker compose -f docker-compose.yml up -d
docker compose -f docker-compose.yml ps

GATEWAY=http://<VM_IP>:8088 bash smoke-test.sh
```

访问：Web `http://<VM_IP>:8088`，API `http://<VM_IP>:8080/api/v1`，MinIO 控制台 `http://<VM_IP>:9001`（minioadmin/minioadmin）。

> 开发环境已验证：compose 全容器化（mysql/redis/minio/nats/5 服务/web 共 10 容器，业务容器已换为非 root 镜像）启动正常，冒烟 77/77 通过（`GATEWAY=http://127.0.0.1:8088`）；`go test ./...` 单元测试（cache/jwtutil/middleware/storage/resource）全部通过。
> 压测后请执行 `bash scripts/stress/cleanup.sh`（compose 环境，重置演示统计用 `RESET_COUNTS=1`）清理压测评论与收藏。
> 压测脚本：`baseline.js`（读混合 150 req/s）、`writes.js`（写路径 40 req/s）、`ratelimit.js`（限流验证 300 req/s，统计 200/429 计数）。

---

## 7. 配置说明与生产注意

- **Secret**（`deploy/k8s/01-config.yaml`）：`JWT_SECRET=educloud-prod-change-me`、`MYSQL_ROOT_PASSWORD=educloud123`、`MINIO_ACCESS_KEY/SECRET_KEY=minioadmin` 均为演示值，生产应替换并改用外部密钥管理（KMS / SealedSecret 等）。
- **副本数与 HPA**（`deploy/k8s/03-services.yaml`）：
  | 服务 | 初始/最小副本 | 最大副本 | CPU 目标 |
  |---|---|---|---|
  | gateway | 2 | 6 | 60% |
  | auth | 2 | 5 | 65% |
  | resource | 2 | 6 | 60% |
  | search | 2 | 6 | 60% |
  | notification | 2 | 4 | 70% |
  扩容策略：15s 稳定窗口、每 30s 最多翻倍；缩容稳定窗口 120s。单节点上 2 副本的 Pod 会被调度到同一节点（反亲和为 preferred，单节点无法满足）。
- **有状态中间件**：单机演示为 1 副本 + local-path PVC（MySQL 5Gi / Redis 1Gi / MinIO 10Gi）；数据在 `/var/lib/rancher/k3s/storage/`。多节点生产建议 MySQL 主从/MGR、Redis Sentinel、MinIO 分布式纠删码部署。
- **滚动更新**：全部 6 个 Deployment（5 个 Go 服务 + web）统一 `RollingUpdate maxSurge=1, maxUnavailable=0` 且 `revisionHistoryLimit: 3`；容器配置 `preStop` 短暂等待，应用收到 SIGTERM 后优雅停机（10s 排空）；gateway 配置 PDB `minAvailable=1`。
- **探针**：5 个 Go 服务启动/存活探针使用 `/healthz`，就绪探针使用 `/readyz`（检查 MySQL `SELECT 1`，resource 另检查 MinIO 桶可用，依赖未就绪时摘除流量；网关 `/readyz` 报告 Redis 状态但不因 Redis 异常摘流）；web 使用 `/healthz`；中间件分别使用 `mysqladmin ping`、`redis-cli ping`、MinIO `/minio/health/live`、NATS TCP 4222。
- **安全加固（容器与集群）**：
  - 全部自建镜像非 root 运行：Go 服务/MinIO/NATS `USER 65534:65534`，web nginx `USER 101:101`（MinIO 镜像保持默认用户以兼容 compose 已有数据卷，K8s 中以 65534 运行由 initContainer 赋权）。
  - K8s 各 Pod/容器统一 `securityContext`：`seccompProfile: RuntimeDefault`、`runAsNonRoot: true`、`allowPrivilegeEscalation: false`、`readOnlyRootFilesystem: true`、`capabilities.drop: [ALL]`、`fsGroup`；可写目录（`/tmp`、nginx `conf.d`/缓存/日志/run、mysql `/var/run/mysqld` 等）用 `emptyDir`；mysql/redis/minio 通过 initContainer（仅 CHOWN/FOWNER 能力）修正 PVC 属主后切回非 root。
  - web Pod 声明 `sysctls: net.ipv4.ip_unprivileged_port_start=0`，使 nginx 在 drop ALL capabilities 后仍可绑定 80 端口（K8s ≥1.22 支持该 namespaced safe sysctl）。
  - `deploy/k8s/05-networkpolicy.yaml`：`default-deny-ingress` + 按服务最小入站放行（web→gateway、gateway→4 业务服务、业务服务→MySQL/Redis、resource/notification→NATS、MinIO 9000 对外等）。kube-router 对节点源流量（kubelet 探针、port-forward、NodePort）内置放行，不会影响探针与访问；如集群 CNI 不支持 NetworkPolicy 则自动不生效（不影响功能）。
- **网关可信代理与两级限流**：ConfigMap 的 `TRUSTED_PROXIES`（默认回环 + 私网 CIDR）指定网关信任的反向代理网段，仅当 TCP 对端位于该网段时才采信 `X-Real-IP`/`X-Forwarded-For`；Nginx 将 `X-Forwarded-For` 覆盖为真实对端 `$remote_addr`，客户端伪造来源 IP 无法绕过限流。限流分两级：① 登录/注册专项 `POST /auth/login`、`/auth/register` 每 IP 每分钟 10 次（键 `rl:auth:<ip>`，先于全站限流执行）；② 全站每 IP 每秒 200 次（键 `rl:<ip>`）。计数存于 Redis（Lua 原子 `INCR`+`PEXPIRE`），多网关副本共享同一 IP 的额度；Redis 不可用时自动熔断冷却并回退到进程内内存限流器。
- **账号自助、在线预览与可观测**：`PUT /api/v1/auth/password`（改密后 `token_version+1`，旧 token 全端立即失效并返回新 token）、`PUT /api/v1/auth/profile`；`GET /api/v1/resources/:id/preview-url`（格式白名单内联预签名，10 分钟，不计下载）；网关每请求输出结构化访问日志 `[access] level= method= path= status= latency= ip= trace=`（5xx 或 >500ms 标 WARN）并回写 `X-Trace-Id`；`GET /api/v1/health/services` 聚合探测 5 个服务供管理后台实时在线状态（每 10s 刷新）。
- **Redis 缓存**：ConfigMap 的 `REDIS_ADDR=redis:6379`、`CACHE_TTL_SECONDS=60`。search 服务缓存分面/热门（键 `search:facets:v1`/`search:hot:v1`，TTL 60s；resource 在审核/编辑/删除已通过资源时主动 `DEL` 失效）；`CachedUserChecker` 缓存账号状态 `user:state:{uid}`（TTL 30s，auth 在状态变更时同步刷新，禁用旧 token 仍即时失效）。所有 Redis 访问 fail-open（失败进入 3s 熔断冷却后回退 MySQL/本地限流），网关 `/readyz` 额外返回 `redis: ok|degraded|disabled` 但不因 Redis 摘流。
- **存储类**：清单使用 `storageClassName: local-path`（k3s 默认 StorageClass）。

---

## 8. 清理与回滚

```bash
# 仅删除工作负载与服务（保留命名空间、Config/Secret 与 PVC）
sudo k3s kubectl -n educloud delete deployment,statefulset,service,ingress,hpa,pdb --all

# 删除应用清单（含命名空间 educloud：命名空间内的 Pod/PVC 等会一并删除，数据丢失）
sudo k3s kubectl delete -k k8s/
sudo k3s kubectl delete -k k8s/metrics-server/

# 卸载 k3s
sudo /usr/local/bin/k3s-uninstall.sh
```

回滚镜像版本：重新导入旧版本镜像后 `kubectl -n educloud rollout undo deployment/<svc>`（或 `set image`）。

---

## 9. 常见问题

| 现象 | 处理 |
|---|---|
| Pod `ImagePullBackOff`（educloud/*） | Harbor 无自建仓库推送权限 → 用离线包 `k3s ctr images import images/*.tar` 导入 |
| Pod `ImagePullBackOff`（harbor.dev.lan/...）x509 证书错误 | 按 3.1 配置 `/etc/rancher/k3s/registries.yaml` 并重启 k3s |
| HPA TARGETS `<unknown>` | 确认 metrics-server 已部署且 Ready；`kubectl -n kube-system logs deploy/metrics-server`；单节点需 `--kubelet-insecure-tls`（清单已带） |
| 浏览器能打开页面但上传/下载失败 | `MINIO_PUBLIC_ENDPOINT` 必须是浏览器可达的 `<VM_IP>:30900`；检查 `deploy-k3s.sh` 第 3 步 patch 是否执行，或手动 patch 后 `rollout restart deployment/resource` |
| 登录后接口 502 | 检查 gateway Pod 就绪与 web 容器 `GATEWAY_UPSTREAM=http://gateway:8080`；`kubectl -n educloud logs deploy/gateway` |
| 服务启动后反复 CrashLoop（连不上 MySQL） | MySQL 首次初始化约 30~60s；startupProbe 内会等待，若仍失败查看 `kubectl -n educloud logs sts/mysql` |
| PVC Pending | 确认 k3s 默认 StorageClass `local-path` 存在：`kubectl get sc` |
