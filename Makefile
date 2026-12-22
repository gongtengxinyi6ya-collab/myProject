# EduCloud 智慧教育资源共享平台 —— 常用开发/验证/交付入口
# 用法：make <target>；所有 Go 命令均在仓库根目录执行，前端命令在 web/ 下执行
SHELL := /bin/bash
GATEWAY ?= http://127.0.0.1:8088
GO      ?= go
IMAGE_PREFIX ?= educloud
TAG ?= latest

.PHONY: help build test lint web-build web-dev compose-up compose-down images smoke seed stress-baseline stress-writes stress-ratelimit stress-cleanup k8s-validate k8s-deploy bundle report clean

help: ## 显示可用目标
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

build: ## 编译全部 Go 服务与公共包（输出到 bin/）
	$(GO) build ./...
	mkdir -p bin
	for svc in gateway auth resource search notification; do \
		CGO_ENABLED=0 $(GO) build -tags timetzdata -trimpath -ldflags="-s -w" -o bin/$$svc ./services/$$svc; \
	done

test: ## 运行全部 Go 单元测试（含缓存/鉴权中间件/审核状态机/存储等）
	$(GO) test ./...

web-build: ## 构建前端产物 web/dist
	cd web && npm run build

web-dev: ## 启动前端开发服务器（需先启动后端服务）
	cd web && npm run dev

compose-up: ## 启动全容器化 compose 环境（Web :8088，API 网关 :8080）
	docker compose -f deploy/docker-compose.yml up -d

compose-down: ## 停止 compose 环境（保留数据卷）
	docker compose -f deploy/docker-compose.yml down

images: ## 编译服务/前端并构建全部 8 个镜像（可加 IMAGE_PREFIX=... TAG=...）
	IMAGE_PREFIX=$(IMAGE_PREFIX) TAG=$(TAG) bash deploy/build-images.sh

seed: ## 通过网关写入演示种子数据（幂等）
	GATEWAY=$(GATEWAY) bash deploy/seed-data.sh

smoke: ## 运行端到端冒烟测试（默认经 :8088 的 Web 反代访问网关）
	GATEWAY=$(GATEWAY) bash deploy/smoke-test.sh

stress-baseline: ## k6 读路径基线压测（150 rps × 30s）
	GATEWAY=$(GATEWAY) k6 run deploy/stress/baseline.js

stress-writes: ## k6 写路径压测（40 rps × 20s，需先 seed）
	GATEWAY=$(GATEWAY) k6 run deploy/stress/writes.js

stress-ratelimit: ## k6 网关限流验证（300 rps × 15s）
	GATEWAY=$(GATEWAY) k6 run deploy/stress/ratelimit.js

stress-cleanup: ## 清理压测数据并复位计数
	RESET_COUNTS=1 bash deploy/stress/cleanup.sh

k8s-validate: ## 用 kube-apiserver 对 K8s 清单做服务端 schema 校验（需 kubeconfig）
	kubectl apply --dry-run=server -k deploy/k8s
	kubectl apply --dry-run=server -k deploy/k8s/metrics-server

k8s-deploy: ## 在目标 k3s 集群一键部署（可加 --load-images --seed）
	bash deploy/deploy-k3s.sh

bundle: ## 打包离线部署包 dist/bundle/（镜像 tar + 清单 + 脚本）
	bash deploy/make-bundle.sh

report: ## 由设计报告 Markdown 重建 HTML 与 PDF
	python3 doc/build-report.py
	node doc/print-report.mjs

clean: ## 清理本地构建产物（不删除镜像/数据卷）
	rm -rf bin web/dist dist
