import assert from 'node:assert/strict';
import { sync } from './testflight.mjs';

const build = { type: 'builds', id: 'build-36' };
const target = { type: 'betaGroups', id: 'target' };
const review = { type: 'betaAppReviewSubmissions', relationships: { build: { data: build } } };
const addPath = '/betaGroups/target/relationships/builds';

async function check({ link = 'wDuhZQ5M', audience = 'APP_STORE_ELIGIBLE',
    state = 'READY_FOR_BETA_SUBMISSION', individual = [] } = {}) {
  const writes = [];
  const groups = state === 'READY_FOR_BETA_SUBMISSION' ? [] : [target];
  const detail = { externalBuildState: state, autoNotifyEnabled: false };
  const app = { type: 'apps', id: '6846771279' };
  const version = { type: 'preReleaseVersions', id: 'ios' };
  const beta = { type: 'buildBetaDetails', id: 'detail' };
  const notes = { type: 'betaBuildLocalizations', id: 'vi' };
  async function api(path, method = 'GET', data) {
    if (method !== 'GET') {
      writes.push([method, path, structuredClone(data)]);
      if (path === addPath) groups.push(target);
      if (path === '/betaAppReviewSubmissions') detail.externalBuildState = 'WAITING_FOR_BETA_REVIEW';
      if (path === '/buildBetaNotifications') detail.externalBuildState = 'IN_BETA_TESTING';
      return { data: { ...review, id: 'submission' } };
    }
    if (path === '/apps/6846771279/betaGroups?limit=200') return { data: [{
      ...target, attributes: { isInternalGroup: false, publicLinkId: link, publicLinkEnabled: true },
    }] };
    assert.match(path, /^\/builds\?/);
    return {
      data: [{
        ...build, attributes: { version: '36', buildAudienceType: audience, expired: false, processingState: 'VALID' },
        relationships: {
          app: { data: app }, preReleaseVersion: { data: version }, buildBetaDetail: { data: beta },
          betaBuildLocalizations: { data: [notes] }, betaGroups: { data: groups }, individualTesters: { data: individual },
        },
      }],
      included: [
        { ...app, attributes: { primaryLocale: 'vi', bundleId: 'cloud.financialsteward.app' } },
        { ...version, attributes: { platform: 'IOS', version: '1.0.0' } },
        { ...beta, attributes: detail },
        { ...notes, attributes: { locale: 'vi', whatsNew: 'đủ' } },
      ],
    };
  }
  if (link === 'wrong') await assert.rejects(sync(api), /nhóm công khai/);
  else if (individual.length) await assert.rejects(sync(api), /người thử/);
  else {
    await sync(api);
    await sync(api);
  }
  return writes;
}

assert.deepEqual(await check(), [
  ['POST', addPath, [build]],
  ['POST', '/betaAppReviewSubmissions', review],
]);
assert.deepEqual(await check({ link: 'wrong' }), []);
assert.deepEqual(await check({ audience: 'INTERNAL_ONLY' }), []);
assert.deepEqual(await check({ state: 'WAITING_FOR_BETA_REVIEW' }), []);
assert.deepEqual(await check({ state: 'BETA_REJECTED' }), []);
assert.deepEqual(await check({ state: 'BETA_APPROVED', individual: [{ id: 'other' }] }), []);
assert.deepEqual(await check({ state: 'READY_FOR_BETA_TESTING' }), [
  ['POST', '/buildBetaNotifications', { ...review, type: 'buildBetaNotifications' }],
]);
