import http from 'k6/http';
import { check } from 'k6';

const config = JSON.parse(open('./config.json'));
const fixtures = JSON.parse(open('/tests/fixtures/responses.json'));
const mode = __ENV.MODE || 'measure';
const target = __ENV.TARGET || 'all';
if (!['measure', 'test'].includes(mode)) throw new Error('Invalid MODE: ' + mode);
if (!['all', 'search', 'recipe'].includes(target)) throw new Error('Invalid TARGET: ' + target);
if (__ENV.BASE_URL !== 'http://api:8080') throw new Error('Use the isolated Compose API');

const cases = target === 'all'
  ? [...config.cases.search, ...config.cases.recipe]
  : config.cases[target];
const scenarios = {};
const thresholds = {
  checks: ['rate==1'],
  http_req_failed: ['rate==0'],
  dropped_iterations: ['count==0'],
};

let start = 0;
for (const caseId of cases) {
  const fixture = fixtures.find(c =>
    c.id === caseId && c.phase === 'normal' && c.method === 'GET' && c.status === 200);
  if (!fixture) throw new Error('Missing normal GET fixture: ' + caseId);

  for (const [phase, duration] of [
    ['warmup', config.warmup_seconds],
    ['measurement', config.measurement_seconds],
  ]) {
    const name = caseId + '_' + phase;
    // k6 schedules the phases; each leaves time for in-flight requests.
    scenarios[name] = {
      executor: 'constant-arrival-rate',
      startTime: start + 's',
      rate: config.rate,
      timeUnit: '1s',
      duration: duration + 's',
      preAllocatedVUs: config.preallocated_vus,
      maxVUs: config.preallocated_vus,
      gracefulStop: config.graceful_stop_seconds + 's',
      env: { CASE_PATH: fixture.path, CASE_ID: caseId },
      tags: { case_id: caseId, phase },
    };
    // Require activity in each scenario, not an exact number of requests.
    thresholds['http_reqs{scenario:' + name + '}'] = ['count>0'];
    if (mode === 'test' && phase === 'measurement') {
      const limit = config.p95_threshold_ms?.[caseId];
      if (!Number.isFinite(limit) || limit <= 0) throw new Error('Invalid p95 threshold for ' + caseId);
      thresholds['http_req_duration{scenario:' + name + '}'] = ['p(95)<' + limit];
    }
    start += duration + config.graceful_stop_seconds;
  }
}

export const options = {
  scenarios,
  thresholds,
  maxRedirects: 0,
  discardResponseBodies: true,
};

const expected = http.expectedStatuses(200);
export default function () {
  const res = http.get(__ENV.BASE_URL + __ENV.CASE_PATH, {
    timeout: config.timeout_seconds + 's',
    responseCallback: expected,
    tags: { name: __ENV.CASE_ID },
  });
  check(res, { 'HTTP status is 200': r => r.status === 200 });
}
