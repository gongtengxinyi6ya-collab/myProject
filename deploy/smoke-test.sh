#!/usr/bin/env bash
# 端到端核心链路冒烟测试（全部经网关 :8080 访问）
set -uo pipefail

GATEWAY="${GATEWAY:-http://127.0.0.1:8080}"
TS="$(date +%s)"
TEACHER="teacher_${TS}"
PASSWORD="pass123456"
PASS=0
FAIL=0

check() { # check <描述> <实际> <期望子串>
  if echo "$2" | grep -q "$3"; then
    echo "  ✅ $1"
    PASS=$((PASS+1))
  else
    echo "  ❌ $1"
    echo "     期望包含: $3"
    echo "     实际: $(echo "$2" | head -c 300)"
    FAIL=$((FAIL+1))
  fi
}

# 退出时清理本次冒烟创建的资源与账号及 MinIO 对象，避免残留（KEEP_SMOKE_DATA=1 可保留排查）
# 清理逻辑 best-effort：非 compose 环境（如 k3s）下 docker exec 失败会被忽略，资源仍通过 API 删除
RESOURCE_ID=""
RESOURCE_ID2=""
OBJECT_KEY=""
TEACHER_TOKEN=""
TEACHER_ID=""
ADMIN_TOKEN=""
STU_ID=""
cleanup() {
  if [ "${KEEP_SMOKE_DATA:-0}" = "1" ]; then return; fi
  for rid in "$RESOURCE_ID" "$RESOURCE_ID2"; do
    if [ -n "$rid" ] && [ -n "$TEACHER_TOKEN" ]; then
      curl -s -o /dev/null -X DELETE "$GATEWAY/api/v1/resources/$rid" -H "Authorization: Bearer $TEACHER_TOKEN" || true
      # 删除接口保留审核日志审计线索，冒烟测试自身的审核记录用 SQL 清理
      docker exec educloud-mysql mysql -uroot -peducloud123 educloud \
        -e "DELETE FROM audit_logs WHERE resource_id=$rid;" >/dev/null 2>&1 || true
    fi
  done
  if [ -n "$STU_ID" ] && [ -n "$ADMIN_TOKEN" ]; then
    # 没有删除用户接口：通过 SQL 清理（compose 环境），失败忽略
    docker exec educloud-mysql mysql -uroot -peducloud123 educloud \
      -e "DELETE FROM notifications WHERE user_id=$STU_ID; DELETE FROM users WHERE id=$STU_ID AND username='stu_${TS}';" >/dev/null 2>&1 || true
  fi
  if [ -n "$TEACHER_ID" ] && [ -n "$ADMIN_TOKEN" ]; then
    docker exec educloud-mysql mysql -uroot -peducloud123 educloud \
      -e "DELETE FROM notifications WHERE user_id=$TEACHER_ID; DELETE FROM users WHERE id=$TEACHER_ID AND username='$TEACHER';" >/dev/null 2>&1 || true
  fi
  # 清理 Redis：账号状态缓存（避免已删用户的键残留）与登录/注册限流计数（避免影响后续冒烟）
  redis_args=()
  [ -n "$STU_ID" ] && redis_args+=("user:state:$STU_ID")
  [ -n "$TEACHER_ID" ] && redis_args+=("user:state:$TEACHER_ID")
  if [ ${#redis_args[@]} -gt 0 ]; then
    docker exec educloud-redis redis-cli DEL "${redis_args[@]}" >/dev/null 2>&1 || true
  fi
  docker exec educloud-redis sh -c "redis-cli --scan --pattern 'rl:auth:*' | xargs -r redis-cli DEL" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "== 1. 注册教师账号并登录 =="
R=$(curl -s -X POST "$GATEWAY/api/v1/auth/register" -H 'Content-Type: application/json' \
  -d "{\"username\":\"$TEACHER\",\"password\":\"$PASSWORD\",\"nickname\":\"张老师\",\"role\":\"teacher\",\"school\":\"示范大学\"}")
check "注册教师" "$R" '"code":0'
TEACHER_TOKEN=$(echo "$R" | jq -r '.data.token')
TEACHER_ID=$(echo "$R" | jq -r '.data.user.id')

R=$(curl -s -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d "{\"username\":\"$TEACHER\",\"password\":\"$PASSWORD\"}")
check "教师登录" "$R" '"token"'

R=$(curl -s "$GATEWAY/api/v1/auth/me" -H "Authorization: Bearer $TEACHER_TOKEN")
check "教师 /me" "$R" "\"username\":\"$TEACHER\""

echo "== 2. 未登录访问受保护接口应 401 =="
R=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$GATEWAY/api/v1/resources" -H 'Content-Type: application/json' -d '{}')
check "未登录创建资源返回 401" "$R" "401"

echo "== 3. 获取预签名上传地址并直传 MinIO =="
R=$(curl -s -X POST "$GATEWAY/api/v1/resources/upload-url" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d '{"file_name":"线性代数第一章课件.pdf","file_type":"application/pdf"}')
check "生成上传地址" "$R" '"upload_url"'
OBJECT_KEY=$(echo "$R" | jq -r '.data.object_key')
UPLOAD_URL=$(echo "$R" | jq -r '.data.upload_url')

echo "EduCloud 测试课件内容 $(date)" > /tmp/educloud-sample.pdf
R=$(curl -s -o /dev/null -w "%{http_code}" -X PUT "$UPLOAD_URL" \
  -H 'Content-Type: application/pdf' --data-binary @/tmp/educloud-sample.pdf)
check "预签名 URL 直传文件到 MinIO" "$R" "200"

echo "== 3.1 上传/创建参数校验 =="
R=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$GATEWAY/api/v1/resources/upload-url" \
  -H "Authorization: Bearer $TEACHER_TOKEN" -H 'Content-Type: application/json' \
  -d '{"file_name":"bad.exe;rm -rf /"}')
check "非法扩展名上传地址返回 400" "$R" "400"
R=$(curl -s -X POST "$GATEWAY/api/v1/resources" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"title":"伪造对象键","description":"x","type":"courseware","subject":"数学","grade":"大一","object_key":"resources/../../etc/passwd"}')
check "伪造 object_key 被拒" "$R" "400"
R=$(curl -s -X POST "$GATEWAY/api/v1/resources" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"title\":\"不存在的对象\",\"description\":\"x\",\"type\":\"courseware\",\"subject\":\"数学\",\"grade\":\"大一\",\"object_key\":\"resources/202601/00000000-0000-0000-0000-000000000000.pdf\"}")
check "未实际上传的对象被拒" "$R" "文件尚未上传"
R=$(curl -s -o /dev/null -w "%{http_code}" "$GATEWAY/api/v1/resources/1%20OR%201=1")
check "非法 :id 返回 400" "$R" "400"
R=$(curl -s -o /dev/null -w "%{http_code}" "$GATEWAY/api/v1/resources/0")
check "零值 :id 返回 400" "$R" "400"

echo "== 4. 创建资源（教师上传 → pending） =="
TITLE="线性代数第一章课件_${TS}"
R=$(curl -s -X POST "$GATEWAY/api/v1/resources" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"title\":\"$TITLE\",\"description\":\"矩阵与行列式基础讲解\",\"type\":\"courseware\",\"subject\":\"数学\",\"grade\":\"大一\",\"tags\":\"线性代数,矩阵\",\"object_key\":\"$OBJECT_KEY\",\"file_name\":\"线性代数第一章课件.pdf\",\"file_size\":$(stat -c%s /tmp/educloud-sample.pdf),\"format\":\"pdf\"}")
check "创建资源" "$R" '"status":"pending"'
RESOURCE_ID=$(echo "$R" | jq -r '.data.id')

echo "== 5. 待审核资源在公开列表不可见 =="
R=$(curl -s "$GATEWAY/api/v1/resources?q=${TITLE}")
check "公开列表不含待审核资源" "$R" '"total":0'

echo "== 6. 管理员登录并审核通过 =="
R=$(curl -s -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}')
check "管理员登录" "$R" '"role":"admin"'
ADMIN_TOKEN=$(echo "$R" | jq -r '.data.token')

R=$(curl -s "$GATEWAY/api/v1/admin/resources?status=pending" -H "Authorization: Bearer $ADMIN_TOKEN")
check "管理端查看待审核列表" "$R" "\"id\":$RESOURCE_ID"

R=$(curl -s -X POST "$GATEWAY/api/v1/admin/resources/$RESOURCE_ID/audit" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"action":"approve","reason":"内容规范"}')
check "审核通过" "$R" '"status":"approved"'

echo "== 6.1 审核状态机校验 =="
R=$(curl -s -X POST "$GATEWAY/api/v1/admin/resources/$RESOURCE_ID/audit" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"action":"reject","reason":"不应允许"}')
check "已通过资源不可再驳回" "$R" "400"
R=$(curl -s -X POST "$GATEWAY/api/v1/admin/resources/$RESOURCE_ID/audit" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"action":"offline","reason":""}')
check "下架必须填写原因" "$R" "400"
R=$(curl -s -X POST "$GATEWAY/api/v1/admin/resources/$RESOURCE_ID/audit" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"action":"offline","reason":"参数非法示例"}')
check "已通过资源可下架" "$R" '"status":"offline"'
R=$(curl -s -X POST "$GATEWAY/api/v1/admin/resources/$RESOURCE_ID/audit" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"action":"approve","reason":"重新上架"}')
check "已下架资源可重新审核通过" "$R" '"status":"approved"'

echo "== 7. 普通用户不能访问管理端 =="
R=$(curl -s -o /dev/null -w "%{http_code}" "$GATEWAY/api/v1/admin/resources" -H "Authorization: Bearer $TEACHER_TOKEN")
check "教师访问管理端返回 403" "$R" "403"

echo "== 8. 审核事件 → 通知服务写入站内信 =="
sleep 1
R=$(curl -s "$GATEWAY/api/v1/notifications" -H "Authorization: Bearer $TEACHER_TOKEN")
check "教师收到审核通过通知" "$R" "资源审核通过"
check "教师收到下架通知" "$R" "已被下架"
R=$(curl -s "$GATEWAY/api/v1/notifications/unread-count" -H "Authorization: Bearer $TEACHER_TOKEN")
check "未读通知数（approve/offline/approve 各 1 条，无重复）" "$R" '"count":3'

echo "== 9. 公开检索 / 详情 / 搜索服务 =="
R=$(curl -s "$GATEWAY/api/v1/resources?q=${TITLE}")
check "公开资源列表可检索到" "$R" "\"title\":\"$TITLE\""

R=$(curl -s "$GATEWAY/api/v1/resources/$RESOURCE_ID")
check "资源详情" "$R" '"view_count":'
check "详情响应含 favorited 字段" "$R" '"favorited":'
R=$(curl -s "$GATEWAY/api/v1/resources/$RESOURCE_ID")
if echo "$R" | grep -q '"object_key"'; then
  echo "  ❌ 详情不应对客户端暴露 object_key"; FAIL=$((FAIL+1))
else
  echo "  ✅ 详情不公开 object_key"; PASS=$((PASS+1))
fi

R=$(curl -s "$GATEWAY/api/v1/search/resources?q=矩阵&subject=数学&sort=hot")
check "search 服务多条件检索" "$R" '"total":'

R=$(curl -s "$GATEWAY/api/v1/search/facets")
check "search 分面统计" "$R" '"subjects"'

R=$(curl -s "$GATEWAY/api/v1/search/hot?limit=5")
check "热门资源" "$R" '"items"'

echo "== 10. 预签名下载 =="
R=$(curl -s "$GATEWAY/api/v1/resources/$RESOURCE_ID/download-url")
check "生成下载地址" "$R" '"download_url"'
DL_URL=$(echo "$R" | jq -r '.data.download_url')
R=$(curl -s "$DL_URL")
check "下载内容正确" "$R" "EduCloud 测试课件内容"

echo "== 11. 收藏 / 评论 / 我的收藏 / 我的资源 =="
R=$(curl -s -X POST "$GATEWAY/api/v1/resources/$RESOURCE_ID/favorite" -H "Authorization: Bearer $TEACHER_TOKEN")
check "收藏资源" "$R" '"favorited":true'
R=$(curl -s "$GATEWAY/api/v1/my/favorites" -H "Authorization: Bearer $TEACHER_TOKEN")
check "我的收藏包含资源" "$R" "\"id\":$RESOURCE_ID"

R=$(curl -s -X POST "$GATEWAY/api/v1/resources/$RESOURCE_ID/comments" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d '{"content":"这份课件讲得很清楚，推荐！"}')
check "发表评论" "$R" "讲得很清楚"
R=$(curl -s "$GATEWAY/api/v1/resources/$RESOURCE_ID/comments")
check "评论列表" "$R" "讲得很清楚"

R=$(curl -s "$GATEWAY/api/v1/my/resources" -H "Authorization: Bearer $TEACHER_TOKEN")
check "我的资源包含资源" "$R" "\"id\":$RESOURCE_ID"

echo "== 12. 管理员禁用用户后登录被拒、旧 token 立即失效 =="
R=$(curl -s -X POST "$GATEWAY/api/v1/auth/register" -H 'Content-Type: application/json' \
  -d "{\"username\":\"stu_${TS}\",\"password\":\"$PASSWORD\",\"role\":\"student\"}")
STU_ID=$(echo "$R" | jq -r '.data.user.id')
STU_TOKEN=$(echo "$R" | jq -r '.data.token')
R=$(curl -s "$GATEWAY/api/v1/notifications" -H "Authorization: Bearer $STU_TOKEN")
check "禁用前学生 token 可用" "$R" '"code":0'
R=$(curl -s -X PUT "$GATEWAY/api/v1/admin/users/$STU_ID/status" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"disabled"}')
check "管理员禁用学生" "$R" '"status":"disabled"'
R=$(curl -s "$GATEWAY/api/v1/notifications" -H "Authorization: Bearer $STU_TOKEN")
check "被禁用后旧 token 立即失效" "$R" "账号已被禁用"
R=$(curl -s -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d "{\"username\":\"stu_${TS}\",\"password\":\"$PASSWORD\"}")
check "被禁用账号登录被拒" "$R" "账号已被禁用"

echo "== 12.1 管理员账号保护与状态枚举 =="
ADMIN_ID=$(curl -s "$GATEWAY/api/v1/auth/me" -H "Authorization: Bearer $ADMIN_TOKEN" | jq -r '.data.id')
R=$(curl -s -X PUT "$GATEWAY/api/v1/admin/users/$ADMIN_ID/status" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"disabled"}')
check "管理员不能禁用自己" "$R" "不能修改自己的账号状态"
R=$(curl -s -X PUT "$GATEWAY/api/v1/admin/users/$STU_ID/status" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"whatever"}')
check "非法状态值被拒" "$R" "400"
R=$(curl -s -o /dev/null -w "%{http_code}" -X PUT "$GATEWAY/api/v1/admin/users/abc/status" -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"active"}')
check "非法用户 :id 返回 400" "$R" "400"

echo "== 12.2 账号自助：修改资料 / 修改密码 =="
R=$(curl -s -X PUT "$GATEWAY/api/v1/auth/profile" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d '{"nickname":"张老师（已更新）","school":"示范大学附属中学"}')
check "修改个人资料" "$R" '张老师（已更新）'
R=$(curl -s "$GATEWAY/api/v1/auth/me" -H "Authorization: Bearer $TEACHER_TOKEN")
check "/me 返回更新后的昵称与学校" "$R" '示范大学附属中学'
R=$(curl -s -X PUT "$GATEWAY/api/v1/auth/profile" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d '{"nickname":"   "}')
check "空白昵称被拒" "$R" "昵称不能为空"

R=$(curl -s -X PUT "$GATEWAY/api/v1/auth/password" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d "{\"old_password\":\"wrong-pass\",\"new_password\":\"newpass123\"}")
check "旧密码错误被拒" "$R" "旧密码不正确"
R=$(curl -s -X PUT "$GATEWAY/api/v1/auth/password" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d "{\"old_password\":\"$PASSWORD\",\"new_password\":\"$PASSWORD\"}")
check "新旧密码相同被拒" "$R" "新密码不能与旧密码相同"
R=$(curl -s -X PUT "$GATEWAY/api/v1/auth/password" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d "{\"old_password\":\"$PASSWORD\",\"new_password\":\"newpass123\"}")
check "修改密码成功并返回新 token" "$R" '"token"'
OLD_TEACHER_TOKEN="$TEACHER_TOKEN"
TEACHER_TOKEN=$(echo "$R" | jq -r '.data.token')
PASSWORD="newpass123"
R=$(curl -s -o /dev/null -w "%{http_code}" "$GATEWAY/api/v1/auth/me" -H "Authorization: Bearer $OLD_TEACHER_TOKEN")
check "改密后旧 token 立即失效（401）" "$R" "401"
R=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d "{\"username\":\"$TEACHER\",\"password\":\"pass123456\"}")
check "旧密码登录被拒（401）" "$R" "401"
R=$(curl -s "$GATEWAY/api/v1/auth/me" -H "Authorization: Bearer $TEACHER_TOKEN")
check "新 token 可用" "$R" "\"username\":\"$TEACHER\""
# 改回原密码，验证旧 token 失效后再次改密仍可用新 token 完成
R=$(curl -s -X PUT "$GATEWAY/api/v1/auth/password" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d '{"old_password":"newpass123","new_password":"pass123456"}')
check "改回原密码成功" "$R" '"token"'
TEACHER_TOKEN=$(echo "$R" | jq -r '.data.token')
PASSWORD="pass123456"

echo "== 12.3 在线预览（预签名内联展示） =="
R=$(curl -s "$GATEWAY/api/v1/resources/$RESOURCE_ID/preview-url")
check "匿名获取已通过资源的预览地址" "$R" '"preview_url"'
PREVIEW_URL=$(echo "$R" | jq -r '.data.preview_url')
check "预览地址为 inline + PDF MIME" "$PREVIEW_URL" 'response-content-disposition=inline'
check "预览地址带 response-content-type" "$PREVIEW_URL" 'response-content-type=application%2Fpdf'
HDRS=$(curl -s -D - -o /tmp/educloud-preview-body "$PREVIEW_URL")
check "预览内容可访问" "$(cat /tmp/educloud-preview-body)" "EduCloud 测试课件内容"
check "预览响应 Content-Type 为 PDF" "$(echo "$HDRS" | tr -d '\r')" "Content-Type: application/pdf"
check "预览响应为 inline 展示" "$(echo "$HDRS" | tr -d '\r' | grep -i '^content-disposition')" "inline"
R=$(curl -s "$GATEWAY/api/v1/resources/$RESOURCE_ID/preview-url")
R=$(curl -s -o /dev/null -w "%{http_code}" "$GATEWAY/api/v1/resources/$RESOURCE_ID/preview-url")
check "匿名预览已通过资源返回 200" "$R" "200"

# 创建不支持在线预览的 .txt 资源（待审核，所有者本人可访问）
R=$(curl -s -X POST "$GATEWAY/api/v1/resources/upload-url" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' -d '{"file_name":"说明文档.txt","file_type":"text/plain"}')
TXT_KEY=$(echo "$R" | jq -r '.data.object_key')
TXT_URL=$(echo "$R" | jq -r '.data.upload_url')
echo "纯文本说明文档" > /tmp/educloud-sample.txt
curl -s -o /dev/null -X PUT "$TXT_URL" -H 'Content-Type: text/plain' --data-binary @/tmp/educloud-sample.txt
R=$(curl -s -X POST "$GATEWAY/api/v1/resources" -H "Authorization: Bearer $TEACHER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"title\":\"预览不支持格式示例_${TS}\",\"description\":\"txt 不支持在线预览\",\"type\":\"document\",\"subject\":\"综合\",\"grade\":\"大一\",\"object_key\":\"$TXT_KEY\",\"file_name\":\"说明文档.txt\",\"file_size\":$(stat -c%s /tmp/educloud-sample.txt),\"format\":\"txt\"}")
RESOURCE_ID2=$(echo "$R" | jq -r '.data.id')
R=$(curl -s -X GET "$GATEWAY/api/v1/resources/$RESOURCE_ID2/preview-url" -H "Authorization: Bearer $TEACHER_TOKEN")
check "不支持预览的格式返回 400 提示下载" "$R" "暂不支持在线预览"
R=$(curl -s -o /dev/null -w "%{http_code}" "$GATEWAY/api/v1/resources/$RESOURCE_ID2/preview-url")
check "未审核资源匿名预览被拒（403）" "$R" "403"
rm -f /tmp/educloud-preview-body /tmp/educloud-sample.txt

echo "== 12.4 健康聚合接口与访问日志 TraceId =="
R=$(curl -s "$GATEWAY/api/v1/health/services")
check "健康聚合 total=5" "$R" '"total":5'
check "健康聚合 5 个服务全部在线" "$R" '"online":5'
check "健康聚合含 gateway 状态" "$R" '"gateway":"ok"'
HDRS=$(curl -s -D - -o /dev/null -H "X-Trace-Id: smoke-trace-${TS}" "$GATEWAY/api/v1/health/services")
check "响应回传 X-Trace-Id（透传客户端 TraceId）" "$(echo "$HDRS" | tr -d '\r')" "X-Trace-Id: smoke-trace-${TS}"
HDRS=$(curl -s -D - -o /dev/null "$GATEWAY/api/v1/health/services")
check "未传 TraceId 时网关注入新的 X-Trace-Id" "$(echo "$HDRS" | tr -d '\r' | grep -i '^x-trace-id')" "X-Trace-Id: "

echo "== 13. 探针端点 =="
# 探针端点由网关自身的 /readyz /healthz 提供；当 GATEWAY 经 nginx(:8088) 访问时，
# /healthz 会命中 nginx 同路径静态响应、/readyz 会命中 SPA 回退，因此探针默认直连网关(8080)，
# 可用 GATEWAY_READY 覆盖（k3s 等环境如不可达则跳过）
GW_READY="${GATEWAY_READY:-http://127.0.0.1:8080}"
if curl -s -o /dev/null --max-time 2 "$GW_READY/healthz"; then
  R=$(curl -s "$GW_READY/readyz")
  check "网关 /readyz 200" "$R" '"status":"ready"'
  R=$(curl -s "$GW_READY/healthz")
  check "网关 /healthz 200" "$R" '"status":"ok"'
  for svc in auth:8081 resource:8082 search:8083 notification:8084; do
    name=${svc%%:*}; port=${svc##*:}
    if curl -s -o /dev/null --max-time 2 "http://127.0.0.1:$port/healthz"; then
      R=$(curl -s "http://127.0.0.1:$port/readyz")
      check "$name 服务 /readyz 200" "$R" '"status":"ready"'
    else
      # compose 中业务服务仅 expose 不映射宿主端口，用 docker exec 进入容器检查
      code=$(docker exec "educloud-$name" wget -qO- "http://127.0.0.1:$port/readyz" 2>/dev/null)
      if [ -n "$code" ]; then check "$name 服务 /readyz 200" "$code" '"status":"ready"'; fi
    fi
  done
else
  echo "  ⏭  跳过探针端点检查（$GW_READY 不可达，可通过 GATEWAY_READY 指定网关地址）"
fi

echo "== 14. 登录接口专项限流（10 次/分钟/IP，超过返回 429） =="
# 放在最后执行：触发限流后本 IP 的登录/注册计数会保持到窗口结束（cleanup 会删除限流键）
RL_HIT=0
for i in $(seq 1 12); do
  R=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
    -d '{"username":"nobody_nonexistent","password":"wrongpass"}')
  if [ "$R" = "429" ]; then RL_HIT=1; break; fi
done
R=$(curl -s -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d '{"username":"nobody_nonexistent","password":"wrongpass"}')
check "超过 10 次/分钟返回 429 限流" "$RL_HIT" "1"
check "限流提示文案" "$R" "操作过于频繁"

echo
echo "================ 结果: 通过 $PASS 项, 失败 $FAIL 项 ================"
exit $FAIL
