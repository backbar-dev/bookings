// A signed-in person opens the Bookings app and reads their saved plans.
// make perf runs this against the local app.
import http from 'k6/http';
import { check } from 'k6';

const BASE = __ENV.BASE || 'http://127.0.0.1:8090';

export const options = {
  scenarios: {
    browse: {
      executor: 'constant-arrival-rate',
      rate: 20,
      timeUnit: '1s',
      duration: '30s',
      preAllocatedVUs: 20,
      maxVUs: 100,
    },
  },
  thresholds: {
    'http_req_duration{route:home}': ['p(95)<200', 'p(99)<500'],
    'http_req_duration{route:bookings}': ['p(95)<200', 'p(99)<500'],
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
    dropped_iterations: ['count<1'],
  },
};

// The app trusts the identity headers the gateway sets; k6 sets them here.
function person() {
  const n = (__VU % 50) + 1;
  return {
    'Remote-Email': `person${n}@example.org`,
    'Remote-User': `person${n}@example.org`,
    'Remote-Roles': 'user',
  };
}

export default function () {
  const headers = person();
  const home = http.get(`${BASE}/`, { headers, tags: { route: 'home' } });
  check(home, { 'home 200': (r) => r.status === 200 });
  const bookings = http.get(`${BASE}/bookings`, { headers, tags: { route: 'bookings' } });
  check(bookings, {
    'bookings 200': (r) => r.status === 200,
    'bookings page rendered': (r) => (r.body || '').includes('id="new-plan"') && r.body.includes('id="booking-history"'),
  });
}
