// 将 doc/设计报告.html 打印为 A4 PDF（doc/设计报告.pdf）
// 依赖：系统 Chromium + web/node_modules/puppeteer-core
// 用法：node doc/print-report.mjs
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import fs from 'node:fs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const require = createRequire(path.join(__dirname, '../web/package.json'))
const puppeteer = require('puppeteer-core')

const HTML = path.join(__dirname, '设计报告.html')
const PDF = path.join(__dirname, '设计报告.pdf')
if (!fs.existsSync(HTML)) {
  console.error('未找到 设计报告.html，请先执行 python3 doc/build-report.py')
  process.exit(1)
}

const browser = await puppeteer.launch({
  executablePath: '/usr/bin/chromium',
  headless: 'new',
  args: ['--no-sandbox', '--disable-dev-shm-usage', '--disable-gpu', '--lang=zh-CN'],
})
const page = await browser.newPage()
await page.goto(pathToFileURL(HTML).href, { waitUntil: 'load' })
await page.emulateMediaType('print')
await page.pdf({
  path: PDF,
  format: 'A4',
  printBackground: true,
  displayHeaderFooter: true,
  headerTemplate: '<div style="font-size:8px;width:100%;text-align:center;color:#94a3b8;">EduCloud 智慧教育资源共享平台设计报告</div>',
  footerTemplate: '<div style="font-size:8px;width:100%;text-align:center;color:#94a3b8;"><span class="pageNumber"></span> / <span class="totalPages"></span></div>',
  margin: { top: '16mm', bottom: '16mm', left: '14mm', right: '14mm' },
})
await browser.close()
const st = fs.statSync(PDF)
console.log(`saved ${path.relative(process.cwd(), PDF)}  (${(st.size / 1024 / 1024).toFixed(1)} MB)`)
