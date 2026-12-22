# EduCloud 前端（智慧教育资源共享平台 Web 端）

Vue 3 + Vite + Element Plus + Pinia + Vue Router + Axios，全部接口经 API 网关 `:8080` 访问。

## 目录结构

```
web/
├── index.html
├── vite.config.js          # 开发/预览代理 /api -> 网关 8080
├── scripts/screenshot.mjs  # 用系统 Chromium 对全部页面截图（系统终端应用图素材）
└── src/
    ├── main.js             # 应用入口（Element Plus 中文语言包 + 图标全局注册）
    ├── api.js              # Axios 封装 + 全部后端接口 + 预签名直传函数
    ├── store.js            # Pinia 登录态（token/user/未读数）
    ├── router.js           # 路由与登录/管理员守卫
    ├── format.js           # 类型/状态/大小/时间展示辅助
    ├── style.css           # 全局样式
    ├── components/ResourceCard.vue
    ├── layouts/
    │   ├── UserLayout.vue   # 用户端顶栏布局
    │   └── AdminLayout.vue  # 管理后台侧栏布局
    └── views/
        ├── Login.vue          # 登录 / 注册（学生、教师两种身份）
        ├── Home.vue           # 首页：Hero 搜索 + 热门资源 + 学科浏览
        ├── ResourceList.vue   # 资源检索：关键字 + 类型/学科/学段分面 + 排序 + 分页
        ├── ResourceDetail.vue # 详情：收藏、预签名下载、评论区
        ├── Upload.vue         # 上传：预签名 URL 直传 MinIO -> 填写信息 -> 提交审核
        ├── MyResources.vue    # 我的资源：状态、编辑弹窗、删除
        ├── MyFavorites.vue    # 我的收藏
        ├── Notifications.vue  # 消息通知（审核结果站内信）
        └── admin/
            ├── Dashboard.vue  # 监控看板：统计卡片、审核状态分布、角色构成、7 天趋势、TOP5
            ├── Audit.vue      # 资源审核：待审队列，通过 / 驳回（填写原因）
            ├── Resources.vue  # 资源管理：按状态筛选、通过 / 下架 / 删除
            ├── Users.vue      # 用户管理：按角色筛选、启用 / 禁用
            └── AuditLogs.vue  # 审核记录：操作、意见、时间
```

## 本地开发

```bash
# 1. 启动后端（宿主机方式）
bash deploy/start-dev.sh
bash deploy/seed-data.sh      # 可选：写入演示账号与演示资源

# 2. 安装依赖并启动开发服务器
cd web
npm install
npm run dev                   # http://127.0.0.1:5173 ，/api 代理到 http://127.0.0.1:8080

# 3. 生产构建与预览
npm run build
npm run preview               # http://127.0.0.1:5173 静态托管 dist 并代理 /api

# 4. 生成页面截图（需系统 Chromium）
node scripts/screenshot.mjs   # 输出到 ../doc/screenshots/
```

网关地址可通过环境变量 `VITE_GATEWAY`（vite 配置）覆盖，例如容器内指向 `http://gateway:8080`。

## 演示账号

| 角色 | 用户名 | 密码 |
|---|---|---|
| 管理员 | admin | admin123 |
| 教师 | demo_teacher_wang / demo_teacher_li / demo_teacher_zhao | demo123456 |
| 学生 | demo_student_chen / demo_student_liu | demo123456 |

## 页面与接口对应

| 页面 | 主要接口（经网关） |
|---|---|
| 登录 / 注册 | `POST /api/v1/auth/login`、`POST /api/v1/auth/register`、`GET /api/v1/auth/me` |
| 首页 | `GET /api/v1/search/hot`、`GET /api/v1/search/facets` |
| 资源检索 | `GET /api/v1/search/resources?q=&type=&subject=&grade=&sort=` |
| 资源详情 | `GET /api/v1/resources/:id`、`GET /api/v1/resources/:id/download-url`、`POST /api/v1/resources/:id/favorite`、`GET/POST /api/v1/resources/:id/comments` |
| 上传资源 | `POST /api/v1/resources/upload-url` → PUT 直传 MinIO → `POST /api/v1/resources` |
| 我的资源 | `GET /api/v1/my/resources`、`PUT /api/v1/resources/:id`、`DELETE /api/v1/resources/:id` |
| 我的收藏 | `GET /api/v1/my/favorites` |
| 消息通知 | `GET /api/v1/notifications`、`GET /api/v1/notifications/unread-count`、`POST /api/v1/notifications/:id/read`、`POST /api/v1/notifications/read-all` |
| 管理看板 | `GET /api/v1/admin/stats` |
| 资源审核 / 管理 | `GET /api/v1/admin/resources?status=`、`POST /api/v1/admin/resources/:id/audit` |
| 用户管理 | `GET /api/v1/admin/users`、`PUT /api/v1/admin/users/:id/status` |
| 审核记录 | `GET /api/v1/admin/audits` |
