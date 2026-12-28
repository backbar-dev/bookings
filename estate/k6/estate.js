// The estate's load, run by scripts/estate.sh; the settings and what the
// load does are in docs/PERFORMANCE.md, "The estate on one small server".
// The thresholds never fail: they exist so that k6 reports each app's
// figures, and estate/result applies the pass rules.
import http from 'k6/http';
import { check } from 'k6';

const BASE = __ENV.BASE || 'http://127.0.0.1:80';
const APPS = Number(__ENV.APPS || 6);
const RATE = Number(__ENV.RATE_PER_APP || 5);
const NOISY = Number(__ENV.NOISY_FACTOR || 1);
const DURATION = __ENV.DURATION || '60s';

const scenarios = {};
const thresholds = {
  http_req_duration: ['p(95)>=0'],
  http_req_failed: ['rate>=0'],
  'http_reqs{app:app-1,status:503}': ['count>=0'],
};
for (let i = 1; i <= APPS; i++) {
  const app = `app-${i}`;
  const rate = i === 1 ? RATE * NOISY : RATE;
  scenarios[app] = {
    executor: 'constant-arrival-rate',
    rate,
    timeUnit: '1s',
    duration: DURATION,
    preAllocatedVUs: Math.max(5, rate * 2),
    maxVUs: Math.max(20, rate * 10),
    env: { APP: app },
    tags: { app },
  };
  thresholds[`http_req_duration{app:${app}}`] = ['p(95)>=0'];
  thresholds[`http_req_failed{app:${app}}`] = ['rate>=0'];
  thresholds[`http_reqs{app:${app}}`] = ['count>=0'];
}

export const options = { scenarios, thresholds, summaryTrendStats: ['med', 'p(95)', 'p(99)', 'max'] };

// One form per worker. Use the attempt key once, on the next write.
let form;

export default function () {
  const app = __ENV.APP;
  const host = `${app}.estate`;
  const n = (__VU % 50) + 1;
  const headers = {
    Host: host,
    'Remote-Email': `person${n}@example.org`,
    'Remote-User': `person${n}@example.org`,
    'Remote-Roles': 'user',
  };
  if (__ITER % 5 === 4 && form && form.host === host) {
    const { day, attempt } = form;
    form = null;
    const purpose = `Estate practice ${__VU}-${__ITER}`;
    const res = http.post(`${BASE}/bookings`, { day, session: 'Morning', purpose, attempt }, {
      headers: { ...headers, Origin: `https://${host}`, 'Sec-Fetch-Site': 'same-origin', 'HX-Request': 'true' },
    });
    check(res, { saved: (r) => r.status === 503 ||
      (r.status === 200 && (r.body || '').includes('data-receipt')
        && r.body.split('</li>').some((row) => row.includes('Active plan') && row.includes(`>${purpose}</p>`))) });
    return;
  }
  const res = http.get(`${BASE}/bookings`, { headers });
  const html = res.body || '';
  const attempt = html.match(/name="attempt" value="([^"]+)"/);
  const day = html.match(/<option value="(\d{4}-\d{2}-\d{2})"/);
  form = res.status === 200 && attempt && day ? { host, day: day[1], attempt: attempt[1] } : null;
  check(res, { read: (r) => !!form || r.status === 503 });
}
