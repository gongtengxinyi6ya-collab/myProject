#!/usr/bin/env bash
# 离线/半离线安装 k3s（外部虚拟机用，需 root）
#
# 三种方式任选：
#   A. 虚拟机可联网：直接在线安装
#        curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server --write-kubeconfig-mode 644" sh -
#   B. 已有离线包 dist/bundle/k3s-airgap/（k3s 二进制 + k3s-airgap-images-amd64.tar.zst + install.sh）
#        sudo bash deploy/install-k3s-offline.sh /path/to/bundle
#   C. 手动放置文件到 /usr/local/bin/k3s 与 /var/lib/rancher/k3s/agent/images/ 后执行本脚本
#
# 说明：本环境无法直连 GitHub，k3s 二进制与 airgap 镜像需在可联网机器提前下载，
#      下载地址：https://github.com/k3s-io/k3s/releases （选 v1.31.x+k3s1，与清单校验版本一致）
set -euo pipefail

BUNDLE_DIR="${1:-}"
AIRGAP_DIR="/var/lib/rancher/k3s/agent/images"

if command -v k3s >/dev/null 2>&1; then
  echo "k3s 已安装：$(k3s --version | head -1)"
  exit 0
fi

if [ -n "$BUNDLE_DIR" ] && [ -d "$BUNDLE_DIR/k3s-airgap" ]; then
  echo "==> 使用离线包 $BUNDLE_DIR/k3s-airgap"
  cp "$BUNDLE_DIR"/k3s-airgap/k3s /usr/local/bin/k3s 2>/dev/null || true
  chmod +x /usr/local/bin/k3s 2>/dev/null || true
  mkdir -p "$AIRGAP_DIR"
  cp "$BUNDLE_DIR"/k3s-airgap/k3s-airgap-images-*.tar* "$AIRGAP_DIR"/ 2>/dev/null || true
  if [ -f "$BUNDLE_DIR/k3s-airgap/install.sh" ]; then
    INSTALL_K3S_SKIP_DOWNLOAD=true INSTALL_K3S_EXEC="server --write-kubeconfig-mode 644" bash "$BUNDLE_DIR/k3s-airgap/install.sh"
    exit 0
  fi
fi

if [ -x /usr/local/bin/k3s ]; then
  echo "==> 发现 /usr/local/bin/k3s，已有 airgap 镜像则直接启动服务"
  if ls "$AIRGAP_DIR"/k3s-airgap-images-*.tar* >/dev/null 2>&1; then
    INSTALL_K3S_SKIP_DOWNLOAD=true INSTALL_K3S_EXEC="server --write-kubeconfig-mode 644" \
      sh -c 'curl -sfL https://get.k3s.io | sh -' 2>/dev/null || \
      (systemctl enable --now k3s 2>/dev/null || service k3s start 2>/dev/null || \
        (mkdir -p /etc/rancher/k3s && echo "token: educloud-k3s-token" > /etc/rancher/k3s/config.yaml && \
         nohup k3s server --write-kubeconfig-mode 644 >>/var/log/k3s.log 2>&1 &))
  else
    echo "缺少 airgap 镜像 tar：请放到 $AIRGAP_DIR/ 后重试"
    exit 1
  fi
  exit 0
fi

cat <<'EOF'
未找到 k3s 安装文件。请选择以下任一方式：

1) 虚拟机可联网，直接在线安装：
   curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server --write-kubeconfig-mode 644" sh -

2) 离线安装：在可联网机器下载
   - k3s 二进制      https://github.com/k3s-io/k3s/releases/download/v1.31.5+k3s1/k3s
   - airgap 镜像     https://github.com/k3s-io/k3s/releases/download/v1.31.5+k3s1/k3s-airgap-images-amd64.tar.zst
   - 安装脚本        https://get.k3s.io （保存为 install.sh）
   三个文件放入 <bundle>/k3s-airgap/ 后执行：
   sudo bash deploy/install-k3s-offline.sh <bundle>

3) 已安装 k3s 的虚拟机：跳过本脚本，直接执行 deploy/deploy-k3s.sh
EOF
exit 1
