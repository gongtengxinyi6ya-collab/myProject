#!/usr/bin/env bash
# 清理压测产生的数据：删除 writes.js 写入的「压测评论」、复位 demo_student_chen 对资源的收藏，
# 并将资源浏览/下载计数恢复为合理演示值（可选：RESET_COUNTS=1 时重置 view_count/download_count）
# 用法：bash deploy/stress/cleanup.sh
set -uo pipefail

RESOURCE_ID="${RESOURCE_ID:-2}"

sql() {
  docker exec educloud-mysql mysql -uroot -peducloud123 --default-character-set=utf8mb4 educloud -e "$1"
}

echo "==> 清理压测评论（content LIKE '压测评论 %'）"
sql "DELETE FROM comments WHERE content LIKE '压测评论 %';"
echo "==> 复位 demo_student_chen 对资源 $RESOURCE_ID 的收藏（收藏为切换语义，偶数次后状态不确定）"
sql "DELETE FROM favorites WHERE user_id = (SELECT id FROM users WHERE username='demo_student_chen') AND resource_id = $RESOURCE_ID;"
if [ "${RESET_COUNTS:-0}" = "1" ]; then
  echo "==> 重置资源访问计数为演示基线"
  sql "UPDATE resources SET view_count = 12, download_count = 4 WHERE id = $RESOURCE_ID;"
fi
echo "==> 当前统计："
sql "SELECT (SELECT COUNT(*) FROM comments) AS comments, (SELECT COUNT(*) FROM favorites) AS favorites, (SELECT COUNT(*) FROM resources) AS resources;"
