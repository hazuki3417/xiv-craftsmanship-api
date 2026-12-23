import http from 'k6/http';
import { check } from 'k6';

const config = JSON.parse(open('./config.json'));
const fixtures = JSON.parse(open('/tests/fixtures/responses.json'));
const caseId = __ENV.PERF_CASE;
const selected = fixtures.filter(c => c.id === caseId && c.phase === 'normal');
if (!Object.values(config.cases).flat().includes(caseId) ||
    selected.length !== 1 || selected[0].method !== 'GET' ||
    selected[0].status !== 200 || !selected[0].json) {
  throw new Error('Invalid performance case: ' + caseId);
}
if (__ENV.BASE_URL !== 'http://api:8080') throw new Error('Use the isolated Compose API');
const fixture = selected[0];
const expected = http.expectedStatuses(fixture.status);
const timeout = config.timeout_seconds + 's';

function scenario(phase, seconds, startSeconds) {
  return {
    executor: 'constant-arrival-rate',
    exec: 'request',
    rate: config.rate,
    timeUnit: '1s',
    duration: seconds + 's',
    startTime: startSeconds + 's',
    preAllocatedVUs: config.preallocated_vus,
    maxVUs: config.preallocated_vus,
    gracefulStop: config.graceful_stop_seconds + 's',
    tags: { phase },
  };
}

const thresholds = {
  'checks{phase:preflight}': ['rate==1'],
  'http_req_failed{phase:preflight}': ['rate==0'],
  dropped_iterations: ['count==0'],
};
for (const [phase, seconds] of [
  ['warmup', config.warmup_seconds],
  ['measurement', config.measurement_seconds],
]) {
  const count = config.rate * seconds;
  thresholds['http_reqs{phase:' + phase + '}'] = ['count==' + count];
  thresholds['iterations{phase:' + phase + '}'] = ['count==' + count];
  thresholds['checks{phase:' + phase + '}'] = ['rate==1'];
  thresholds['http_req_failed{phase:' + phase + '}'] = ['rate==0'];
}

export const options = {
  tags: { case_id: caseId },
  scenarios: {
    warmup: scenario('warmup', config.warmup_seconds, 0),
    measurement: scenario('measurement', config.measurement_seconds,
      config.warmup_seconds + config.graceful_stop_seconds),
  },
  thresholds,
  maxRedirects: 0,
  discardResponseBodies: true,
};

// Compare the reviewed response before the load starts, not on the hot path.
function equal(a, b) {
  if (a === b) return true;
  if (a === null || b === null || typeof a !== 'object' ||
      typeof b !== 'object' || Array.isArray(a) !== Array.isArray(b)) return false;
  const ak = Object.keys(a).sort(), bk = Object.keys(b).sort();
  return ak.length === bk.length && ak.every((k, i) => k === bk[i] && equal(a[k], b[k]));
}

export function setup() {
  const res = http.get(__ENV.BASE_URL + fixture.path, {
    redirects: 0, timeout, responseType: 'text', responseCallback: expected,
    tags: { name: caseId, phase: 'preflight' },
  });
  const header = Object.keys(res.headers || {}).find(k => k.toLowerCase() === 'content-type');
  let bodyMatches = false;
  try { bodyMatches = equal(res.json(), fixture.body); } catch (_) { /* fail below */ }
  const ok = check(res, {
    'reviewed response': r => r.status === fixture.status && !!header &&
      res.headers[header].toLowerCase() === fixture.contentType.toLowerCase() && bodyMatches,
  }, { phase: 'preflight' });
  if (!ok) throw new Error('Preflight response differs from reviewed fixture: ' + caseId);
}

export function request() {
  const res = http.get(__ENV.BASE_URL + fixture.path, {
    redirects: 0, timeout, responseType: 'none', responseCallback: expected,
    tags: { name: caseId },
  });
  check(res, { 'HTTP status': r => r.status === fixture.status });
}
