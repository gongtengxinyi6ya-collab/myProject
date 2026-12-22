// 基线压测脚本（k6）：混合读场景，恒定到达率（低于网关单 IP 限流 200 req/s，避免 429 干扰）
// 用法：GATEWAY=http://127.0.0.1:8088 k6 run deploy/stress/baseline.js
//   RATE=150（默认，req/s）  DURATION=30s（默认）
import http from 'k6/http'
import { check } from 'k6'

const GATEWAY = __ENV.GATEWAY || 'http://127.0.0.1:8080'
const RATE = parseInt(__ENV.RATE || '150')
const DURATION = __ENV.DURATION || '30s'

export const options = {
  scenarios: {
    reads: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: Math.max(20, RATE / 5),
      maxVUs: Math.max(60, RATE),
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<100'],
  },
  summaryTrendStats: ['min', 'avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
}

export default function () {
  const kind = Math.random()
  let res
  if (kind < 0.55) {
    res = http.get(`${GATEWAY}/api/v1/search/resources?q=%E6%95%B0%E5%AD%A6&page=1&pageSize=12`)
  } else if (kind < 0.85) {
    res = http.get(`${GATEWAY}/api/v1/resources/2`)
  } else {
    res = http.get(`${GATEWAY}/api/v1/search/hot?limit=8`)
  }
  check(res, {
    'status 200': (r) => r.status === 200,
    'code 0': (r) => r.body && r.body.includes('"code":0'),
  })
}
