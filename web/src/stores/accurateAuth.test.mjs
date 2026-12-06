import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import { runInNewContext } from 'node:vm';
import * as solid from 'solid-js';
import ts from 'typescript';

// Execute the real store, API client, and constants with isolated module state.
// TypeScript is already a dev dependency; only fetch is replaced, never the
// production connection-state transitions or Solid's browser reactivity.
const [storeCode, apiCode, domainCode] = await Promise.all(
  ['./accurateAuth.ts', '../api.ts', '../domain.ts'].map(async (path) =>
    ts.transpileModule(await readFile(new URL(path, import.meta.url), 'utf8'), {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText,
  ),
);

function evaluate(code, globals = {}) {
  const exports = {};
  runInNewContext(code, { exports, URLSearchParams, ...globals });
  return exports;
}

function createStore() {
  const requests = [];
  const api = evaluate(apiCode, {
    fetch: (url, options) => new Promise((resolve, reject) => {
      requests.push({
        url,
        options,
        respond(body, status = 200) {
          resolve(new Response(JSON.stringify(body), {
            status,
            headers: { 'Content-Type': 'application/json' },
          }));
        },
        reject,
      });
    }),
  });
  const domain = evaluate(domainCode);
  const store = evaluate(storeCode, {
    require(name) {
      if (name === 'solid-js') return solid;
      if (name === '~/api') return api;
      if (name === '~/domain') return domain;
      throw new Error(`Unexpected store dependency: ${name}`);
    },
  });
  return { store, requests };
}

const connected = {
  enabled: true,
  connected: true,
  provider: 'web',
  accountId: 42,
  accountName: 'Fixture account',
  sessionState: 'unverified',
  database: { id: 7, alias: 'Fixture database' },
};

async function connectedStore() {
  const fixture = createStore();
  const initial = fixture.store.refreshStatus();
  fixture.requests.shift().respond(connected);
  await initial;
  return fixture;
}

test('pending session validation preserves the active connection and database', async () => {
  const { store, requests } = await connectedStore();
  const validation = store.verifyStatus(42);

  assert.equal(store.activeStatus().connected, true);
  assert.equal(store.activeStatus().database.id, 7);
  assert.equal(store.statusFor(42).connected, true);

  requests.shift().respond({ ...connected, sessionState: 'valid' });
  await validation;
  assert.equal(store.activeStatus().connected, true);
  assert.equal(store.activeStatus().sessionState, 'valid');
});

test('background metadata refresh keeps the connected indicator until its result arrives', async () => {
  const { store, requests } = await connectedStore();
  const refresh = store.refreshStatus();

  assert.equal(store.workstationStatusState(), 'ready');
  assert.equal(store.activeStatus().connected, true);
  assert.equal(store.activeStatus().database.id, 7);

  requests.shift().respond({ ...connected, connected: false, database: undefined, sessionState: 'disconnected' });
  await refresh;
  assert.equal(store.activeStatus().connected, false);
  assert.equal(store.activeStatus().database, undefined);
});

for (const sessionState of ['expired', 'unverified']) {
  test(`settled ${sessionState} validation clears the usable connection`, async () => {
    const { store, requests } = await connectedStore();
    const validation = store.verifyStatus(42);
    requests.shift().respond({ ...connected, connected: false, database: undefined, sessionState });
    await validation;

    assert.equal(store.activeStatus().connected, false);
    assert.equal(store.activeStatus().database, undefined);
    assert.equal(store.activeStatus().sessionState, sessionState);
  });
}

test('a rejected validation clears the connection rather than retaining cached success', async () => {
  const { store, requests } = await connectedStore();
  const validation = store.verifyStatus(42);
  requests.shift().reject(new Error('Fixture network failure'));
  await assert.rejects(validation, /Fixture network failure/);

  assert.equal(store.activeStatus().connected, false);
  assert.equal(store.activeStatus().database, undefined);
  assert.equal(store.activeStatus().sessionState, 'unverified');
});

test('a late successful validation cannot undo newer session invalidation', async () => {
  const { store, requests } = await connectedStore();
  const validation = store.verifyStatus(42);
  store.handleSessionInvalidated('Fixture session expired', 42);
  requests.shift().respond({ ...connected, sessionState: 'valid' });
  await validation;

  assert.equal(store.activeStatus().connected, false);
  assert.equal(store.activeStatus().database, undefined);
  assert.equal(store.activeStatus().sessionState, 'expired');
});

const waitForRequest = async (requests) => {
  for (let i = 0; i < 20 && requests.length === 0; i++) {
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
  assert.ok(requests.length > 0, 'expected an outgoing fetch request');
  return requests.shift();
};

test('login with a single database selects it automatically as default', async () => {
  const { store, requests } = createStore();
  const loginPromise = store.handleLogin(undefined, 7);

  const loginReq = await waitForRequest(requests);
  assert.equal(loginReq.url, '/api/v1/accurate/login?accountId=7');
  loginReq.respond({ status: 'success' });

  const dbsReq = await waitForRequest(requests);
  assert.equal(dbsReq.url, '/api/v1/accurate/databases?accountId=7');
  dbsReq.respond([{ id: 101, alias: 'Single DB', host: 'https://zeus.accurate.id' }]);

  const selectReq = await waitForRequest(requests);
  assert.equal(selectReq.url, '/api/v1/accurate/database?accountId=7');
  assert.deepEqual(JSON.parse(selectReq.options.body), { id: 101 });
  selectReq.respond({ success: true, database: { id: 101, alias: 'Single DB', host: 'https://zeus.accurate.id' } });

  const statusReq = await waitForRequest(requests);
  assert.equal(statusReq.url, '/api/v1/accurate/status?accountId=7');
  statusReq.respond({
    enabled: true,
    provider: 'web',
    connected: true,
    accountId: 7,
    accountName: 'Main',
    sessionState: 'unverified',
    database: { id: 101, alias: 'Single DB', host: 'https://zeus.accurate.id' },
  });

  const ok = await loginPromise;
  assert.equal(ok, true);
  assert.equal(store.statusFor(7).connected, true);
  assert.equal(store.statusFor(7).database.id, 101);
  assert.equal(store.databasesFor(7).length, 1);
});

test('login with multiple databases does not auto-select and keeps database list for explicit selection', async () => {
  const { store, requests } = createStore();
  const dbs = [
    { id: 201, alias: 'Warehouse A', host: 'https://zeus.accurate.id' },
    { id: 202, alias: 'Warehouse B', host: 'https://zeus.accurate.id' },
  ];
  const loginPromise = store.handleLogin(undefined, 9);

  const loginReq = await waitForRequest(requests);
  assert.equal(loginReq.url, '/api/v1/accurate/login?accountId=9');
  loginReq.respond({ status: 'success' });

  const dbsReq = await waitForRequest(requests);
  assert.equal(dbsReq.url, '/api/v1/accurate/databases?accountId=9');
  dbsReq.respond(dbs);

  const statusReq = await waitForRequest(requests);
  assert.equal(statusReq.url, '/api/v1/accurate/status?accountId=9');
  statusReq.respond({
    enabled: true,
    provider: 'web',
    connected: false,
    accountId: 9,
    accountName: 'Multi DB',
    sessionState: 'disconnected',
  });

  const ok = await loginPromise;
  assert.equal(ok, true);
  assert.equal(requests.length, 0);
  assert.equal(store.statusFor(9).connected, false);
  assert.deepEqual(store.databasesFor(9), dbs);

  const selectPromise = store.handleSelectDatabase(202, 9);
  const selectReq = await waitForRequest(requests);
  assert.equal(selectReq.url, '/api/v1/accurate/database?accountId=9');
  assert.deepEqual(JSON.parse(selectReq.options.body), { id: 202 });
  selectReq.respond({ success: true, database: dbs[1] });

  const postSelectStatusReq = await waitForRequest(requests);
  assert.equal(postSelectStatusReq.url, '/api/v1/accurate/status?accountId=9');
  postSelectStatusReq.respond({
    enabled: true,
    provider: 'web',
    connected: true,
    accountId: 9,
    accountName: 'Multi DB',
    sessionState: 'unverified',
    database: dbs[1],
  });

  assert.equal(await selectPromise, true);
  assert.equal(store.statusFor(9).connected, true);
  assert.equal(store.statusFor(9).database.id, 202);
});

test('login with zero databases fails with an explicit error', async () => {
  const { store, requests } = createStore();
  const loginPromise = store.handleLogin(undefined, 11);

  (await waitForRequest(requests)).respond({ status: 'success' });
  (await waitForRequest(requests)).respond([]);
  (await waitForRequest(requests)).respond({
    enabled: true,
    provider: 'web',
    connected: false,
    accountId: 11,
    sessionState: 'disconnected',
  });

  const ok = await loginPromise;
  assert.equal(ok, false);
  assert.equal(store.statusFor(11).connected, false);
  assert.match(store.errorFor(11), /No accessible Accurate databases/);
});

test('MFA login followed by multiple databases prompts for explicit database selection', async () => {
  const { store, requests } = createStore();
  const firstStep = store.handleLogin(undefined, 15);

  (await waitForRequest(requests)).respond({ status: 'mfa_required', challengeId: 'chal-15' });

  assert.equal(await firstStep, false);
  assert.equal(store.pendingChallengeFor(15), 'chal-15');

  const secondStep = store.handleLogin('654321', 15);
  const mfaReq = await waitForRequest(requests);
  assert.deepEqual(JSON.parse(mfaReq.options.body), { challengeId: 'chal-15', otp: '654321' });
  mfaReq.respond({ status: 'success' });

  const dbs = [
    { id: 301, alias: 'PT Satu', host: 'https://zeus.accurate.id' },
    { id: 302, alias: 'PT Dua', host: 'https://zeus.accurate.id' },
  ];
  (await waitForRequest(requests)).respond(dbs);
  (await waitForRequest(requests)).respond({
    enabled: true,
    provider: 'web',
    connected: false,
    accountId: 15,
    sessionState: 'disconnected',
  });

  assert.equal(await secondStep, true);
  assert.equal(store.pendingChallengeFor(15), null);
  assert.equal(store.statusFor(15).connected, false);
  assert.deepEqual(store.databasesFor(15), dbs);
});
