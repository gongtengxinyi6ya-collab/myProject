// 写入路径压测（k6）：登录 → 资源详情/评论/收藏等写操作（需在种子数据之后运行）
// 用法：GATEWAY=http://127.0.0.1:8088 k6 run deploy/stress/writes.js
// 压测结束后执行 deploy/stress/cleanup.sh 清理压测产生的评论并复位收藏状态
import http from 'k6/http'
import { check } from 'k6'

const GATEWAY = __ENV.GATEWAY || 'http://127.0.0.1:8080'
const RESOURCE_ID = __ENV.RESOURCE_ID || '2'
const RATE = parseInt(__ENV.RATE || '40')
const DURATION = __ENV.DURATION || '20s'

export const options = {
  scenarios: {
    writes: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: Math.max(10, RATE / 4),
      maxVUs: Math.max(30, RATE),
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    // 写路径经过 MySQL 事务与账号状态缓存，P95 阈值放宽于读基线（实测约 10~40ms）
    http_req_duration: ['p(95)<150'],
  },
  summaryTrendStats: ['min', 'avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
}

export function setup() {
  const res = http.post(`${GATEWAY}/api/v1/auth/login`, JSON.stringify({ username: 'demo_student_chen', password: 'demo123456' }), {
    headers: { 'Content-Type': 'application/json' },
  })
  const token = res.json('data.token')
  if (!token) throw new Error('login failed: ' + res.body)
  return { token }
}

export default function (data) {
  const headers = { Authorization: `Bearer ${data.token}`, 'Content-Type': 'application/json' }
  const kind = Math.random()
  let res
  if (kind < 0.5) {
    res = http.post(`${GATEWAY}/api/v1/resources/${RESOURCE_ID}/comments`, JSON.stringify({ content: `压测评论 ${Date.now()}` }), { headers })
  } else if (kind < 0.8) {
    res = http.post(`${GATEWAY}/api/v1/resources/${RESOURCE_ID}/favorite`, null, { headers })
  } else {
    res = http.get(`${GATEWAY}/api/v1/my/favorites`, { headers })
  }
  check(res, { 'status 200': (r) => r.status === 200 })
}
