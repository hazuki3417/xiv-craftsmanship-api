import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';

const fixtures = JSON.parse(open('./fixtures/responses.json'));
const phase = __ENV.TEST_PHASE;
const cases = fixtures.filter(c => c.phase === phase);
if (!['normal', 'db-down'].includes(phase)) throw new Error('Invalid TEST_PHASE');
const expectedCount = phase === 'normal' ? 37 : 2;
if (cases.length !== expectedCount || fixtures.length !== 39 ||
    new Set(fixtures.map(c => c.id)).size !== 39) throw new Error('Incomplete fixture set');
if (!__ENV.BASE_URL) throw new Error('BASE_URL is required');

const executed = new Counter('contract_cases_executed');
export const options = {
  scenarios: { contract: { executor: 'shared-iterations', vus: 1, iterations: 1, maxDuration: '10m' } },
  thresholds: { checks: ['rate==1'], contract_cases_executed: ['count==' + expectedCount] },
  maxRedirects: 0,
};

function difference(a, b, path = '$') {
  if (a === b) return null;
  if (a === null || b === null || typeof a !== typeof b ||
      typeof a !== 'object' || Array.isArray(a) !== Array.isArray(b)) return path;
  const ak = Object.keys(a).sort(), bk = Object.keys(b).sort();
  if (Array.isArray(a) && a.length !== b.length) return path + '.length';
  if (ak.length !== bk.length || ak.some((k, i) => k !== bk[i])) return path + ' (keys)';
  for (const k of ak) {
    const d = difference(a[k], b[k], path + '[' + k + ']');
    if (d !== null) return d;
  }
  return null;
}

export default function () {
  for (const c of cases) {
    let diff = 'response not received';
    try {
      const res = http.request(c.method, __ENV.BASE_URL + c.path, null, {
        redirects: 0, timeout: '90s', tags: { case_id: c.id, name: c.id },
        responseCallback: http.expectedStatuses(c.status),
      });
      const contentType = Object.keys(res.headers || {}).find(k => k.toLowerCase() === 'content-type');
      const actualType = contentType ? res.headers[contentType] : '';
      let bodyMatches = false;
      try {
        diff = c.json ? difference(res.json(), c.body) : (res.body === c.body ? null : '$ (text)');
        bodyMatches = diff === null;
      } catch (e) { diff = String(e); }
      const ok = check(res, {
        'HTTP status': r => r.status === c.status && !r.error_code,
        'Content-Type': () => actualType.toLowerCase() === c.contentType.toLowerCase(),
        'response body': () => bodyMatches,
        'independent count/hasMore': r => {
          if (c.count === undefined) return true;
          try { const j = r.json(); return Array.isArray(j.items) && j.items.length === c.count && j.hasMore === c.hasMore; }
          catch (_) { return false; }
        },
      }, { case_id: c.id });
      console.log(c.id + ' ' + (ok ? 'PASS' : 'FAIL') + ' status=' + res.status + ' difference=' + diff);
    } catch (e) {
      check(false, { 'request completed': v => v }, { case_id: c.id });
      console.error(c.id + ' ' + String(e));
    } finally { executed.add(1); }
  }
}
