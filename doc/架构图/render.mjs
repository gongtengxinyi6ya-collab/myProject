// 将 doc/架构图/src/*.mmd 渲染为高清 PNG（doc/架构图/png/*.png）
// 依赖：系统 Chromium + web/node_modules/puppeteer-core + 本地 vendor/mermaid.min.js（无外网也可用）
// 用法：node doc/架构图/render.mjs [单个 .mmd 文件名]
import { createRequire } from 'node:module'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const require = createRequire(path.join(__dirname, '../../web/package.json'))
const puppeteer = require('puppeteer-core')

const SRC = path.join(__dirname, 'src')
const OUT = path.join(__dirname, 'png')
const MERMAID_JS = path.join(__dirname, 'vendor/mermaid.min.js')
fs.mkdirSync(OUT, { recursive: true })

const only = process.argv[2]
const files = fs.readdirSync(SRC).filter((f) => f.endsWith('.mmd') && (!only || f === only)).sort()

const browser = await puppeteer.launch({
  executablePath: '/usr/bin/chromium',
  headless: 'new',
  args: ['--no-sandbox', '--disable-dev-shm-usage', '--disable-gpu', '--lang=zh-CN'],
  defaultViewport: { width: 1600, height: 1200, deviceScaleFactor: 2 },
})
const page = await browser.newPage()
page.on('pageerror', (e) => console.log('[pageerror]', e.message))
page.on('console', (m) => { if (m.type() === 'error') console.log('[console.error]', m.text()) })

for (const f of files) {
  const code = fs.readFileSync(path.join(SRC, f), 'utf8')
  await page.setContent(`<!DOCTYPE html><html><head><meta charset="utf-8">
<style>
  html, body { margin: 0; padding: 24px; background: #ffffff;
    font-family: "Noto Sans CJK SC", "Source Han Sans CN", "PingFang SC", "Microsoft YaHei", sans-serif; }
  #container svg { max-width: none !important; height: auto; }
</style></head><body>
<div id="container"><pre class="mermaid">${code.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')}</pre></div>
</body></html>`, { waitUntil: 'load' })
  // 直接内联 mermaid 脚本，避免 about:blank 页面加载 file:// 资源被 Chromium 拦截
  await page.addScriptTag({ path: MERMAID_JS })

  await page.evaluate(async () => {
    mermaid.initialize({
      startOnLoad: false,
      theme: 'base',
      securityLevel: 'loose',
      fontFamily: '"Noto Sans CJK SC", "Source Han Sans CN", "PingFang SC", "Microsoft YaHei", sans-serif',
      themeVariables: {
        fontFamily: '"Noto Sans CJK SC", "Source Han Sans CN", "PingFang SC", "Microsoft YaHei", sans-serif',
        fontSize: '15px',
        primaryColor: '#e8f1ff',
        primaryBorderColor: '#2f6feb',
        primaryTextColor: '#1f2937',
        lineColor: '#4b5563',
        secondaryColor: '#f3f6fb',
        tertiaryColor: '#ffffff',
        clusterBkg: '#f7f9fc',
        clusterBorder: '#b9c4d4',
        edgeLabelBackground: '#ffffff',
      },
      flowchart: { htmlLabels: true, curve: 'basis', padding: 14, nodeSpacing: 36, rankSpacing: 52 },
      sequence: { useMaxWidth: false, actorMargin: 50, messageMargin: 38, showSequenceNumbers: false },
      er: { useMaxWidth: false },
    })
    await mermaid.run({ querySelector: '#container .mermaid' })
  })

  const svg = await page.$('#container svg')
  if (!svg) { console.log('render failed:', f); continue }
  const box = await svg.boundingBox()
  const outFile = path.join(OUT, f.replace(/\.mmd$/, '.png'))
  await svg.screenshot({ path: outFile })
  console.log(`saved ${path.relative(process.cwd(), outFile)}  (${Math.round(box.width)}x${Math.round(box.height)} css px, @2x)`)
}

await browser.close()
