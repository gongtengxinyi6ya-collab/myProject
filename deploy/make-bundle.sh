#!/usr/bin/env bash
# 导出离线部署包（供无公网的外部虚拟机使用）：
#   - 全部镜像 docker save 为 tar（images.tar）
#   - 构建/部署脚本、K8s 清单、前端源码（可选）
#   - k3s 安装所用的离线镜像 tar（若有）
# 用法：bash deploy/make-bundle.sh [输出目录，默认 dist/bundle]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/dist/bundle}"
IMAGE_PREFIX="${IMAGE_PREFIX:-educloud}"
TAG="${TAG:-latest}"

mkdir -p "$OUT/images" "$OUT/k8s" "$OUT/scripts" "$OUT/k3s-airgap"

echo "==> 打包镜像"
IMAGES=(
  "${IMAGE_PREFIX}/gateway:${TAG}"
  "${IMAGE_PREFIX}/auth:${TAG}"
  "${IMAGE_PREFIX}/resource:${TAG}"
  "${IMAGE_PREFIX}/search:${TAG}"
  "${IMAGE_PREFIX}/notification:${TAG}"
  "${IMAGE_PREFIX}/minio:${TAG}"
  "${IMAGE_PREFIX}/nats:${TAG}"
  "${IMAGE_PREFIX}/web:${TAG}"
  "harbor.dev.lan/docker.io/mysql:8.0.33"
  "harbor.dev.lan/redis/redis:7"
  "harbor.dev.lan/registry.k8s.io/metrics-server/metrics-server:v0.7.2"
)
for img in "${IMAGES[@]}"; do
  # Harbor 镜像在目标机按 harbor.dev.lan 拉取，离线包内保留原名
  fname="$(echo "$img" | tr '/:' '__').tar"
  if [ -f "$OUT/images/$fname" ] && [ -z "${FORCE:-}" ]; then
    echo "    跳过已存在 $fname"
    continue
  fi
  echo "    docker save $img -> images/$fname"
  docker save "$img" -o "$OUT/images/$fname"
done

echo "==> 复制部署文件"
cp -r "$ROOT/deploy/k8s/." "$OUT/k8s/"
cp "$ROOT/deploy/docker-compose.yml" "$OUT/scripts/"
cp "$ROOT/deploy/seed-data.sh" "$OUT/scripts/"
cp "$ROOT/deploy/smoke-test.sh" "$OUT/scripts/"
cp "$ROOT/deploy/deploy-k3s.sh" "$OUT/scripts/" 2>/dev/null || true
cp "$ROOT/deploy/install-k3s-offline.sh" "$OUT/scripts/" 2>/dev/null || true
mkdir -p "$OUT/scripts/stress"
cp "$ROOT/deploy/stress/baseline.js" "$ROOT/deploy/stress/writes.js" "$ROOT/deploy/stress/ratelimit.js" "$ROOT/deploy/stress/cleanup.sh" "$OUT/scripts/stress/" 2>/dev/null || true
cp "$ROOT/deploy/README-部署.md" "$OUT/" 2>/dev/null || true

if ls "$ROOT"/dist/k3s*.tar* >/dev/null 2>&1; then
  cp "$ROOT"/dist/k3s*.tar* "$OUT/k3s-airgap/"
fi

echo "==> 生成部署清单"
cat > "$OUT/MANIFEST.txt" <<EOF
EduCloud 离线部署包
生成时间: $(date '+%Y-%m-%d %H:%M:%S')
镜像前缀: ${IMAGE_PREFIX}
标签:     ${TAG}

一、k3s 单机部署（推荐，详见 README-部署.md）
  # 1. 安装 k3s（离线包见 k3s-airgap/；若虚拟机可联网则在线安装）
  sudo bash scripts/install-k3s-offline.sh /opt/bundle
  # 2. 导入镜像（离线）
  for f in images/*.tar; do sudo k3s ctr images import "\$f"; done
  # 3. 一键部署（apply 清单 + 配置 MinIO 对外地址 + 安装 metrics-server + 等待就绪）
  sudo bash scripts/deploy-k3s.sh
  # 4. 初始化演示数据并冒烟
  sudo bash scripts/deploy-k3s.sh --seed       # 或见下两行
  GATEWAY=http://<节点IP>:30080 bash scripts/seed-data.sh
  GATEWAY=http://<节点IP>:30080 bash scripts/smoke-test.sh
  访问：http://<节点IP>:30080

  压测（可选，k6）：scripts/stress/baseline.js、scripts/stress/writes.js、scripts/stress/ratelimit.js
  压测后清理：bash scripts/stress/cleanup.sh（RESET_COUNTS=1 同时重置演示计数）

二、Docker Compose 全容器化（备选，无 HPA）
  for f in images/*.tar; do docker load -i "\$f"; done
  MINIO_PUBLIC_ENDPOINT=<节点IP>:9000 docker compose -f scripts/docker-compose.yml up -d
  访问：http://<节点IP>:8088
EOF
ls -lh "$OUT/images" | tail -15
echo "==> 打包完成: $OUT"
