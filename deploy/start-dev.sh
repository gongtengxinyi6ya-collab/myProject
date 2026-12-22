#!/usr/bin/env bash
# 本地开发一键启动脚本（宿主机方式运行所有服务）
# 依赖：MySQL/Redis 容器、minio/nats-server 二进制、已编译 bin/ 目录
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

mkdir -p bin logs data/mysql data/minio data/nats

export JWT_SECRET="${JWT_SECRET:-educloud-dev-secret}"
export MYSQL_DSN="${MYSQL_DSN:-root:educloud123@tcp(127.0.0.1:3306)/educloud?charset=utf8mb4&parseTime=True&loc=Local}"
export MINIO_ENDPOINT="${MINIO_ENDPOINT:-127.0.0.1:9000}"
export MINIO_PUBLIC_ENDPOINT="${MINIO_PUBLIC_ENDPOINT:-127.0.0.1:9000}"
export MINIO_ACCESS_KEY="${MINIO_ACCESS_KEY:-minioadmin}"
export MINIO_SECRET_KEY="${MINIO_SECRET_KEY:-minioadmin}"
export MINIO_BUCKET="${MINIO_BUCKET:-educloud}"
export NATS_URL="${NATS_URL:-nats://127.0.0.1:4222}"

echo "==> 1. 启动中间件（MySQL 容器 + MinIO + NATS）"
docker start educloud-mysql >/dev/null 2>&1 || docker run -d --name educloud-mysql \
  -e MYSQL_ROOT_PASSWORD=educloud123 -e MYSQL_DATABASE=educloud \
  -p 3306:3306 harbor.dev.lan/docker.io/mysql:8.0.33 >/dev/null
docker start educloud-redis >/dev/null 2>&1 || docker run -d --name educloud-redis \
  -p 6379:6379 harbor.dev.lan/redis/redis:7 redis-server --appendonly yes >/dev/null

if ! curl -s -m 2 http://127.0.0.1:9000/minio/health/live >/dev/null 2>&1; then
  nohup ~/.local/bin/minio server ./data/minio --address :9000 --console-address :9001 >logs/minio.log 2>&1 &
fi
if ! (timeout 1 bash -c 'echo >/dev/tcp/127.0.0.1/4222') 2>/dev/null; then
  nohup ~/.local/bin/nats-server -p 4222 >logs/nats.log 2>&1 &
fi

echo "==> 2. 编译服务"
for svc in auth resource search notification gateway; do
  GOFLAGS=-mod=mod go build -o bin/$svc ./services/$svc
done

echo "==> 3. 启动微服务"
start_svc() {
  local name=$1 port=$2
  if pgrep -f "bin/$name" >/dev/null 2>&1; then
    echo "   $name already running"
    return
  fi
  PORT=$port nohup ./bin/$name >logs/$name.log 2>&1 &
  echo "   $name started on :$port"
}
start_svc auth 8081
start_svc resource 8082
start_svc search 8083
start_svc notification 8084
start_svc gateway 8080

sleep 2
echo "==> 服务状态"
for p in 8080 8081 8082 8083 8084; do
  printf "   :%s " "$p"
  curl -s -m 2 http://127.0.0.1:$p/healthz || echo "not ready"
  echo
done
echo "网关入口: http://127.0.0.1:8080/api/v1"
echo "MinIO 控制台: http://127.0.0.1:9001 (minioadmin/minioadmin)"
