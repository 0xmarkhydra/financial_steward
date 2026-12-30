// Only Cú's existing public TestFlight group. Never create groups or App Store submissions.
import { sign } from 'node:crypto';
import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { homedir } from 'node:os';

const app = '6846771279', link = 'wDuhZQ5M';
const folder = homedir() + '/Library/Application Support/CuTestFlight';

export async function sync(api) {
  const query = new URLSearchParams({
    'filter[app]': app, 'filter[preReleaseVersion.platform]': 'IOS',
    sort: '-uploadedDate', limit: 1,
    include: 'app,preReleaseVersion,buildBetaDetail,betaGroups,betaBuildLocalizations,individualTesters',
    'limit[betaGroups]': 50, 'limit[betaBuildLocalizations]': 50, 'limit[individualTesters]': 1,
  });
  const { data: [build], included = [] } = await api('/builds?' + query);
  if (!build) return 'Không có build iOS.';
  const { version, processingState, expired, buildAudienceType } = build.attributes;
  const of = type => included.find(r => r.type === type);
  const owner = of('apps');
  if (owner?.id !== app || owner.attributes.bundleId !== 'cloud.financialsteward.app' ||
      of('preReleaseVersions')?.attributes.platform !== 'IOS') throw Error('Sai ứng dụng hoặc nền tảng.');
  if (!/^\d+$/.test(version) || Number(version) < 36 || processingState !== 'VALID' ||
      expired !== false || buildAudienceType !== 'APP_STORE_ELIGIBLE') {
    return 'Bỏ qua build ' + version + ': ' + processingState + ' / ' + buildAudienceType;
  }
  const detail = of('buildBetaDetails');
  const state = detail?.attributes.externalBuildState;
  const status = 'Build ' + version + ': ' + state;
  if (!['READY_FOR_BETA_SUBMISSION', 'BETA_APPROVED', 'READY_FOR_BETA_TESTING', 'IN_BETA_TESTING'].includes(state)) return status;

  const groups = await api('/apps/' + app + '/betaGroups?limit=200');
  const matches = groups.data.filter(({ attributes: a }) => a.isInternalGroup === false &&
    a.publicLinkEnabled === true && a.publicLinkId === link &&
    (!a.publicLink || a.publicLink === 'https://testflight.apple.com/join/' + link));
  if (groups.links?.next || matches.length !== 1) throw Error('Không xác định được nhóm công khai ' + link);
  const target = matches[0].id;
  const assigned = build.relationships.betaGroups;
  if (!assigned?.data || assigned.meta?.paging?.total > assigned.data.length) throw Error('Thiếu danh sách nhóm.');
  const linked = assigned.data.some(g => g.id === target);
  const ref = { type: 'builds', id: build.id };
  const relationships = { build: { data: ref } };
  if (state === 'IN_BETA_TESTING' && linked) return status;

  // Apple review and notification apply to the build, not just one group.
  if (state !== 'IN_BETA_TESTING' && (build.relationships.individualTesters?.data?.length !== 0 ||
      assigned.data.some(g => g.id !== target && !groups.data.find(r => r.id === g.id)?.attributes.isInternalGroup))) {
    throw Error('Build có người thử hoặc nhóm ngoài khác. Kiểm tra App Store Connect.');
  }
  if (state === 'READY_FOR_BETA_SUBMISSION') {
    const locale = owner.attributes.primaryLocale;
    const notes = included.find(r => r.type === 'betaBuildLocalizations' && r.attributes.locale === locale);
    if (!notes?.attributes.whatsNew?.trim()) {
      const type = 'betaBuildLocalizations';
      const whatsNew = locale === 'vi' ? 'Thử ghi thu chi từ ảnh chuyển khoản, mở ảnh và kiểm tra số tiền trước khi lưu.'
        : 'Test transfer screenshots in chat. Open the original, check the amount and confirm the entry.';
      if (notes) await api('/betaBuildLocalizations/' + notes.id, 'PATCH', { type, id: notes.id, attributes: { whatsNew } });
      else await api('/betaBuildLocalizations', 'POST', { type, attributes: { locale, whatsNew }, relationships });
    }
  }
  if (!linked) await api('/betaGroups/' + target + '/relationships/builds', 'POST', [ref]);
  if (state === 'READY_FOR_BETA_SUBMISSION') {
    await api('/betaAppReviewSubmissions', 'POST', { type: 'betaAppReviewSubmissions', relationships });
    return status + ' · Đã gửi duyệt beta.';
  }
  if (state !== 'IN_BETA_TESTING' && detail.attributes.autoNotifyEnabled === false) {
    await api('/buildBetaNotifications', 'POST', { type: 'buildBetaNotifications', relationships });
    return status + ' · Đã bắt đầu thử nghiệm.';
  }
  return status + ' · Đã gán nhóm.';
}

function appleClient() {
  const keys = readdirSync(folder + '/keys', { withFileTypes: true })
    .filter(f => f.isFile() && /^AuthKey_[A-Z0-9]{10}\.p8$/.test(f.name));
  if (keys.length !== 1) throw Error('Cần đúng một Individual API Key: AuthKey_<KEY_ID>.p8');
  const file = keys[0].name;
  const kid = file.slice(8, -3);
  const iat = Math.floor(Date.now() / 1000);
  const encode = value => Buffer.from(JSON.stringify(value)).toString('base64url');
  const payload = encode({ alg: 'ES256', kid, typ: 'JWT' }) + '.' +
    encode({ sub: 'user', iat, exp: iat + 300, aud: 'appstoreconnect-v1' });
  const signature = sign('sha256', Buffer.from(payload), {
    key: readFileSync(folder + '/keys/' + file), dsaEncoding: 'ieee-p1363',
  }).toString('base64url');
  return async (path, method = 'GET', data) => {
    const response = await fetch('https://api.appstoreconnect.apple.com/v1' + path, {
      method, redirect: 'error', signal: AbortSignal.timeout(20000),
      headers: { Authorization: 'Bearer ' + payload + '.' + signature, 'Content-Type': 'application/json' },
      body: data && JSON.stringify({ data }),
    });
    if (!response.ok) {
      const result = await response.json().catch(() => ({}));
      throw Error(method + ' ' + path.split('?')[0] + ': HTTP ' + response.status +
        ' ' + (result.errors?.[0]?.code || ''));
    }
    if (response.status !== 204) return response.json();
  };
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  let status;
  try {
    status = await sync(appleClient());
  } catch (error) {
    status = 'Lỗi: ' + error.message;
    process.exitCode = 1;
  }
  writeFileSync(folder + '/status.txt', new Date().toISOString() + ' ' + status + '\n', { mode: 0o600 });
  console.log(status);
}
