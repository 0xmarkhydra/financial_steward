// Integration smoke test for isolated Railway staging. Attempts to remove its disposable account in finally.
// Usage: SMOKE_ALLOW_OAUTH_CLIENT=1 node scripts/staging-smoke.mjs
import { randomBytes, createHash } from 'node:crypto';

const oauthWarning = 'This smoke test registers an OAuth client that remains on the server and is not deleted.';
if (process.env.SMOKE_ALLOW_OAUTH_CLIENT !== '1') {
  console.error(oauthWarning, 'Set SMOKE_ALLOW_OAUTH_CLIENT=1 to opt in. No requests were sent.');
  process.exit(1);
}
console.warn('WARNING:', oauthWarning);

const origin = process.env.SMOKE_WEB_URL || 'https://quan-gia.codelocal.cloud';
const api = process.env.SMOKE_API_URL || 'https://api-quan-gia.codelocal.cloud';
const runId = Date.now().toString(36) + '-' + randomBytes(4).toString('hex');
const email = 'steward-smoke-' + runId + '@example.invalid';
const password = 'Smoke!' + randomBytes(20).toString('hex');
let token;
let accountMayExist = false;
let successful = 0;
class SmokeCheckError extends Error {}
const expected = (condition, message) => { if (!condition) throw new SmokeCheckError(message); };
async function check(name, fn) {
  try { await fn(); } catch (error) { console.error('FAIL', name); throw error; }
  console.log('PASS', name);
  successful += 1;
}
async function request(path, method = 'GET', body, auth = token, headers = {}) {
  const response = await fetch(api + path, {
    method,
    headers: {
      Accept: 'application/json',
      ...(body === undefined ? {} : {'Content-Type': 'application/json'}),
      ...(auth ? {Authorization: 'Bearer ' + auth} : {}),
      ...headers,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
    redirect: 'manual',
    signal: AbortSignal.timeout(12000),
    cache: 'no-store'
  });
  const data = await response.json().catch(() => ({}));
  return { status: response.status, headers: response.headers, data };
}
const today = new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Ho_Chi_Minh',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date());
const monthStart = today.slice(0,7)+'-01';
const [year,month] = today.split('-').map(Number);
const monthDays = new Date(Date.UTC(year,month,0)).getUTCDate();
let state;
let oauthFlow;
try {
  await check('API health', async () => {
    const r=await request('/healthz');
    expected(r.status === 200 && r.data.status === 'ok', 'API health failed: '+r.status);
  });
  await check('Flutter primary web and build-time API URL', async () => {
    const r=await fetch(origin, { signal: AbortSignal.timeout(12000), cache:'no-store' });
    expected(r.ok, 'Frontend HTTP '+r.status);
    const html=await r.text();
    expected(html.includes('flutter_bootstrap.js') && html.includes('rel="manifest"'), 'Flutter web entry missing');
    expected(!html.includes('id="root"'), 'React still served at root');
    const version = html.match(/src="flutter_bootstrap\.js\?v=([a-f0-9]{16})"/)?.[1];
    expected(version, 'Missing Flutter release version');
    for (const path of ['/flutter_bootstrap.js','/main.dart.js']) {
      const res=await fetch(origin+path+'?v='+version, {signal:AbortSignal.timeout(12000),cache:'no-store'});
      expected(res.ok && !res.headers.get('content-type')?.includes('text/html'), 'Missing Flutter JS '+path);
      if(path==='/main.dart.js') expected((await res.text()).includes(api), 'Flutter API_URL missing or incorrect');
      else expected((await res.text()).includes('main.dart.js?v='+version), 'Flutter release mismatch');
    }
    const missing=await fetch(origin+'/missing-build-asset.js');
    expected(missing.status===404, 'Missing JS must not return HTML');
    const legacy=await fetch(origin+'/legacy/');
    const oldHtml=await legacy.text();
    expected(legacy.ok && oldHtml.includes('id="root"') && oldHtml.includes('/legacy/assets/'), 'Compatibility UI missing');
  });
  await check('Flutter manifest and legacy worker retirement', async () => {
    for(const path of ['/manifest.json','/manifest.webmanifest','/sw.js','/retire-legacy-worker.js','/icons/Icon-192.png','/icons/Icon-512.png','/apple-touch-icon.png']){
      const r=await fetch(origin+path);
      expected(r.ok && !r.headers.get('content-type')?.includes('text/html'), 'Missing web resource: '+path+' HTTP '+r.status);
    }
    const m=await(await fetch(origin+'/manifest.json')).json();
    expected(m.display==='standalone' && m.id==='/' && m.icons.length>=2, 'Flutter manifest invalid');
    const worker=await(await fetch(origin+'/sw.js')).text();
    expected(worker.includes('registration.unregister') && !worker.includes('cache.put'), 'Retired React worker still caching');
  });
  await check('CORS preflight', async () => {
    const r=await fetch(api+'/api/v1/auth/register',{method:'OPTIONS',headers:{Origin:origin,'Access-Control-Request-Method':'POST','Access-Control-Request-Headers':'content-type'},signal:AbortSignal.timeout(12000)});
    expected(r.status===204 && r.headers.get('access-control-allow-origin')===origin,'Preflight failed '+r.status);
    const denied=await fetch(api+'/healthz',{headers:{Origin:'https://invalid.example'},signal:AbortSignal.timeout(12000)});
    expected(denied.status===403,'Foreign origin should be denied');
  });
  await check('OAuth MCP discovery metadata and unauthenticated challenge', async()=>{
    const resource=await request('/.well-known/oauth-protected-resource/mcp','GET',undefined,'');
    expected(resource.status===200 && resource.data.resource===api+'/mcp','Resource discovery mismatch '+resource.status);
    expected(resource.data.authorization_servers?.includes(api),'Issuer missing from protected metadata');
    const metadata=await request('/.well-known/oauth-authorization-server','GET',undefined,'');
    expected(metadata.status===200&&metadata.data.issuer===api,'Authorization metadata mismatch');
    expected(metadata.data.authorization_endpoint===api+'/oauth/authorize','Missing authorization endpoint');
    expected(metadata.data.token_endpoint===api+'/oauth/token','Missing token endpoint');
    expected(metadata.data.registration_endpoint===api+'/oauth/register','Missing DCR endpoint');
    expected(metadata.data.code_challenge_methods_supported?.includes('S256'),'PKCE S256 not advertised');
    const unauthorized=await request('/mcp','POST',{jsonrpc:'2.0',id:11,method:'tools/list',params:{}},'');
    expected(unauthorized.status===401,'Expected missing OAuth token to return HTTP 401');
    expected(unauthorized.headers.get('www-authenticate')?.includes('oauth-protected-resource/mcp'),
      'OAuth challenge missing WWW-Authenticate metadata URL');
  });
  await check('OAuth DCR accepts ChatGPT callback and rejects open redirects',async()=>{
    const good=await request('/oauth/register','POST',{client_name:'ChatGPT QA',
      redirect_uris:['https://chatgpt.com/connector_platform_oauth_redirect'],
      token_endpoint_auth_method:'none',
      grant_types:['authorization_code','refresh_token'],response_types:['code']},'');
    expected(good.status===201&&good.data.client_id&&good.data.token_endpoint_auth_method==='none',
      'ChatGPT dynamic client registration failed '+good.status);
    const codeVerifier=randomBytes(48).toString('base64url');
    const codeChallenge=createHash('sha256').update(codeVerifier).digest('base64url');
    const authorizationUrl=new URL(api+'/oauth/authorize');
    for(const [name,value] of Object.entries({
      response_type:'code',client_id:good.data.client_id,
      redirect_uri:'https://chatgpt.com/connector_platform_oauth_redirect',
      scope:'finance:read',state:randomBytes(16).toString('hex'),
      code_challenge_method:'S256',code_challenge:codeChallenge,resource:api+'/mcp'
    }))authorizationUrl.searchParams.set(name,value);
    const browser=await fetch(authorizationUrl,{headers:{Origin:'https://chatgpt.com','Sec-Fetch-Mode':'navigate','Sec-Fetch-Dest':'document'},
      redirect:'manual',signal:AbortSignal.timeout(12000)});
    const consent=await browser.text();
    expected(browser.status===200&&consent.includes('Đăng nhập và cấp quyền') && consent.includes('name="grant_write" value="yes"') && consent.includes('name="grant_offline" value="yes"'),
      'ChatGPT cannot navigate to consent page: HTTP '+browser.status);
    expected(!browser.headers.get('access-control-allow-origin'),'Cross-origin consent GET must not enable CORS');
    oauthFlow={clientId:good.data.client_id,verifier:codeVerifier,state:authorizationUrl.searchParams.get('state'),requestId:consent.match(/name="request_id" value="([^"]+)"/)?.[1]};
    expected(Boolean(oauthFlow.requestId),'OAuth consent request id missing');
    const sameOriginForm=await fetch(api+'/oauth/authorize',{method:'POST',
      headers:{Origin:api,'Content-Type':'application/x-www-form-urlencoded'},
      body:new URLSearchParams({request_id:'invalid',consent:'yes'}),
      redirect:'manual',signal:AbortSignal.timeout(12000)});
    expected(sameOriginForm.status===400,'Self-origin OAuth form should reach validation instead of CORS: '+sameOriginForm.status);
    const crossSiteForm=await fetch(api+'/oauth/authorize',{method:'POST',
      headers:{Origin:'https://chatgpt.com','Content-Type':'application/x-www-form-urlencoded'},
      body:new URLSearchParams({request_id:'invalid',consent:'yes'}),
      redirect:'manual',signal:AbortSignal.timeout(12000)});
    expected(crossSiteForm.status===403,'Cross-site OAuth form must remain blocked');
    const malicious=await request('/oauth/register','POST',{client_name:'Untrusted redirect',
      redirect_uris:['https://chatgpt.com.evil.test/callback']},'');
    expected(malicious.status===400,'Untrusted OAuth callback URL was accepted');
  });
  await check('Unauthorized finance rejected', async () => {
    const r=await request('/api/v1/state');
    expected(r.status===401, 'Unauthorized state should be 401');
  });
  await check('Create disposable test account', async () => {
    accountMayExist = true;
    const r=await request('/api/v1/auth/register','POST',{email,password},'');
    expected(r.status===201 && typeof r.data.token==='string' && r.data.token,'Signup failed HTTP '+r.status);
    token=r.data.token;
  });
  await check('OAuth consent, code exchange, MCP access and refresh rotation end to end', async () => {
    const consent = await fetch(api+'/oauth/authorize', {
      method:'POST', headers:{Origin:api,'Content-Type':'application/x-www-form-urlencoded',Accept:'text/html'},
      body:new URLSearchParams({request_id:oauthFlow.requestId,consent:'yes',grant_write:'yes',grant_offline:'yes',email,password}),
      redirect:'manual',signal:AbortSignal.timeout(12000)
    });
    expected(consent.status===303,'OAuth consent POST failed HTTP '+consent.status);
    const callback = new URL(consent.headers.get('location'));
    expected(callback.origin==='https://chatgpt.com' && callback.searchParams.get('iss')===api && callback.searchParams.get('state')===oauthFlow.state,'OAuth callback validation failed');
    const exchange = async fields => {
      const r=await fetch(api+'/oauth/token',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:new URLSearchParams(fields),redirect:'manual',signal:AbortSignal.timeout(12000)});
      const data=await r.json();
      return {status:r.status,data};
    };
    const fields={grant_type:'authorization_code',client_id:oauthFlow.clientId,code:callback.searchParams.get('code'),redirect_uri:'https://chatgpt.com/connector_platform_oauth_redirect',code_verifier:oauthFlow.verifier,resource:api+'/mcp'};
    const issued=await exchange(fields);
    expected(issued.status===200 && issued.data.access_token && issued.data.refresh_token && issued.data.scope.split(' ').includes('finance:write') && issued.data.scope.split(' ').includes('offline_access'),'OAuth token exchange failed HTTP '+issued.status);
    const replay=await exchange(fields);
    expected(replay.status===400,'OAuth code replay was accepted');
    const call=await request('/mcp','POST',{jsonrpc:'2.0',id:31,method:'tools/list',params:{}},issued.data.access_token);
    expected(call.status===200 && call.data.result?.tools?.some(t=>t.name==='record_loan_given'),'OAuth token MCP scan failed');
    const fresh=await exchange({grant_type:'refresh_token',client_id:oauthFlow.clientId,refresh_token:issued.data.refresh_token,resource:api+'/mcp'});
    expected(fresh.status===200 && fresh.data.refresh_token!==issued.data.refresh_token && fresh.data.scope.split(' ').includes('finance:write') && fresh.data.scope.split(' ').includes('offline_access'),'OAuth refresh rotation failed HTTP '+fresh.status);
    const stale=await request('/mcp','POST',{jsonrpc:'2.0',id:32,method:'tools/list',params:{}},issued.data.access_token);
    expected(stale.status===401,'Rotated access token remained valid');
    const renewed=await request('/mcp','POST',{jsonrpc:'2.0',id:33,method:'tools/list',params:{}},fresh.data.access_token);
    expected(renewed.status===200,'Refreshed OAuth token MCP access failed');
    const args={borrower:'Synthetic borrower',amount:3000000,requestKey:crypto.randomUUID()};
    const invoke=async(name,arguments_,auth=fresh.data.access_token)=>request('/mcp','POST',{jsonrpc:'2.0',id:40,method:'tools/call',params:{name,arguments:arguments_}},auth);
    const first=await invoke('record_loan_given',args);
    expected(first.status===200 && first.data.result?.isError===false,'MCP loan write failed');
    const receipt=JSON.parse(first.data.result.content[0].text);
    const duplicate=await invoke('record_loan_given',args);
    expected(duplicate.data.result?.isError===false && JSON.parse(duplicate.data.result.content[0].text).record.id===receipt.record.id,'Idempotent receipt mismatch');
    const conflict=await invoke('record_loan_given',{...args,amount:1});
    expected(conflict.data.result?.isError===true,'Idempotency key reuse with changed arguments accepted');
    const denied=await invoke('record_loan_given',{...args,requestKey:crypto.randomUUID()},token);
    expected(denied.data.result?.isError===true && denied.data.result?._meta?.['mcp/www_authenticate']?.[0]?.includes('insufficient_scope'),'Legacy session must deny writes with OAuth challenge');
    const repay=await invoke('record_loan_repayment',{loanId:receipt.record.id,amount:1000000,requestKey:crypto.randomUUID()});
    expected(repay.data.result?.isError===false,'MCP partial repayment failed');
    const stored=await request('/api/v1/state');
    expected(stored.data.data.receivables.length===1 && stored.data.data.receivables[0].receipts[0].amount===1000000,'MCP loan state mismatch');
    expected(renewed.data.result?.tools?.some(t=>t.name==='update_debt'),'New update_debt tool missing');
    const old=await invoke('record_debt',{name:'Synthetic historical debt',kind:'personal',amount:50000000,minimum:1500000,apr:36,dueDay:10,requestKey:crypto.randomUUID()});
    expected(old.data.result?.isError===false,'Seed legacy debt failed');
    const debtId=JSON.parse(old.data.result.content[0].text).record.id;
    const updateArgs={debtId,origin:'opening_spent',repaymentType:'interest_only',reason:'Synthetic confirmed classification',confirmed:true,requestKey:crypto.randomUUID()};
    const update=await invoke('update_debt',updateArgs);
    expected(update.data.result?.isError===false,'Debt classification update failed');
    const retry=await invoke('update_debt',updateArgs);
    const originalReceipt=JSON.parse(update.data.result.content[0].text);
    const retryReceipt=JSON.parse(retry.data.result.content[0].text);
    expected(retry.data.result?.isError===false && retryReceipt.saved===true && retryReceipt.revision===originalReceipt.revision && retryReceipt.record.affectedRecord.id===originalReceipt.record.affectedRecord.id && retryReceipt.record.affectedRecord.origin==='opening_spent','Debt update retry mismatch');
    const checked=await request('/api/v1/state');
    const revised=checked.data.data.debts.find(d=>d.id===debtId);
    expected(checked.data.data.debts.length===1 && revised?.origin==='opening_spent' && revised.repaymentType==='interest_only' && revised.balance===50000000 && !revised.cashReceived && checked.data.data.payments.length===0 && checked.data.data.transactions.length===0,'Metadata update changed cash, principal, or record count');
    const dup=await invoke('record_debt',{name:'Synthetic duplicate',kind:'personal',amount:50000000,minimum:1500000,apr:36,dueDay:10,origin:'opening_spent',repaymentType:'interest_only',requestKey:crypto.randomUUID()});
    expected(dup.data.result?.isError===false,'Duplicate seed failed');
    const duplicateDebtId=JSON.parse(dup.data.result.content[0].text).record.id;
    const removeArgs={duplicateDebtId,keepDebtId:debtId,reason:'Synthetic duplicate correction',confirmed:true,requestKey:crypto.randomUUID()};
    const removed=await invoke('remove_duplicate_debt',removeArgs);
    expected(removed.data.result?.isError===false,'Duplicate debt correction failed');
    const removalReceipt=JSON.parse(removed.data.result.content[0].text);
    const removeRetry=await invoke('remove_duplicate_debt',removeArgs);
    expected(removeRetry.data.result?.isError===false && JSON.parse(removeRetry.data.result.content[0].text).revision===removalReceipt.revision,'Duplicate removal retry mismatch');
    const corrected=await request('/api/v1/state');
    expected(corrected.data.data.debts.length===1 && corrected.data.data.debts[0].id===debtId && corrected.data.data.debts[0].balance===50000000 && corrected.data.data.payments.length===0 && corrected.data.data.transactions.length===0,'Duplicate correction altered cash or retained debt');
    // V2: a net receipt is planned and later confirmed without subtracting its covered contribution twice.
    const write=async(name,args)=>{const result=await invoke(name,{...args,requestKey:crypto.randomUUID()});expected(result.data.result?.isError===false,'V2 '+name+' failed');return JSON.parse(result.data.result.content[0].text).record};
    const ph=await write('create_phuong_group',{name:'Synthetic quarterly',role:'member',contribution:10000000,cycle:'monthly',intervalMonths:3,shareCount:2,status:'draft'});
    await write('set_phuong_payout_plan',{groupId:ph.id,shareIndex:1,round:2,expectedNet:140000000,expectedIncrement:3000000,coversRound:true});
    const legacyIn=await write('create_cash_plan',{title:'Synthetic receipt',direction:'in',amount:140000000,dueDate:'2026-01-20'});
    const legacyOut=await write('create_cash_plan',{title:'Synthetic payment',direction:'out',amount:23000000,dueDate:'2026-04-20'});
    await write('activate_phuong_group',{groupId:ph.id,startDate:'2026-01-20',anchorRound:2,rounds:3,legacyPlanLinks:[{planId:legacyIn.id,round:2,shareIndex:1},{planId:legacyOut.id,round:3}]});
    const project=async(round)=>{const result=await invoke('get_phuong_projection',{groupId:ph.id,round});expected(result.data.result?.isError===false,'V2 projection failed');return JSON.parse(result.data.result.content[0].text)};
    const p2=await project(2),p3=await project(3);
    expected(p2.date==='2026-01-20'&&p2.projection.expectedIn===140000000&&p2.projection.expectedOut===0&&p3.date==='2026-04-20'&&p3.projection.expectedOut===23000000,'V2 projection does not reconcile');
    const actualArgs={groupId:ph.id,round:2,kind:'payout',shareIndex:1,amount:140000000,postPayoutIncrement:3000000,coversRound:true,date:'2026-01-20',requestKey:crypto.randomUUID()};
    const actual=await invoke('record_phuong_entry',actualArgs);
    expected(actual.data.result?.isError===false,'V2 payout write failed');
    const again=await invoke('record_phuong_entry',actualArgs);
    expected(again.data.result?.isError===false&&JSON.parse(again.data.result.content[0].text).record.id===JSON.parse(actual.data.result.content[0].text).record.id,'V2 idempotency failed');
    const second=await invoke('record_phuong_entry',{...actualArgs,requestKey:crypto.randomUUID()});
    expected(second.data.result?.isError===true,'V2 duplicate payout accepted');
    const extra=await invoke('record_phuong_entry',{groupId:ph.id,round:2,kind:'contribution',amount:20000000,date:'2026-01-20',requestKey:crypto.randomUUID()});
    expected(extra.data.result?.isError===true,'V2 double contribution accepted');
    const settled=await project(2),stateV2=await request('/api/v1/state');
    expected(settled.projection.expectedIn===0&&settled.projection.expectedOut===0&&stateV2.data.data.phuongEntries.filter(e=>e.groupId===ph.id).length===1&&stateV2.data.data.cashPlans.filter(p=>[legacyIn.id,legacyOut.id].includes(p.id)).every(p=>p.status==='cancelled'),'V2 settlement or legacy plan reconciliation failed');
    const blocked=await request('/api/v1/state','GET',undefined,fresh.data.access_token);
    expected(blocked.status===401,'OAuth token must not access REST state');
  });
  await check('Fetch authenticated account and empty finance state', async () => {
    const me=await request('/api/v1/me');
    expected(me.status===200 && me.data.user.email===email,'Account response invalid');
    const r=await request('/api/v1/state');
    expected(r.status===200 && r.data.data?.version===1 && Number.isSafeInteger(r.data.revision),'Financial state fetch failed');
    state=r.data;
  });
  await check('Authenticated MCP tools and finance outputs', async () => {
    const call=async(method,params={})=>request('/mcp','POST',{jsonrpc:'2.0',id:1,method,params});
    const toolList=await call('tools/list');
    const names=toolList.data.result?.tools?.map(t=>t.name);
    expected(toolList.data.result?.tools?.find(t=>t.name==='record_loan_given')?._meta?.securitySchemes?.[0]?.scopes?.includes('finance:write'),'Missing write tool OAuth scopes');
    expected(toolList.status===200 && Array.isArray(names),'MCP tool listing invalid');
    for (const name of ['get_financial_summary','list_upcoming_payments','suggest_spending_budget','analyze_spending_behavior']) {
      expected(names.includes(name),'Missing MCP tool '+name);
      const result=await call('tools/call',{name,arguments:{}});
      expected(result.status===200 && result.data.result?.content?.[0]?.type==='text','MCP tool call failed '+name);
      const output=JSON.parse(result.data.result.content[0].text);
      expected(output.currency==='VND','MCP response missing VND');
    }
  });
  await check('Persist and reload finance transaction', async () => {
    const item={id:crypto.randomUUID(),type:'expense',amount:12500,category:'Khác',date:today,note:'Disposable staging smoke test',need:'flexible',trigger:'impulse'};
    const updated={...state.data,transactions:[...state.data.transactions,item]};
    const save=await request('/api/v1/state','PUT',{data:updated,revision:state.revision});
    expected(save.status===200 && save.data.revision===state.revision+1,'State save failed');
    const reload=await request('/api/v1/state');
    expected(reload.status===200 && reload.data.data.transactions.some(t=>t.id===item.id && t.need==='flexible' && t.trigger==='impulse'),'Behavior metadata not persisted');
  });
  await check('Server audit journal records financial changes without notes',async()=>{
    const result=await request('/api/v1/journal');
    expected(result.status===200 && Array.isArray(result.data.events),'Journal read failed');
    expected(result.data.events.some(e=>e.eventType==='transaction'&&e.action==='created'&&e.amount===12500),
      'Created transaction absent from journal');
    expected(!JSON.stringify(result.data.events).includes('Disposable staging smoke test'),'Sensitive note leaked in audit log');
  });
  await check('MCP spending limit card reads today’s actual expenses', async () => {
    const r = await request('/mcp','POST',{jsonrpc:'2.0',id:34,method:'tools/call',params:{name:'query_spending',arguments:{period:'day',category:'Khác'}}});
    const card = r.data.result?.structuredContent?.card;
    expected(card?.type === 'spending_limit' && card.amount === 12500 && card.date === today,'Incorrect spending card');
    expected(!JSON.stringify(r.data).includes('Disposable staging smoke test'),'Spending query leaked notes');
  });
  await check('MCP spending coach aggregates behavior without notes', async () => {
    const r=await request('/mcp','POST',{jsonrpc:'2.0',id:2,method:'tools/call',params:{name:'analyze_spending_behavior',arguments:{}}});
    expected(r.status===200 && r.data.result?.content?.[0]?.text,'MCP spending data missing');
    const output=JSON.parse(r.data.result.content[0].text);
    expected(output.impulsiveOrEmotionDrivenSpent>=12500,'MCP failed to aggregate impulse spending');
    expected(!JSON.stringify(output).includes('Disposable staging smoke test'),'MCP leaked raw note');
  });
  await check('Interest due date and late repayment period persist securely',async()=>{
    const before=await request('/api/v1/state');
    expected(before.status===200,'Cannot read state before obligation test');
    const id=crypto.randomUUID();
    const item={id,name:'Smoke-only loan',lender:'Test',kind:'bank',original:1000000,balance:800000,apr:12,
      minimum:100000,dueDay:15,interestDueDay:10,interestExpected:40000,createdAt:'2026-08-01',note:''};
    const payment={id:crypto.randomUUID(),debtId:id,date:'2026-10-11',period:'2026-09',principal:200000,interest:40000,fee:0,note:''};
    const updated={...before.data.data,debts:[...before.data.data.debts,item],payments:[...before.data.data.payments,payment]};
    const save=await request('/api/v1/state','PUT',{data:updated,revision:before.data.revision});
    expected(save.status===200,'Cannot save debt interest schedule '+save.status);
    const restored=await request('/api/v1/state');
    expected(restored.status===200&&restored.data.data.debts.some(d=>d.id===id&&d.interestDueDay===10&&d.interestExpected===40000),
      'Interest schedule was not persisted');
    expected(restored.data.data.payments.some(p=>p.id===payment.id&&p.period==='2026-09'), 'Repayment period not persisted');
  });
  await check('Daily phuong contributions, chat history and audit persist',async()=>{
    const before=await request('/api/v1/state');
    expected(before.status===200,'Cannot read state before daily phuong test');
    const groupId=crypto.randomUUID(),entryId=crypto.randomUUID();
    const group={id:groupId,name:'Daily phuong smoke',organizer:'',role:'member',contribution:200000,cycle:'daily',
      startDate:monthStart,rounds:30,payoutRound:12,status:'active',note:'Synthetic test only'};
    const entry={id:entryId,groupId,date:monthStart,round:1,kind:'contribution',amount:200000,note:''};
    const agentChat=[...(before.data.data.agentChat||[]),
      {id:crypto.randomUUID(),role:'user',content:'Tôi chơi phường ngày 200k 30 kỳ',createdAt:'2026-10-12'},
      {id:crypto.randomUUID(),role:'assistant',content:'Đã ghi sau khi xác nhận',createdAt:'2026-10-12'}];
    const updated={...before.data.data,
      phuongGroups:[...(before.data.data.phuongGroups||[]),group],
      phuongEntries:[...(before.data.data.phuongEntries||[]),entry],agentChat};
    const saved=await request('/api/v1/state','PUT',{data:updated,revision:before.data.revision});
    expected(saved.status===200,'Daily phuong save failed '+saved.status);
    const stateCheck=await request('/api/v1/state');
    expected(stateCheck.data.data.phuongGroups.some(g=>g.id===groupId&&g.cycle==='daily'),'Daily phuong group not stored');
    expected(stateCheck.data.data.phuongEntries.some(e=>e.id===entryId&&e.round===1),'Daily contribution not stored');
    expected(stateCheck.data.data.agentChat.some(m=>m.content.includes('phường ngày')),'Conversation history not stored');
    const journal=await request('/api/v1/journal');
    expected(journal.data.events.some(e=>e.eventType==='phuong_group'&&e.action==='created'),'Missing phuong group audit');
    expected(journal.data.events.some(e=>e.eventType==='phuong_entry'&&e.action==='created'),'Missing phuong payment audit');
    expected(!JSON.stringify(journal.data.events).includes('Tôi chơi phường ngày'),'Chat text must not leak into audit');
  });
  await check('MCP budget reserves daily phuong contributions',async()=>{
    const r=await request('/mcp','POST',{jsonrpc:'2.0',id:4,method:'tools/call',params:{name:'suggest_spending_budget',arguments:{}}});
    const output=JSON.parse(r.data.result.content[0].text);
    expected(output.phuongCommitmentThisMonth===Math.min(30,monthDays)*200000,'MCP failed to reserve daily contributions');
  });
  await check('Persist calendar receivables/payables and audit without private notes',async()=>{
    const before=await request('/api/v1/state');
    expected(before.status===200,'Cannot read calendar state');
    const incoming={id:crypto.randomUUID(),title:'Smoke invoice',direction:'in',amount:3000000,
      dueDate:'2026-10-20',status:'planned',note:'PRIVATE-SCHEDULE-NOTE'};
    const outgoing={id:crypto.randomUUID(),title:'Smoke rent',direction:'out',amount:1500000,
      dueDate:'2026-10-21',status:'planned',note:''};
    const change={...before.data.data,cashPlans:[...(before.data.data.cashPlans||[]),incoming,outgoing]};
    const saved=await request('/api/v1/state','PUT',{data:change,revision:before.data.revision});
    expected(saved.status===200,'Calendar create failed '+saved.status);
    const loaded=await request('/api/v1/state');
    expected(loaded.data.data.cashPlans.some(e=>e.id===incoming.id&&e.direction==='in'&&e.amount===3000000),
      'Expected receivable not retained');
    expected(loaded.data.data.cashPlans.some(e=>e.id===outgoing.id&&e.direction==='out'),'Payable was not retained');
    const journal=await request('/api/v1/journal');
    expected(journal.data.events.some(e=>e.recordId===incoming.id&&e.eventType==='cash_plan'&&e.action==='created'),
      'New planned cashflow absent from journal');
    expected(!JSON.stringify(journal.data.events).includes('PRIVATE-SCHEDULE-NOTE'),'Private note leaked into audit');
  });
  await check('Confirm planned income once and link exactly one real transaction',async()=>{
    const before=await request('/api/v1/state');
    expected(before.status===200,'Cannot read calendar state to settle');
    const incoming=before.data.data.cashPlans.find(x=>x.title==='Smoke invoice');
    expected(Boolean(incoming)&&incoming.status==='planned','Expected planned receivable missing');
    const transactionId=crypto.randomUUID(),paidAt='2026-10-12';
    const record={id:transactionId,type:'income',amount:incoming.amount,date:paidAt,category:'Khác',note:'Theo lịch: Smoke invoice'};
    const change={...before.data.data,
      transactions:[...before.data.data.transactions,record],
      cashPlans:before.data.data.cashPlans.map(x=>x.id===incoming.id?{...x,status:'completed',completedAt:paidAt,linkedTransactionId:transactionId}:x)};
    const saved=await request('/api/v1/state','PUT',{data:change,revision:before.data.revision});
    expected(saved.status===200,'Calendar settlement rejected');
    const loaded=await request('/api/v1/state');
    expected(loaded.data.data.cashPlans.find(x=>x.id===incoming.id)?.linkedTransactionId===transactionId,
      'Settled plan was not linked to actual income');
    expected(loaded.data.data.transactions.filter(x=>x.id===transactionId).length===1,'Duplicate/missing actual income');
    const journal=await request('/api/v1/journal');
    expected(journal.data.events.some(e=>e.recordId===incoming.id&&e.action==='updated'),'Settlement absent from journal');
  });
  await check('Stale revision update blocked', async () => {
    const r=await request('/api/v1/state','PUT',{data:state.data,revision:state.revision});
    expected(r.status===409,'Expected revision conflict 409, got '+r.status);
  });
  await check('Sign out and sign back in', async () => {
    const revoked=token;
    const out=await request('/api/v1/auth/logout','POST');
    expected(out.status===200,'Logout failed');
    token=null;
    const old=await request('/api/v1/state','GET',undefined,revoked);
    expected(old.status===401,'Revoked token still works');
    const login=await request('/api/v1/auth/login','POST',{email,password},'');
    expected(login.status===200 && typeof login.data.token==='string' && login.data.token,'Relogin failed');
    token=login.data.token;
  });
} catch(error) {
  console.error('FAILED:', error instanceof SmokeCheckError ? error.message : 'Unexpected error; details suppressed');
  process.exitCode = 1;
} finally {
  if(accountMayExist){
    try {
      const restoreSession=async()=>{
        const login=await request('/api/v1/auth/login','POST',{email,password},'');
        token=login.status===200 && typeof login.data.token==='string' && login.data.token ? login.data.token : null;
      };
      if(!token) await restoreSession();
      if(token){
        let cleanup=await request('/api/v1/account','DELETE',{password});
        if(cleanup.status===401){
          await restoreSession();
          if(token) cleanup=await request('/api/v1/account','DELETE',{password});
        }
        if(cleanup.status===200 && cleanup.data.deleted===true){
          accountMayExist=false;
          console.log('CLEANUP disposed smoke account');
        } else console.error('WARNING cleanup not confirmed with HTTP',cleanup.status);
      }
    } catch { console.error('WARNING cleanup interrupted by a request failure'); }
  }
  if(accountMayExist){
    console.error('WARNING cleanup not confirmed; account may remain:',email,'Check and remove it manually.');
    process.exitCode = 1;
  }
}
if(!process.exitCode) console.log('SUCCESS:',successful,'staging smoke checks passed');
