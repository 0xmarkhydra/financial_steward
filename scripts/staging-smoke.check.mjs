import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { createServer } from 'node:http';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

// Run with node --test. Exercise the real script against an in-memory HTTP server only.
async function runSmoke({ optIn, cleanup = 'ok', registration = 'ok', login = 'ok', logout = 'ok' } = {}) {
  const requests = [];
  let account;
  let origin;
  let oauthState;
  let issued = false;
  let session = 'local-session-token';
  let nextId = 0;
  let settled = false;
  let payoutKey;
  let revision = 0;
  let state = { version: 1, transactions: [], receivables: [], debts: [], payments: [], phuongGroups: [], phuongEntries: [], cashPlans: [], agentChat: [] };
  const events = [];
  const json = (res, status, data, headers = {}) => {
    res.writeHead(status, { 'content-type': 'application/json', ...headers });
    res.end(JSON.stringify(data));
  };
  const text = (res, status, data, headers = {}) => {
    res.writeHead(status, { 'content-type': 'text/plain', ...headers });
    res.end(data);
  };
  const result = (res, data) => json(res, 200, { result: data });
  const ok = (res, data = {}) => result(res, { isError: false, content: [{ type: 'text', text: JSON.stringify(data) }] });
  const bad = (res, extra = {}) => result(res, { isError: true, ...extra });
  const id = () => `local-${++nextId}`;
  const tools = ['record_loan_given', 'update_debt', 'get_financial_summary', 'list_upcoming_payments', 'suggest_spending_budget', 'analyze_spending_behavior'].map(name => ({
    name, _meta: { securitySchemes: [{ scopes: ['finance:write'] }] },
  }));
  const server = createServer(async (req, res) => {
    try {
      const chunks = [];
      for await (const chunk of req) chunks.push(chunk);
      const raw = Buffer.concat(chunks).toString();
      const path = new URL(req.url, origin);
      const auth = req.headers.authorization?.replace(/^Bearer /, '');
      const body = req.headers['content-type']?.includes('application/json') ? JSON.parse(raw) : Object.fromEntries(new URLSearchParams(raw));
      requests.push({ method: req.method, path: path.pathname });
      if (path.pathname === '/healthz') {
        return req.headers.origin === 'https://invalid.example' ? json(res, 403, {}) : json(res, 200, { status: 'ok' });
      }
      if (path.pathname === '/') return text(res, 200, 'src="flutter_bootstrap.js?v=0123456789abcdef" rel="manifest"');
      if (req.url === '/flutter_bootstrap.js?v=0123456789abcdef') return text(res, 200, 'main.dart.js?v=0123456789abcdef');
      if (req.url === '/main.dart.js?v=0123456789abcdef') return text(res, 200, origin);
      if (path.pathname === '/missing-build-asset.js') return text(res, 404, 'missing');
      if (path.pathname === '/legacy/') return text(res, 200, 'id="root" /legacy/assets/');
      if (path.pathname === '/manifest.json') return json(res, 200, { display: 'standalone', id: '/', icons: [{}, {}] });
      if (path.pathname === '/sw.js') return text(res, 200, 'registration.unregister');
      if (['/manifest.webmanifest', '/retire-legacy-worker.js', '/icons/Icon-192.png', '/icons/Icon-512.png', '/apple-touch-icon.png'].includes(path.pathname)) return text(res, 200, 'resource');
      if (path.pathname === '/api/v1/auth/register' && req.method === 'OPTIONS') return json(res, 204, {}, { 'access-control-allow-origin': origin });
      if (path.pathname === '/.well-known/oauth-protected-resource/mcp') return json(res, 200, { resource: origin + '/mcp', authorization_servers: [origin] });
      if (path.pathname === '/.well-known/oauth-authorization-server') return json(res, 200, { issuer: origin, authorization_endpoint: origin + '/oauth/authorize', token_endpoint: origin + '/oauth/token', registration_endpoint: origin + '/oauth/register', code_challenge_methods_supported: ['S256'] });
      if (path.pathname === '/oauth/register') return body.client_name === 'ChatGPT QA' ? json(res, 201, { client_id: 'local-client', token_endpoint_auth_method: 'none' }) : json(res, 400, {});
      if (path.pathname === '/oauth/authorize' && req.method === 'GET') {
        oauthState = path.searchParams.get('state');
        return text(res, 200, 'Đăng nhập và cấp quyền name="grant_write" value="yes" name="grant_offline" value="yes" name="request_id" value="local-request"');
      }
      if (path.pathname === '/oauth/authorize') {
        if (body.request_id === 'invalid') return text(res, req.headers.origin === origin ? 400 : 403, 'invalid');
        const callback = new URL('https://chatgpt.com/connector_platform_oauth_redirect');
        for (const [key, value] of Object.entries({ iss: origin, state: oauthState, code: 'local-code' })) callback.searchParams.set(key, value);
        return text(res, 303, '', { location: callback.href });
      }
      if (path.pathname === '/oauth/token') {
        if (body.grant_type === 'authorization_code') {
          if (issued) return json(res, 400, {});
          issued = true;
          return json(res, 200, { access_token: 'local-access-token', refresh_token: 'local-refresh-token', scope: 'finance:write offline_access' });
        }
        return json(res, 200, { access_token: 'local-refreshed-token', refresh_token: 'local-refreshed-refresh-token', scope: 'finance:write offline_access' });
      }
      if (path.pathname === '/api/v1/auth/register') {
        account = body;
        if (registration === 'disconnect') return req.socket.destroy();
        if (registration === 'missing-token') return json(res, 201, { token: null, password: body.password });
        return json(res, 201, { token: session });
      }
      if (path.pathname === '/api/v1/auth/login') {
        if (login === 'fail') return json(res, 503, {});
        if (!account || body.email !== account.email || body.password !== account.password) return json(res, 401, {});
        session = 'local-new-session-token';
        return json(res, 200, { token: session });
      }
      if (path.pathname === '/api/v1/account' && req.method === 'DELETE') {
        if (!auth || auth !== session || body.password !== account.password) return json(res, 401, {});
        if (cleanup === 'disconnect') return req.socket.destroy();
        return json(res, cleanup === 'fail' ? 503 : 200, { deleted: cleanup === 'ok' });
      }
      if (path.pathname === '/api/v1/auth/logout') {
        session = null;
        if (logout === 'disconnect') return req.socket.destroy();
        return json(res, 200, {});
      }
      if (path.pathname === '/api/v1/me') return json(res, 200, { user: { email: account.email } });
      if (path.pathname === '/api/v1/journal') return json(res, 200, { events });
      if (path.pathname === '/api/v1/state') {
        if (!auth || auth !== session) return json(res, 401, {});
        if (req.method === 'PUT') {
          if (body.revision !== revision) return json(res, 409, {});
          state = body.data;
          revision++;
          for (const item of state.transactions) events.push({ eventType: 'transaction', action: 'created', amount: item.amount });
          for (const item of state.phuongGroups) events.push({ eventType: 'phuong_group', action: 'created', recordId: item.id });
          for (const item of state.phuongEntries) events.push({ eventType: 'phuong_entry', action: 'created', recordId: item.id });
          for (const item of state.cashPlans) events.push({ eventType: 'cash_plan', action: item.status === 'completed' ? 'updated' : 'created', recordId: item.id });
          return json(res, 200, { revision });
        }
        return json(res, 200, { data: state, revision });
      }
      if (path.pathname === '/mcp') {
        if (!auth || auth === 'local-access-token' && body.id === 32) return json(res, 401, {}, { 'www-authenticate': 'oauth-protected-resource/mcp' });
        if (body.method === 'tools/list') return result(res, { tools });
        const { name, arguments: args } = body.params;
        if (name === 'record_loan_given') {
          if (auth === session) return bad(res, { _meta: { 'mcp/www_authenticate': ['insufficient_scope'] } });
          if (args.amount === 1) return bad(res);
          if (!state.receivables.length) state.receivables.push({ id: id(), receipts: [] });
          return ok(res, { record: state.receivables[0] });
        }
        if (name === 'record_loan_repayment') {
          state.receivables[0].receipts.push({ amount: args.amount });
          return ok(res);
        }
        if (name === 'record_debt') {
          const debt = { id: id(), balance: 50000000 };
          state.debts.push(debt);
          return ok(res, { record: debt });
        }
        if (name === 'update_debt') {
          Object.assign(state.debts[0], { origin: 'opening_spent', repaymentType: 'interest_only' });
          return ok(res, { saved: true, revision: 1, record: { affectedRecord: state.debts[0] } });
        }
        if (name === 'remove_duplicate_debt') {
          state.debts = state.debts.filter(debt => debt.id === args.keepDebtId);
          return ok(res, { revision: 2 });
        }
        if (name === 'create_phuong_group') return ok(res, { record: { id: id() } });
        if (name === 'create_cash_plan') {
          const plan = { id: id(), status: 'planned' };
          state.cashPlans.push(plan);
          return ok(res, { record: plan });
        }
        if (name === 'activate_phuong_group') {
          for (const plan of state.cashPlans) plan.status = 'cancelled';
          return ok(res, { record: {} });
        }
        if (name === 'set_phuong_payout_plan') return ok(res, { record: {} });
        if (name === 'get_phuong_projection') return ok(res, { date: args.round === 2 ? '2026-01-20' : '2026-04-20', projection: { expectedIn: args.round === 2 && !settled ? 140000000 : 0, expectedOut: args.round === 3 ? 23000000 : 0 } });
        if (name === 'record_phuong_entry') {
          if (args.kind === 'contribution' || payoutKey && payoutKey !== args.requestKey) return bad(res);
          payoutKey = args.requestKey;
          if (!settled) state.phuongEntries.push({ id: id(), groupId: args.groupId });
          settled = true;
          return ok(res, { record: state.phuongEntries[0] });
        }
        if (name === 'analyze_spending_behavior') return ok(res, { currency: 'VND', impulsiveOrEmotionDrivenSpent: 12500 });
        if (name === 'suggest_spending_budget') {
          const now = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Ho_Chi_Minh', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
          const [year, month] = now.split('-').map(Number);
          return ok(res, { currency: 'VND', phuongCommitmentThisMonth: Math.min(30, new Date(Date.UTC(year, month, 0)).getUTCDate()) * 200000 });
        }
        return ok(res, { currency: 'VND' });
      }
      return json(res, 404, {});
    } catch {
      res.destroy();
    }
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  origin = `http://127.0.0.1:${server.address().port}`;
  try {
    const child = spawn(process.execPath, [fileURLToPath(new URL('./staging-smoke.mjs', import.meta.url))], {
      env: { ...process.env, NODE_OPTIONS: '', SMOKE_WEB_URL: origin, SMOKE_API_URL: origin, SMOKE_ALLOW_OAUTH_CLIENT: optIn },
    });
    let output = '';
    child.stdout.on('data', chunk => { output += chunk; });
    child.stderr.on('data', chunk => { output += chunk; });
    const [code] = await once(child, 'close');
    return { code, output, requests, account };
  } finally {
    server.closeAllConnections();
    server.close();
    await once(server, 'close');
  }
}

test('no explicit OAuth opt-in means no HTTP requests', async () => {
  for (const optIn of [undefined, 'yes']) {
    const run = await runSmoke({ optIn });
    assert.notEqual(run.code, 0);
    assert.deepEqual(run.requests, []);
    assert.match(run.output, /OAuth client/i);
    assert.match(run.output, /remain|persistent|not deleted/i);
    assert.doesNotMatch(run.output, /SUCCESS/);
  }
});

test('explicit opt-in executes all checks and deletes the account', async () => {
  const run = await runSmoke({ optIn: '1' });
  assert.equal(run.code, 0, run.output);
  assert.match(run.output, /SUCCESS:/);
  assert.ok(run.requests.some(req => req.path === '/oauth/register' && req.method === 'POST'));
  assert.ok(run.requests.some(req => req.path === '/api/v1/account' && req.method === 'DELETE'));
  assert.ok(!run.output.includes(run.account.password));
  assert.ok(!run.output.includes('local-session-token'));
});

test('unconfirmed deletion or network loss during cleanup cannot report success', async () => {
  for (const cleanup of ['fail', 'disconnect', 'not-deleted']) {
    const run = await runSmoke({ optIn: '1', cleanup });
    assert.notEqual(run.code, 0, run.output);
    assert.match(run.output, /cleanup/i);
    assert.doesNotMatch(run.output, /SUCCESS/);
    assert.ok(!run.output.includes(run.account.password));
    assert.ok(!run.output.includes('local-new-session-token'));
  }
});

test('a lost registration response recovers the account using its generated credentials', async () => {
  for (const registration of ['disconnect', 'missing-token']) {
    const run = await runSmoke({ optIn: '1', registration });
    assert.notEqual(run.code, 0);
    assert.ok(run.requests.some(req => req.path === '/api/v1/auth/login'));
    assert.ok(run.requests.some(req => req.path === '/api/v1/account' && req.method === 'DELETE'));
    assert.doesNotMatch(run.output, /SUCCESS/);
    assert.ok(!run.output.includes(run.account.password));
  }
});

test('a lost registration response with failed recovery identifies the account needing manual cleanup', async () => {
  const run = await runSmoke({ optIn: '1', registration: 'disconnect', login: 'fail' });
  assert.notEqual(run.code, 0);
  assert.match(run.output, /cleanup/i);
  assert.ok(run.output.includes(run.account.email));
  assert.ok(!run.output.includes(run.account.password));
  assert.doesNotMatch(run.output, /SUCCESS/);
});

test('a failed relogin after logout is retried for account cleanup', async () => {
  const run = await runSmoke({ optIn: '1', login: 'fail' });
  assert.notEqual(run.code, 0);
  assert.equal(run.requests.filter(req => req.path === '/api/v1/auth/login').length, 2);
  assert.match(run.output, /cleanup/i);
  assert.ok(run.output.includes(run.account.email));
  assert.ok(!run.output.includes(run.account.password));
});

test('logout response loss retries cleanup with a fresh session', async () => {
  const run = await runSmoke({ optIn: '1', logout: 'disconnect' });
  assert.notEqual(run.code, 0);
  assert.ok(run.requests.some(req => req.path === '/api/v1/auth/login'));
  assert.equal(run.requests.filter(req => req.path === '/api/v1/account' && req.method === 'DELETE').length, 2);
  assert.match(run.output, /CLEANUP disposed/i);
  assert.doesNotMatch(run.output, /account may remain/i);
  assert.doesNotMatch(run.output, /SUCCESS/);
});
