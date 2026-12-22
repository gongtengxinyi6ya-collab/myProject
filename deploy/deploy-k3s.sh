#!/usr/bin/env bash
# 在 k3s 单机（或任意 K8s 集群）上一键部署 EduCloud
#
# 用法：
#   bash deploy/deploy-k3s.sh                  # 部署（要求 kubectl 可用、镜像已在集群/可拉取）
#   bash deploy/deploy-k3s.sh --load-images    # 先导入当前目录 images/ 或 dist/bundle/images/ 的镜像 tar
#   bash deploy/deploy-k3s.sh --seed           # 部署后执行种子数据脚本
#
# 环境变量：
#   KUBECTL        kubectl 命令（默认自动探测 kubectl / k3s kubectl）
#   IMAGE_PREFIX   镜像前缀（默认 educloud，与 deploy/build-images.sh 一致）
#   TAG            镜像标签（默认 latest）
#   MINIO_PUBLIC_ENDPOINT  覆盖浏览器直传/直下地址（默认自动取节点 IP:30900）
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# 兼容源码仓库布局（deploy/k8s）与离线包布局（bundle/k8s、bundle/scripts）
if [ -d "$ROOT/deploy/k8s" ]; then
  K8S_DIR="$ROOT/deploy/k8s"; SCRIPTS_DIR="$ROOT/deploy"
elif [ -d "$ROOT/k8s" ]; then
  K8S_DIR="$ROOT/k8s"; SCRIPTS_DIR="$ROOT/scripts"
else
  echo "未找到 k8s 清单目录（需要 <root>/deploy/k8s 或 <root>/k8s）" >&2
  exit 1
fi
IMAGE_PREFIX="${IMAGE_PREFIX:-educloud}"
TAG="${TAG:-latest}"
LOAD_IMAGES=false
SEED=false
for a in "$@"; do
  case "$a" in
    --load-images) LOAD_IMAGES=true ;;
    --seed) SEED=true ;;
  esac
done

if command -v kubectl >/dev/null 2>&1; then
  KUBECTL="${KUBECTL:-kubectl}"
elif command -v k3s >/dev/null 2>&1; then
  KUBECTL="${KUBECTL:-k3s kubectl}"
else
  echo "未找到 kubectl/k3s，请先安装 k3s（见 deploy/install-k3s-offline.sh）" >&2
  exit 1
fi

echo "==> 1. 导入镜像（--load-images）"
if [ "$LOAD_IMAGES" = true ]; then
  IMG_DIR=""
  for d in "$ROOT/images" "$ROOT/dist/bundle/images" "$ROOT/deploy/images" "$PWD/images"; do
    [ -d "$d" ] && IMG_DIR="$d" && break
  done
  if [ -z "$IMG_DIR" ]; then
    echo "    未找到 images/ 目录（离线包解压后应包含 images/*.tar）" >&2
    exit 1
  fi
  if command -v k3s >/dev/null 2>&1; then
    for f in "$IMG_DIR"/*.tar; do
      echo "    k3s ctr images import $(basename "$f")"
      k3s ctr images import "$f" >/dev/null
    done
  elif command -v docker >/dev/null 2>&1; then
    for f in "$IMG_DIR"/*.tar; do
      echo "    docker load -i $(basename "$f")"
      docker load -i "$f" >/dev/null
    done
  else
    echo "    未找到 k3s/docker，无法导入镜像" >&2
    exit 1
  fi
else
  echo "    跳过（如镜像不在 Harbor 可拉取，请加 --load-images 导入离线镜像）"
fi

echo "==> 2. 部署应用清单（$K8S_DIR）"
$KUBECTL apply -k "$K8S_DIR"

echo "==> 3. 自动配置 MinIO 对外地址（浏览器预签名直传/直下）"
NODE_IP="${MINIO_PUBLIC_HOST:-}"
if [ -z "$NODE_IP" ]; then
  NODE_IP="$($KUBECTL get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}' 2>/dev/null || true)"
fi
[ -z "$NODE_IP" ] && NODE_IP="127.0.0.1"
PUBLIC_EP="${MINIO_PUBLIC_ENDPOINT:-${NODE_IP}:30900}"
echo "    MINIO_PUBLIC_ENDPOINT=${PUBLIC_EP}"
$KUBECTL -n educloud patch configmap educloud-config --type merge \
  -p "{\"data\":{\"MINIO_PUBLIC_ENDPOINT\":\"${PUBLIC_EP}\"}}" >/dev/null
$KUBECTL -n educloud rollout restart deployment/resource >/dev/null

echo "==> 4. 安装 metrics-server（HPA 所需）"
$KUBECTL apply -k "$K8S_DIR/metrics-server"

echo "==> 5. 等待工作负载就绪"
$KUBECTL -n educloud rollout status deployment/gateway --timeout=180s
for d in auth resource search notification web nats; do
  $KUBECTL -n educloud rollout status "deployment/$d" --timeout=180s
done
for s in mysql redis minio; do
  $KUBECTL -n educloud rollout status "statefulset/$s" --timeout=240s
done

echo "==> 6. 部署结果"
$KUBECTL -n educloud get deploy,sts,svc,hpa,pdb -o wide 2>/dev/null | sed 's/^/    /'
$KUBECTL -n educloud get pods -o wide 2>/dev/null | sed 's/^/    /'

echo "==> 7. 访问入口"
echo "    Web 前端:      http://${NODE_IP}:30080"
echo "    API 网关:      http://${NODE_IP}:30080/api/v1  （经 Web 容器反向代理）"
echo "    MinIO 对象存储: http://${NODE_IP}:30900 （S3 端口，用于预签名直传）"
echo "    MinIO 控制台:  $KUBECTL -n educloud port-forward svc/minio 9001:9001 后访问 http://127.0.0.1:9001"
echo "    Ingress 方式:  hosts 中加入 \"${NODE_IP} educloud.local\" 后访问 http://educloud.local/"

if [ "$SEED" = true ]; then
  echo "==> 8. 写入演示种子数据"
  GATEWAY="http://${NODE_IP}:30080" bash "$SCRIPTS_DIR/seed-data.sh" | tail -12
  echo "==> 9. 端到端冒烟测试"
  GATEWAY="http://${NODE_IP}:30080" bash "$SCRIPTS_DIR/smoke-test.sh" | tail -5
fi

echo "==> 完成。如需单独冒烟测试：GATEWAY=http://${NODE_IP}:30080 bash $SCRIPTS_DIR/smoke-test.sh"
