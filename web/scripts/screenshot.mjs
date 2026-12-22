// 使用系统 Chromium 对前端各页面截图，产出“系统终端应用图”素材
// 用法：node scripts/screenshot.mjs [输出目录]
import puppeteer from 'puppeteer-core'
import fs from 'node:fs'
import path from 'node:path'

const BASE = process.env.WEB_BASE || 'http://127.0.0.1:5173'
const OUT = process.argv[2] || path.resolve('../doc/screenshots')
fs.mkdirSync(OUT, { recursive: true })

const browser = await puppeteer.launch({
  executablePath: '/usr/bin/chromium',
  headless: 'new',
  args: ['--no-sandbox', '--disable-dev-shm-usage', '--disable-gpu', '--lang=zh-CN'],
  defaultViewport: { width: 1440, height: 900 },
})

const page = await browser.newPage()
page.on('pageerror', (e) => console.log('[pageerror]', e.message))
page.on('console', (m) => { if (m.type() === 'error') console.log('[console.error]', m.text()) })

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function shot(name, fullPage = false) {
  await sleep(900)
  const file = path.join(OUT, name)
  await page.screenshot({ path: file, fullPage })
  console.log('saved', file)
}

// 通过接口拿 token，写入 localStorage 模拟登录态
async function login(username, password) {
  const res = await fetch(`${BASE}/api/v1/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password }),
  })
  const body = await res.json()
  if (body.code !== 0) throw new Error(`login failed: ${body.message}`)
  await page.evaluate(({ token, user }) => {
    localStorage.setItem('educloud_token', token)
    localStorage.setItem('educloud_user', JSON.stringify(user))
  }, body.data)
  return body.data
}

async function goto(p, hash) {
  await page.goto(`${BASE}${p}`, { waitUntil: 'networkidle0', timeout: 30000 })
  await sleep(700)
}

// 1. 登录页（未登录）
await goto('/login')
await shot('01-login.png')

// 2. 未登录首页
await page.evaluate(() => localStorage.clear())
await goto('/')
await shot('02-home-guest.png')

// 3. 资源检索（未登录）
await goto('/resources?q=数学&subject=数学')
await shot('03-resource-list.png')

// 4. 资源详情（未登录）
await goto('/resources/2')
await shot('04-resource-detail.png', true)

// 5. 登录页（注册 tab）
await goto('/login?tab=register')
await shot('05-register.png')

// 6. 学生登录：首页、我的收藏、通知、上传页
await goto('/login')
await login('demo_student_chen', 'demo123456')
await goto('/')
await shot('06-home-student.png')
await goto('/my/favorites')
await shot('07-my-favorites.png')
await goto('/upload')
await shot('08-upload.png')

// 7. 教师登录：我的资源、通知
await goto('/login')
await page.evaluate(() => localStorage.clear())
await login('demo_teacher_wang', 'demo123456')
await goto('/my/resources')
await shot('09-my-resources.png', true)
await goto('/notifications')
await shot('10-notifications.png')
await goto('/resources/2')
await shot('11-detail-logged-in.png', true)

// 8. 管理员：看板、审核、资源管理、用户管理、审核记录
await goto('/login')
await page.evaluate(() => localStorage.clear())
await login('admin', 'admin123')
await goto('/admin/dashboard')
await shot('12-admin-dashboard.png', true)
await goto('/admin/audit')
await shot('13-admin-audit.png')
await goto('/admin/resources')
await shot('14-admin-resources.png')
await goto('/admin/users')
await shot('15-admin-users.png')
await goto('/admin/audit-logs')
await shot('16-admin-audit-logs.png')

await browser.close()
console.log('done ->', OUT)
