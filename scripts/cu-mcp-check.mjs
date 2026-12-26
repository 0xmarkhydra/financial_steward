// Disposable account only. No model calls or existing user credentials.
import assert from 'node:assert/strict';
import { randomBytes, randomUUID, createHash } from 'node:crypto';

const api = new URL(process.argv[2]);
assert(api.protocol === 'https:' || api.hostname === '127.0.0.1');
const password = randomBytes(30).toString('hex');
const email = 'cu-eval-'+randomUUID()+'@example.invalid';
let token, grant;
async function request(path, body, method = body ? 'POST' : 'GET') {
  const res = await fetch(api.origin + (path === 'mcp' ? '/mcp' : '/api/v1/' + path), {
    method, redirect: 'error', signal: AbortSignal.timeout(30000),
    headers: {'Content-Type':'application/json','X-Cu-Evaluation':'1',...(token && {Authorization:'Bearer '+(path === 'mcp' && grant || token)})},
    body: JSON.stringify(body)
  });
  assert(res.ok, path + ' HTTP ' + res.status);
  return res.json();
}
async function call(name, args) {
  const {result,error} = await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',params:{name,arguments:args}});
  assert(result && !result.isError, name + ': ' + (error?.code ?? result?.content?.[0]?.text?.slice(0,120)));
  return JSON.parse(result.content[0].text);
}
const today = new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Ho_Chi_Minh'}).format(new Date());
const [year,month] = today.split('-').map(Number);
const next = new Date(Date.UTC(year,month,1)).toISOString().slice(0,10);
token = (await request('auth/register',{email,password})).token;
assert(token);
try {
  const owner = (await request('me')).user.id;
  const {revision,data} = await request('state');
  assert(owner && revision === 0 && !data.debts.length);
  data.budgets = Array.from({length:12},(_,i)=>({category:'Group '+(i+1),limit:(i+1)*10000}));
  data.debts = [{id:'loan',name:'Loan',kind:'installment',repaymentType:'installment',original:30000000,
    balance:30000000,minimum:1900000,dueDay:21,createdAt:(year-1)+'-01-01'}];
  await request('state',{owner,revision,data},'PUT');
  const after = await request('state');
  const {result} = await request('mcp',{jsonrpc:'2.0',id:2,method:'tools/list'});
  assert(result.tools.some(t=>t.name==='reconcile_debt_balance'));
  assert(result.tools.find(t=>t.name==='suggest_spending_budget').inputSchema.properties.openingCash);
  const query = {view:'budgets',period:'month'};
  const page = (await call('query_spending',query)).card;
  assert.equal(page.spendNext,2);
  const last = (await call('query_spending',{...query,page:page.spendNext})).card;
  assert.equal(last.spendNext,undefined);
  assert.deepEqual([...page.rows,...last.rows].map(r=>r.label),data.budgets.map(b=>b.category));
  const {card} = await call('suggest_spending_budget',{view:'household',planMonths:3,trialIncome:11000000,
    savingTarget:6000000,monthlyCosts:[{label:'Rent',amount:5000000}],noIncomeMonths:[2]});
  assert.partialDeepStrictEqual(card,{householdNet:1000000,openingBuffer:3000000,
    flexibleSaving:[1000000,0,5000000],flexibleBalance:[5000000,0,1000000]});
  assert.deepEqual(await request('state'),after);
  console.log({budget:true,unchanged:true});
  if (process.env.SMOKE_OAUTH_CLIENT_ID || process.env.SMOKE_ALLOW_OAUTH_CLIENT === '1') {
    grant = await authorize();
    const common = {debtId:'loan',confirmed:true};
    await call('update_debt',{...common,dueDay:1,reason:'Schedule change',requestKey:randomUUID()});
    const args = {...common,requestKey:randomUUID(),source:'statement',asOf:today,balance:29501270,
      paidPeriods:1,totalPeriods:30,nextDueDate:next,nextAmount:1823731};
    const first = await call('reconcile_debt_balance',args);
    assert.equal(first.saved,true);
    assert.equal((await call('reconcile_debt_balance',args)).revision,first.revision);
    const {records} = await call('list_financial_records',{kind:'debt'});
    assert.equal(records.length,1);
    assert.partialDeepStrictEqual(records[0],{balance:29501270,dueDay:1,nonCashPrincipalReduction:498730,
      principalPaidRecorded:0,installmentStatement:{nextDueDate:next}});
    assert.equal((await call('list_upcoming_payments',{period:'next_month'})).plannedOutflow,1823731);
    const saved = await request('state');
    assert.equal(saved.data.debtReconciliations.length,1);
    assert.equal(saved.data.payments.length + saved.data.transactions.length,0);
    console.log({next,loan:true,retry:true});
  } else console.log({loan:'skipped: no OAuth client'});
} finally {
  assert.equal((await request('account',{password},'DELETE')).deleted,true);
  console.log({cleanup:true});
}

// Reuse a public QA client where possible. Registration is persistent and opt-in.
async function authorize() {
  const redirect_uri = 'https://chatgpt.com/connector_platform_oauth_redirect';
  const issuer = api.hostname === '127.0.0.1' ? 'https://mcp.example.test' : api.origin;
  const resource = issuer+'/mcp';
  const verifier = randomBytes(48).toString('base64url');
  const state = randomUUID();
  async function post(path,body) {
    return fetch(api.origin+'/oauth/'+path,{method:'POST',redirect:'manual',
      headers:{...(path === 'authorize' && {Origin:issuer}),'Content-Type':'application/x-www-form-urlencoded'},
      signal:AbortSignal.timeout(12000),body:new URLSearchParams(body)});
  }
  let client_id = process.env.SMOKE_OAUTH_CLIENT_ID;
  if (!client_id) {
    assert.equal(process.env.SMOKE_ALLOW_OAUTH_CLIENT,'1');
    const registration = await fetch(api.origin+'/oauth/register',{method:'POST',redirect:'error',
      headers:{'Content-Type':'application/json'},signal:AbortSignal.timeout(12000),
      body:JSON.stringify({client_name:'ChatGPT QA',redirect_uris:[redirect_uri],
        token_endpoint_auth_method:'none',grant_types:['authorization_code','refresh_token'],response_types:['code']})});
    assert.equal(registration.status,201);
    client_id = (await registration.json()).client_id;
    assert(client_id);
    console.log({publicClientId:client_id});
  }
  const query = new URLSearchParams({client_id,redirect_uri,resource,state,response_type:'code',
    scope:'finance:read finance:write',code_challenge_method:'S256',
    code_challenge:createHash('sha256').update(verifier).digest('base64url')});
  const page = await fetch(api.origin+'/oauth/authorize?'+query,{redirect:'error',signal:AbortSignal.timeout(12000)});
  const request_id = (await page.text()).match(/name="request_id" value="([^"]+)"/)?.[1];
  assert(request_id);
  const consent = await post('authorize',{request_id,consent:'yes',grant_write:'yes',email,password});
  assert.equal(consent.status,303);
  const callback = new URL(consent.headers.get('location'));
  assert.equal(callback.origin+callback.pathname,redirect_uri);
  assert.equal(callback.searchParams.get('state'),state);
  assert.equal(callback.searchParams.get('iss'),issuer);
  const response = await post('token',{grant_type:'authorization_code',client_id,redirect_uri,resource,
    code:callback.searchParams.get('code'),code_verifier:verifier});
  assert.equal(response.status,200);
  const issued = await response.json();
  assert(issued.access_token && issued.scope.split(' ').includes('finance:write'));
  return issued.access_token;
}
