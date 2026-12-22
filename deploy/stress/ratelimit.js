// 网关限流验证（k6）：超过 200 req/s/IP 时返回 HTTP 429（业务码 42900）
// 用法：GATEWAY=http://127.0.0.1:8088 k6 run deploy/stress/ratelimit.js
//   RATE=300（默认，req/s）  DURATION=15s（默认）
import http from 'k6/http'
import { Counter } from 'k6/metrics'

const GATEWAY = __ENV.GATEWAY || 'http://127.0.0.1:8088'
const RATE = parseInt(__ENV.RATE || '300')
const DURATION = __ENV.DURATION || '15s'

// 429 属于预期的限流保护结果，不计为失败
http.setResponseCallback(http.expectedStatuses(200, 429))

const status200 = new Counter('rate_200')
const status429 = new Counter('rate_429')

export const options = {
  scenarios: {
    burst: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: Math.max(50, RATE / 3),
      maxVUs: Math.max(200, RATE * 2),
    },
  },
  thresholds: {
    // 超过全站 200 req/s/IP 限流时，必须出现 429（否则压测未真正触达限流阈值，脚本应失败提示）
    rate_429: ['count>0'],
  },
  summaryTrendStats: ['min', 'avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
}

export default function () {
  const res = http.get(`${GATEWAY}/api/v1/search/facets`)
  if (res.status === 429) status429.add(1)
  else if (res.status === 200) status200.add(1)
}
