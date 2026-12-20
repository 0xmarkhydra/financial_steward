import { randomBytes, randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';

const cases = JSON.parse(readFileSync(process.argv[3] === '--stdin' ? 0 : new URL('cu-cases.json', import.meta.url)));
const [origin, ...ids] = process.argv.slice(2);
const log = row => console.log(JSON.stringify(row,(k,v)=>k==="requestKey" || k==="signature" ? undefined : v));
const names = Object.keys(cases);
for (const [id, turns] of Object.entries(cases)) {
  assert(turns.length, id);
  for (const t of turns) {
    assert(typeof t.q === 'string' && t.q.trim() && (t.match?.length || t.report || t.finalPlan || t.partialPlan || t.cancelPlan || t.plan || t.goal || t.rows || t.balance != null || t.preferences || t.budgets || t.budget || t.tool), id);
    for (const pattern of t.match ?? []) new RegExp(pattern, 'iu');
  }
}
if (!origin || origin === '--list') {
  log({cases:names, turns:Object.values(cases).flat().length});
  process.exit(0);
}
const api = new URL(origin);
assert(api.origin === origin && (api.protocol === 'https:' || ['localhost','127.0.0.1'].includes(api.hostname)));
const selected = ['--stdin','--all'].includes(ids[0]) ? names : ids;
assert(selected.length && selected.every(id => Object.hasOwn(cases,id)), 'Use --list, case IDs or --all');
let token;
async function request(path, body, method = body ? 'POST' : 'GET', auth = token) {
  const res = await fetch(origin + '/api/v1/' + path, {
    method, redirect:'error', signal:AbortSignal.timeout(50000),
    headers:{'Content-Type':'application/json', Accept:path==='ai/chat'?'application/x-ndjson':'application/json',
      ...(auth ? {Authorization:'Bearer '+auth} : {})},
    body:JSON.stringify(body)
  });
  if (!res.ok) throw Error(path+' HTTP '+res.status);
  const events = (await res.text()).trim().split('\n').map(line=>JSON.parse(line));
  const result = events.at(-1);
  if (result.error) throw Error(path+' incomplete');
  if (path==='ai/chat') result.tools = events.map(e=>e.tool).filter(Boolean);
  return result;
}

async function run(id, owner, provider) {
  let conversationId = '';
  const messages = [];
  for (const t of cases[id]) {
    let before = await request('state');
    if (t.photos) {
      const date = new Date().toLocaleDateString('sv-SE',{timeZone:'Asia/Ho_Chi_Minh'});
      const photoExpenses = t.photos.map(([amount,category])=>({id:'photo-'+randomUUID(),amount,category,date}));
      const receipt = await request('state',{owner,revision:before.revision,photoExpenses},'PUT');
      const saved = await request('state');
      assert.equal(saved.revision,before.revision+1);
      assert.equal(saved.data.transactions.length,before.data.transactions.length+photoExpenses.length);
      assert.equal(receipt.transactions.length,photoExpenses.length);
      const history = await request('ai/chats/'+receipt.conversationId+'?owner='+owner);
      const cards = history.messages.slice(-2*photoExpenses.length).filter(m=>m.role==='assistant');
      assert.deepEqual(cards.map(m=>[m.card?.id,m.card?.amount]),photoExpenses.map(p=>[p.id,-p.amount]));
      const alerts = receipt.spendingAlerts ?? [];
      if (t.photoAlert) assert.deepEqual(alerts.map(a=>[a.label,a.amount]),[t.photoAlert]);
      for (const turns of [receipt.messages,history.messages.slice(-2*photoExpenses.length)]) {
        assert.deepEqual(turns.flatMap(m=>m.spendingAlerts ?? []),alerts);
        if (alerts.length && photoExpenses.length>1)
          assert(turns.at(-1).importSummary.includes(photoExpenses.length+' khoản'));
      }
      for (const row of photoExpenses) {
        const actual = saved.data.transactions.find(x=>x.id===row.id);
        assert(actual && actual.type==='expense' && actual.amount===row.amount &&
          actual.date===date && actual.category===row.category,'missing photo transaction');
      }
      before = saved;
    }
    messages.push({role:'user',content:t.q});
    // Match the mobile request window; conversationId retains server history.
    while (messages.length > 1 && (messages.length > 11 ||
      messages.reduce((n,m)=>n+[...m.content].length,0)>6000))
      messages.splice(0,2);
    const start = Date.now();
    const r = await request('ai/chat',{owner,provider,consent:true,mode:'chat',agent:true,
      conversationId,messages,revision:before.revision,toolEvents:true,monthlyReminders:true,
      ...(t.document ? {document:t.document} : {})});
    const {message,action} = r.proposal;
    const tool = action?.name ?? null;
    const args = action?.arguments;
    const ms = Date.now()-start;
    latencies.push(ms);
    log({id,expected:t,message,tool,args,tools:r.tools,ms});
    for (const [key,value] of Object.entries(t.args ?? {})) assert.deepEqual(args?.[key],value,key);
    assert(message?.trim() || action, 'empty answer');
    for (const pattern of t.match ?? []) assert.match(message,new RegExp(pattern,'iu'));
    if (t.report) {
      assert.equal(r.report?.type,t.report.type);
      assert.equal(r.report.currency,'VND');
      assert.equal(r.report.amount,t.report.amount);
      for (const [label,amount] of Object.entries(t.report.rows ?? {}))
        assert.equal(r.report.rows?.find(row=>row.label===label)?.amount,amount,label);
    }
    let reply = message;
    let write;
    const target = t.cancelPlan ?? t.partialPlan ?? t.finalPlan;
    if (target) {
      const targets = before.data.cashPlans.filter(p=>p.status==='planned' && p.direction===target[0] && p.amount===target[1]);
      assert.equal(targets.length,1);
      assert.equal(args?.planId,targets[0].id);
      if (t.cancelPlan) {
        assert.equal(args.confirmed,true);
        assert(!args.following);
        write = 'cancel_cash_plan';
      } else {
        assert.equal(args.partial,Boolean(t.partialPlan));
        assert.equal(args.amount,target[2]);
        write = 'settle_cash_plan';
      }
    } else if (t.plan) write = 'create_cash_plan';
    else if (t.goal) write = 'manage_savings_goal';
    else if (t.preferences) write = 'update_financial_preferences';
    else if (t.budget || t.budgets) write = 'set_budget';
    else if (t.balance != null && action) write = 'set_cash_opening';
    else if (t.rows) write = t.rows.length===1 ? 'record_transaction' : 'record_transactions';
    if (write) {
      assert.equal(tool,write);
      const payload = {confirmed:true,action};
      const result = await request('ai/confirm',payload);
      assert.equal(result.saved,true);
      reply = result.debtReceipt ?? message;
      if (t.budgets) {
        for (const [category,limit] of t.budgets) {
          const line = category+' · '+limit.toLocaleString('vi-VN')+' ₫';
          assert(action.preview?.includes(line),'missing preview: '+line);
          assert(result.debtReceipt?.includes(line),'missing receipt: '+line);
        }
      }
      if (t.alert) {
        const [label,amount] = t.alert;
        const rows = result.spendingAlerts ?? [];
        assert.deepEqual(rows.map(row=>[row.label,row.amount]),[[label,amount]],'budget alert');
        const history = await request('ai/chats/'+r.conversationId+'?owner='+owner);
        assert.deepEqual(history.messages.at(-1)?.spendingAlerts,rows,'budget alerts missing from history');
      }
      if (t.warning) {
        log({id,preview:action.preview,receipt:result.debtReceipt});
        assert(action.preview?.some(line=>line.includes(t.warning)),'missing preview warning');
        assert(result.debtReceipt?.includes(t.warning),'missing receipt warning');
        const history = await request('ai/chats/'+r.conversationId+'?owner='+owner);
        assert.equal(history.messages.at(-1)?.content,reply,'warning missing from chat history');
      }
      if (t.retry) assert.equal((await request('ai/confirm',payload)).saved,true);
    } else assert.equal(tool,t.tool ?? null);
    const after = await request('state');
    const writes = Boolean(write || t.balance != null);
    assert.equal(after.revision,before.revision+Number(writes),'unexpected revision');
    if (!writes) assert.deepEqual(after.data,before.data);
    const today = new Date().toLocaleDateString('sv-SE',{timeZone:'Asia/Ho_Chi_Minh'});
    const [year,m] = today.split('-').map(Number);
    const end = new Date(Date.UTC(year,m,0)).toISOString().slice(0,10);
    if (t.dailyRoom != null) {
      const days = 1 + (Date.parse(end)-Date.parse(today))/86400000;
      const cap = Math.floor(Math.max(0,t.dailyRoom)/days);
      const amount = cap.toLocaleString('vi-VN').replaceAll('.', '[., ]?');
      assert.match(message,new RegExp('(?<!\\d)'+amount+'\\s*(?:₫|đ|VND)','iu'));
    }
    if (t.partialPlan || t.finalPlan) {
      const [direction,planned,actual] = target;
      const closed = after.data.cashPlans.find(p=>p.id===args.planId);
      assert.equal(closed.status,'completed');
      assert.equal(closed.amount,t.partialPlan ? actual : planned);
      const rest = after.data.cashPlans.filter(p=>!before.data.cashPlans.some(x=>x.id===p.id));
      assert.deepEqual(rest.map(p=>[p.direction,p.amount,p.status,p.dueDate]),t.partialPlan ? [[direction,planned-actual,'planned',end]] : []);
      const added = after.data.transactions.filter(p=>!before.data.transactions.some(x=>x.id===p.id));
      assert.deepEqual(added.map(x=>[x.id,x.type,x.amount]),[[closed.linkedTransactionId,direction==='in'?'income':'expense',actual]]);
    }
    if (t.cancelPlan) {
      const expected = structuredClone(before.data);
      expected.cashPlans.find(p=>p.id===args.planId).status = 'cancelled';
      assert.deepEqual(after.data,expected);
    }
    if (t.plan) {
      const {cashPlans = [], ...book} = after.data;
      const {cashPlans: old = [], ...previous} = before.data;
      assert.deepEqual(book,previous);
      assert.equal(cashPlans.length,old.length+1);
      const added = cashPlans.filter(p=>!old.some(x=>x.id===p.id));
      const [direction,amount,date] = t.plan;
      assert.deepEqual(added.map(p=>[p.direction,p.amount,p.dueDate,p.status]),
        [[direction,amount,date==='today'?today:end,'planned']]);
    }
    if (t.goal) {
      const {savingsGoals = [], ...book} = after.data;
      const {savingsGoals: old = [], ...previous} = before.data;
      assert.deepEqual(book,previous);
      const added = savingsGoals.filter(g=>!old.some(x=>x.id===g.id));
      assert.equal(added.length,1);
      const {id: goalId,dueDate,...goal} = added[0];
      assert(goalId);
      assert.deepEqual(goal,t.goal);
      assert.equal(dueDate,end);
    }
    if (t.preferences) assert.deepEqual(after.data,{...before.data,preferences:{...before.data.preferences,...t.preferences}});
    if (t.balance != null) assert.equal(after.data.cashOpening?.amount,t.balance);
    if (t.budget || t.budgets) {
      const expected = new Map(before.data.budgets.map(b=>[b.category,b.limit]));
      for (const [key,value] of t.budgets ?? [t.budget]) expected.set(key,value);
      assert.equal(after.data.budgets.length,expected.size);
      assert.deepEqual(new Map(after.data.budgets.map(b=>[b.category,b.limit])),expected);
      assert.deepEqual({...after.data,budgets:before.data.budgets},before.data);
    }
    if (t.rows) {
      const old = before.data.transactions;
      const added = after.data.transactions.filter(x=>!old.some(y=>y.id===x.id));
      log({id,saved:added.map(({type,amount,category})=>({type,amount,category}))});
      assert.equal(after.data.transactions.length,old.length+t.rows.length);
      assert.deepEqual(added.map(x=>[x.type,x.amount]).sort(),t.rows.map(x=>x.slice(0,2)).sort());
      for (const [type,amount,category] of t.rows) if (category)
        assert(added.some(x=>x.type===type && x.amount===amount && x.category.split(' > ').includes(category)),category);
    }
    if (cases[id].length>1) {
      assert(r.conversationId && (!conversationId || conversationId===r.conversationId),'history missing');
      conversationId = r.conversationId;
      messages.push({role:'assistant',content:reply});
    }
  }
}

let passed = 0;
const failures = [], latencies = [];
async function evaluate() {
  const groups = [selected.filter(id => !cases[id][0].fresh),
    ...selected.filter(id => cases[id][0].fresh).map(id => [id])];
  for (const group of groups) {
    if (!group.length) continue;
    const email = 'cu-eval-' + randomUUID() + '@example.invalid';
    const password = randomBytes(30).toString('hex');
    token = undefined;
    try {
      token = (await request('auth/register',{email,password})).token;
      assert(token);
      const owner = (await request('me')).user.id;
      assert(owner);
      const registration = token;
      const session = (await request('auth/login',{email,password},'POST',null)).token;
      assert(session);
      token = session;
      await request('auth/logout',{},'POST',registration);
      const {user} = await request('me');
      assert(user.id===owner && user.email===email);
      assert.equal((await request('state')).revision,0);
      const {provider} = await request('ai/provider');
      for (const id of group) {
        try {
          await run(id,owner,provider);
          passed++;
          log({id,pass:true});
        } catch (e) {
          failures.push(id);
          log({id,pass:false,error:e.message});
          process.exitCode = 1;
          if (e.code !== 'ERR_ASSERTION') return;
        }
      }
    } finally {
      if (token) {
        try {
          assert.equal((await request('account',{password},'DELETE')).deleted,true);
          log({cleanup:true});
        } catch (e) {
          console.error('Cleanup failed:',email,e.message);
          process.exitCode = 1;
        }
      }
    }
  }
}

try {
  await evaluate();
} finally {
  latencies.sort((a,b)=>a-b);
  const percentile = p => latencies[Math.ceil(latencies.length*p)-1] ?? null;
  log({passed,failed:failures.length,failures,skipped:selected.length-passed-failures.length,
    responses:latencies.length,p50ms:percentile(.5),p95ms:percentile(.95)});
}
