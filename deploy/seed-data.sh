#!/usr/bin/env bash
# 演示种子数据脚本：经网关 API 批量生成教师/学生/资源/评论/收藏，并执行审核
# 幂等：演示账号已存在时直接登录；资源按标题去重跳过
set -uo pipefail

GATEWAY="${GATEWAY:-http://127.0.0.1:8080}"
PWD_ALL="demo123456"

api() { # api <method> <path> <token> [json]
  local method=$1 path=$2 token=$3 body=${4:-}
  if [ -n "$body" ]; then
    curl -s -X "$method" "$GATEWAY$path" -H "Authorization: Bearer $token" \
      -H 'Content-Type: application/json' -d "$body"
  elif [ "$token" != "-" ]; then
    curl -s -X "$method" "$GATEWAY$path" -H "Authorization: Bearer $token"
  else
    curl -s -X "$method" "$GATEWAY$path"
  fi
}

# ensure_user <username> <role> <nickname> <school> -> 输出 token
ensure_user() {
  local u=$1 role=$2 nick=$3 school=$4
  local r
  r=$(curl -s -X POST "$GATEWAY/api/v1/auth/register" -H 'Content-Type: application/json' \
    -d "{\"username\":\"$u\",\"password\":\"$PWD_ALL\",\"nickname\":\"$nick\",\"role\":\"$role\",\"school\":\"$school\"}")
  local tk
  tk=$(echo "$r" | jq -r '.data.token // empty')
  if [ -z "$tk" ]; then
    tk=$(curl -s -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
      -d "{\"username\":\"$u\",\"password\":\"$PWD_ALL\"}" | jq -r '.data.token')
  fi
  echo "$tk"
}

# create_resource <token> <title> <desc> <type> <subject> <grade> <tags> <format> <content> -> 输出资源 id
create_resource() {
  local tk=$1 title=$2 desc=$3 type=$4 subject=$5 grade=$6 tags=$7 format=$8 content=$9
  local tmp="/tmp/seed_$$.$format"
  printf '%s\n' "$content" > "$tmp"
  local size; size=$(stat -c%s "$tmp")
  local ur
  ur=$(api POST /api/v1/resources/upload-url "$tk" "$(jq -nc --arg fn "${title}.${format}" --argjson size "$size" \
    '{file_name:$fn,file_type:"application/octet-stream",file_size:$size}')")
  local key upurl
  key=$(echo "$ur" | jq -r '.data.object_key')
  upurl=$(echo "$ur" | jq -r '.data.upload_url')
  curl -s -o /dev/null -X PUT "$upurl" -H 'Content-Type: application/octet-stream' --data-binary @"$tmp"
  rm -f "$tmp"
  local r
  r=$(api POST /api/v1/resources "$tk" "$(jq -nc \
    --arg title "$title" --arg desc "$desc" --arg type "$type" --arg subject "$subject" \
    --arg grade "$grade" --arg tags "$tags" --arg key "$key" --arg fn "${title}.${format}" \
    --arg fmt "$format" --argjson size "$size" \
    '{title:$title,description:$desc,type:$type,subject:$subject,grade:$grade,tags:$tags,object_key:$key,file_name:$fn,file_size:$size,format:$fmt}')")
  echo "$r" | jq -r '.data.id // empty'
}

echo "==> 1. 准备演示账号"
ADMIN_TOKEN=$(curl -s -X POST "$GATEWAY/api/v1/auth/login" -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin123"}' | jq -r '.data.token')
T_WANG=$(ensure_user demo_teacher_wang teacher 王老师 北京师范大学)
T_LI=$(ensure_user demo_teacher_li teacher 李老师 华东师范大学)
T_ZHAO=$(ensure_user demo_teacher_zhao teacher 赵老师 华中科技大学)
S_CHEN=$(ensure_user demo_student_chen student 陈同学 北京师范大学)
S_LIU=$(ensure_user demo_student_liu student 刘同学 华东师范大学)
echo "    教师: demo_teacher_wang / demo_teacher_li / demo_teacher_zhao (密码 $PWD_ALL)"
echo "    学生: demo_student_chen / demo_student_liu (密码 $PWD_ALL)"

echo "==> 2. 创建并审核演示资源"
# title|desc|type|subject|grade|tags|format|owner_token_var|action
RES_SPECS=(
  "高等数学（上）微积分精讲课件|函数极限、导数与积分的完整知识体系，配套典型例题讲解，适合大一学生同步复习。|courseware|数学|大一|微积分,极限,导数|pdf|T_WANG|approve"
  "线性代数与矩阵运算实验指导|矩阵分解、线性方程组求解与特征值计算的实验步骤与代码示例。|courseware|数学|大一|线性代数,矩阵,实验|pdf|T_WANG|approve"
  "C 语言程序设计基础视频课（第1-8讲）|从变量、控制流到指针与结构体，循序渐进讲解 C 语言核心语法。|video|计算机|大一|C语言,程序设计,入门|mp4|T_LI|approve"
  "数据结构与算法：栈、队列与链表|常用线性数据结构原理、复杂度分析及经典题解。|video|计算机|大二|数据结构,算法,链表|mp4|T_LI|approve"
  "大学英语四级听力真题精析（2024）|2024 年大学英语四级听力真题逐题讲解，含高频词汇与应试技巧。|audio|外语|大一|英语四级,听力,真题|mp3|T_ZHAO|approve"
  "中国近现代史纲要复习提纲|按时间线梳理重大历史事件与核心考点，便于期末快速复习。|document|历史|大二|近代史,复习提纲|pdf|T_ZHAO|approve"
  "高中物理力学专题：受力分析|正交分解法、连接体问题与斜面模型专题讲解，附动画演示。|courseware|物理|高二|力学,受力分析,专题|pptx|T_WANG|approve"
  "操作系统进程调度与内存管理课件|进程状态转换、常见调度算法与分页分段内存管理机制。|courseware|计算机|大三|操作系统,进程调度,内存管理|pdf|T_LI|approve"
  "Python 数据分析入门：NumPy 与 Pandas|数组运算、数据清洗与可视化基础，含 Jupyter 实操作业。|document|计算机|大二|Python,数据分析,Pandas|pdf|T_LI|approve"
  "有机化学官能团结构与性质总结|烃、醇、醛、酮、羧酸等官能团的结构与典型反应总结。|document|化学|高二|有机化学,官能团|pdf|T_ZHAO|approve"
  "考研英语写作模板与范文|大作文与小作文高分模板、常用句式及 10 篇范文点评。|document|外语|大三|考研,英语写作,范文|pdf|T_ZHAO|approve"
  "机器学习基础：线性回归与梯度下降|从最小二乘到梯度下降的推导与代码实现，面向零基础同学。|video|计算机|大三|机器学习,线性回归,梯度下降|mp4|T_WANG|approve"
  "待审核示例：软件工程测试用例设计|等价类划分、边界值与场景法设计测试用例，等待管理员审核。|courseware|计算机|大三|软件工程,测试|pdf|T_LI|pending"
  "待审核示例：校园摄影构图技巧|三分法、引导线与色彩对比在校园摄影中的实践。|document|艺术|大一|摄影,构图|pdf|T_ZHAO|pending"
  "已驳回示例：未授权转载资料汇总|内容涉及版权问题，作为驳回审核通知的演示样例。|document|综合|大一|转载,示例|pdf|T_LI|reject"
)

RES_IDS=()
for spec in "${RES_SPECS[@]}"; do
  IFS='|' read -r title desc type subject grade tags format owner_var action <<<"$spec"
  # 按标题去重
  exist=$(curl -s "$GATEWAY/api/v1/admin/resources?q=$(jq -rn --arg s "$title" '$s|@uri')" \
    -H "Authorization: Bearer $ADMIN_TOKEN" | jq -r '.data.items[0].id // empty')
  if [ -n "$exist" ]; then
    echo "    跳过已存在: $title (id=$exist)"
    RES_IDS+=("$exist")
    continue
  fi
  tk="${!owner_var}"
  id=$(create_resource "$tk" "$title" "$desc" "$type" "$subject" "$grade" "$tags" "$format" "EduCloud 演示资源：$title")
  if [ -z "$id" ]; then echo "    ❌ 创建失败: $title"; continue; fi
  case "$action" in
    approve) api POST "/api/v1/admin/resources/$id/audit" "$ADMIN_TOKEN" '{"action":"approve","reason":"内容符合教学规范"}' >/dev/null ;;
    reject)  api POST "/api/v1/admin/resources/$id/audit" "$ADMIN_TOKEN" '{"action":"reject","reason":"涉嫌版权问题，请补充授权说明"}' >/dev/null ;;
  esac
  echo "    ✅ [$action] $title (id=$id)"
  RES_IDS+=("$id")
done

echo "==> 3. 生成演示访问量（浏览+下载）"
for id in "${RES_IDS[@]:0:12}"; do
  for _ in 1 2 3; do curl -s -o /dev/null "$GATEWAY/api/v1/resources/$id"; done
  # 用第一个学生的 token 下载（可匿名下载，但带上 token 更贴近真实）
  dlurl=$(curl -s "$GATEWAY/api/v1/resources/$id/download-url" | jq -r '.data.download_url // empty')
  [ -n "$dlurl" ] && curl -s -o /dev/null "$dlurl"
done

echo "==> 4. 生成演示评论与收藏（已通过审核的资源）"
COMMENTS=(
  "讲解非常清晰，例题选择很有代表性！"
  "配合课本一起看效果很好，感谢老师分享。"
  "课件排版整洁，重点突出，已收藏。"
  "实验步骤写得很详细，跟着做一遍就懂了。"
  "视频节奏适中，适合课后复习。"
  "知识点总结全面，复习效率提高不少。"
)
for i in "${!RES_IDS[@]}"; do
  id="${RES_IDS[$i]}"
  [ "$i" -ge 12 ] && break
  tk="$S_CHEN"; [ $((i % 2)) -eq 1 ] && tk="$S_LIU"
  api POST "/api/v1/resources/$id/comments" "$tk" "$(jq -nc --arg c "${COMMENTS[$((i % ${#COMMENTS[@]}))]}" '{content:$c}')" >/dev/null
  api POST "/api/v1/resources/$id/favorite" "$tk" >/dev/null
done

echo
echo "================ 种子数据就绪 ================"
echo "管理员:   admin / admin123"
echo "教师:     demo_teacher_wang / demo_teacher_li / demo_teacher_zhao (密码 $PWD_ALL)"
echo "学生:     demo_student_chen / demo_student_liu (密码 $PWD_ALL)"
curl -s "$GATEWAY/api/v1/search/facets" | jq -c '.data'
