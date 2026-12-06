const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const {webcrypto} = require('node:crypto');
const source = fs.readFileSync(__dirname + '/counter.js', 'utf8');
function load(endpoint, fetch) {
  const window = {crypto: webcrypto};
  vm.runInNewContext(source, {window, document: {currentScript: {dataset: {counter:'a'.repeat(32),endpoint}}}, URL, fetch, Uint8Array});
  return window.OLYMetrics;
}
test('explicit events only, no credentials or arbitrary payload', async () => {
  const calls = [];
  const api = load('https://metrics.example.org/v1/events', async (url, opts) => {calls.push({url,opts});return {status:204};});
  assert.equal(calls.length, 0);
  assert.equal(await api.pageview('home'), true);
  assert.equal(await api.goal('person@example.org'), false);
  assert.equal(await api.goal('lead'), true);
  assert.equal(calls.length, 2);
  const [a,b] = calls.map(c => JSON.parse(c.opts.body));
  assert.deepEqual(Object.keys(a).sort(), ['counter','id','key','kind']);
  assert.match(a.id, /^[a-f0-9]{32}$/);
  assert.notEqual(a.id,b.id);
  assert.equal(calls[0].opts.credentials,'omit');
  assert.equal(calls[0].opts.referrerPolicy,'no-referrer');
  assert.equal(calls[0].opts.redirect,'error');
});
test('reject bad endpoint and bound concurrent events', async () => {
  assert.equal(load('http://metrics.example.org/v1/events', () => {}), undefined);
  const pending = [];
  const api = load('https://metrics.example.org/v1/events', () => new Promise(resolve => pending.push(resolve)));
  const events = Array.from({length:4}, () => api.goal('lead'));
  assert.equal(await api.goal('lead'),false);
  pending.forEach(resolve => resolve({status:204}));
  assert.deepEqual(await Promise.all(events), [true,true,true,true]);
});
