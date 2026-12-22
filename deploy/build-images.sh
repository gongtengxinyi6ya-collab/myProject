#!/usr/bin/env bash
# 构建 EduCloud 全部容器镜像
# 用法：
#   bash deploy/build-images.sh                    # 本地镜像：educloud/<name>:latest
#   IMAGE_PREFIX=harbor.dev.lan/educloud bash deploy/build-images.sh   # 推送用前缀
#   bash deploy/build-images.sh --push             # 构建后 docker push
#
# 依赖：Go 工具链、Node/npm、Docker、deploy/artifacts/{minio,nats-server} 静态二进制
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

IMAGE_PREFIX="${IMAGE_PREFIX:-educloud}"
TAG="${TAG:-latest}"
PUSH=false
for a in "$@"; do
  [ "$a" = "--push" ] && PUSH=true
done

echo "==> 1. 编译 Go 微服务（静态二进制 + 嵌入时区数据）"
mkdir -p bin
for svc in gateway auth resource search notification; do
  CGO_ENABLED=0 GOFLAGS=-mod=mod go build -tags timetzdata -trimpath -ldflags="-s -w" -o bin/$svc ./services/$svc
  echo "    built bin/$svc ($(du -h bin/$svc | cut -f1))"
done

echo "==> 2. 构建前端（Vue3 + Vite）"
if [ ! -d web/node_modules ]; then
  (cd web && npm install --no-audit --no-fund)
fi
(cd web && npm run build >/dev/null)
echo "    built web/dist ($(du -sh web/dist | cut -f1))"

echo "==> 3. 准备 MinIO / NATS 静态二进制"
mkdir -p deploy/artifacts
if [ ! -x deploy/artifacts/minio ] || [ ! -x deploy/artifacts/nats-server ]; then
  echo "    缺少 deploy/artifacts/{minio,nats-server}，尝试用 go install 重新获取（需要模块代理）"
  CGO_ENABLED=0 go install github.com/minio/minio@latest
  CGO_ENABLED=0 go install github.com/nats-io/nats-server/v2@latest
  cp "$(go env GOPATH)/bin/minio" deploy/artifacts/minio
  cp "$(go env GOPATH)/bin/nats-server" deploy/artifacts/nats-server
fi
chmod +x deploy/artifacts/minio deploy/artifacts/nats-server
echo "    minio=$(du -h deploy/artifacts/minio | cut -f1) nats-server=$(du -h deploy/artifacts/nats-server | cut -f1)"

echo "==> 4. 构建镜像（前缀 ${IMAGE_PREFIX}，标签 ${TAG}）"
build() { # build <镜像名> <dockerfile> [build-arg]
  local name=$1 df=$2
  local args=()
  [ -n "${3:-}" ] && args+=(--build-arg "SERVICE=$3")
  echo "    --> ${IMAGE_PREFIX}/${name}:${TAG}"
  docker build -q "${args[@]}" -f "deploy/${df}" -t "${IMAGE_PREFIX}/${name}:${TAG}" .
}

for svc in gateway auth resource search notification; do
  build "$svc" Dockerfile.service "$svc"
done
build minio Dockerfile.minio
build nats Dockerfile.nats
build web Dockerfile.web

echo "==> 5. 镜像清单"
docker images --format '{{.Repository}}:{{.Tag}}\t{{.Size}}' | grep "${IMAGE_PREFIX}/" | sort

if [ "$PUSH" = true ]; then
  echo "==> 6. 推送镜像到 ${IMAGE_PREFIX}"
  for name in gateway auth resource search notification minio nats web; do
    docker push "${IMAGE_PREFIX}/${name}:${TAG}"
  done
fi

echo "==> 完成。compose 启动：docker compose -f deploy/docker-compose.yml up -d"
