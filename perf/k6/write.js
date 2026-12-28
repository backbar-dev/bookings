// A signed-in person follows the Bookings form to save a sailing plan.
// make perf runs this against the local app.
import http from 'k6/http';
import { check } from 'k6';

const BASE = __ENV.BASE || 'http://127.0.0.1:8090';
// The app's PUBLIC_URL, which a write's Origin must match.
const ORIGIN = __ENV.ORIGIN || BASE;

export const options = {
  scenarios: {
    write: {
      executor: 'constant-arrival-rate',
      rate: 10,
      timeUnit: '1s',
      duration: '30s',
      preAllocatedVUs: 10,
      maxVUs: 50,
    },
  },
  thresholds: {
    'http_req_duration{route:booking-form}': ['p(95)<200', 'p(99)<500'],
    'http_req_duration{route:add-booking}': ['p(95)<200', 'p(99)<500'],
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
    dropped_iterations: ['count<1'],
  },
};

export default function () {
  const n = (__VU % 50) + 1;
  const headers = {
    'Remote-Email': `person${n}@example.org`,
    'Remote-User': `person${n}@example.org`,
    'Remote-Roles': 'user',
  };
  const form = http.get(`${BASE}/bookings`, { headers, tags: { route: 'booking-form' } });
  const html = form.body || '';
  const attempt = html.match(/name="attempt" value="([^"]+)"/);
  const day = html.match(/<option value="(\d{4}-\d{2}-\d{2})"/);
  if (!check(form, { 'planner available': (r) => r.status === 200 && !!attempt && !!day })) return;

  const purpose = `Sailing practice ${__VU}-${__ITER}`;
  const saved = http.post(`${BASE}/bookings`, {
    day: day[1], session: 'Morning', purpose, attempt: attempt[1],
  }, {
    headers: { ...headers, Origin: ORIGIN, 'Sec-Fetch-Site': 'same-origin', 'HX-Request': 'true' },
    tags: { route: 'add-booking' },
  });
  check(saved, {
    'plan saved': (r) => r.status === 200 && (r.body || '').includes('data-receipt')
      && r.body.split('</li>').some((row) => row.includes('Active plan') && row.includes(`>${purpose}</p>`)),
  });
}
