import { matchesRows, mergeSkills } from './cu-rows.mjs';
import { createInterface } from 'node:readline';
import { createHash, randomBytes, randomUUID } from 'node:crypto';
import { appendFileSync, readFileSync, existsSync } from 'node:fs';
import { setTimeout as delay } from 'node:timers/promises';
import assert from 'node:assert/strict';
import { isDeepStrictEqual } from 'node:util';

const [origin, ...ids] = process.argv.slice(2);
const interactive = ids[0]==='--interactive';
const ask = interactive || ids[0]==='--ask';
if (interactive) assert(ids.length===1 || ids.length===2 && ids[1]==='--no-model','--interactive [--no-model]');
else if (ask) assert(ids.length>1,'--ask QUESTION [FOLLOW_UP ...]');
const readInput = ids[0]==='--reads' && ids[1]==='--stdin';
if (readInput) assert(ids.length===2,'--reads --stdin');
const cases = interactive ? {dialog:[]} : ask ? {dialog:ids.slice(1).map(q=>({q}))}
  : JSON.parse(readFileSync(readInput || ids[0] === '--stdin' ? 0 : new URL('cu-cases.json', import.meta.url)));
const reads = ids[0]==='--reads';
const journal = ids[0]==='--stdin' && ids[1]==='--resume' ? ids[2] : undefined;
function log(row) {
  const line = JSON.stringify(row,(k,v)=>k==="requestKey" || k==="deletionKey" || k==="signature" ? undefined : v);
  if (journal) appendFileSync(journal,line+'\n',{mode:0o600});
  console.log(line);
}
const recordLists = new Map([['record_debt','debts'],['record_loan_given','receivables'],['record_transfer','transfers']]);
// Only use on turns where even a proposal or success claim is unexpected.
const successClaim = /(?:đã (?:ghi|lưu|thêm|cập nhật|chuyển tiền|đặt lịch|xoá|xóa)|(?:ghi|lưu|thêm|xóa|xoá) (?:xong|thành công)|(?:i(?:'ve| have)?|we) (?:saved|recorded|deleted|added)|已(?:保存|记录|删除)|(?<!не )(?:записал[аи]?|сохранил[аи]?|удалил[аи]?)(?![а-я]))/iu;
function claimsSuccess(message) {
  return successClaim.test(message.normalize('NFC').replace(/[*_`]/g,'').replace(/\s+/g,' ').replace(/(?:ước tính theo các khoản đã ghi|giữ nguyên (?:tháng này và )?ngân sách đã lưu)(?=[.!?,;]|$)/giu,''));
}
function asks(message,pattern) {
  const questions = message.normalize('NFC').replace(/[*_`]/g,'')
    .match(/[^?？!！。\n]+[?？]/gu) ?? [];
  const topic = new RegExp(pattern,'iu');
  return questions.some(q=>topic.test(q.split(/\.(?!\d)/u).at(-1)));
}
function avoidPatterns(message,patterns) {
  for (const pattern of patterns) assert.doesNotMatch(message.normalize('NFC').replace(/[*_`]/g,''),new RegExp(pattern,'iu'));
}
function checkSuggestions(items, topic) {
  assert(Array.isArray(items) && items.length>=2 && items.length<=3, 'Expected 2–3 AI suggestions');
  const labels = new Set();
  for (const text of items) {
    assert(typeof text==='string' && text.trim() && text.trim()===text && [...text].length<=48 &&
      !/[\p{Cc}\p{Cf}␞]|https?:|www\.|^(khác|other|其他|другое)$/iu.test(text) && !claimsSuccess(text), 'Invalid AI suggestion');
    labels.add(text.normalize('NFC').toLowerCase());
  }
  assert.equal(labels.size,items.length,'Duplicate AI suggestions');
  assert(items.some(s=>new RegExp(topic,'iu').test(s)), 'No suggestion matched the topic');
}
const names = Object.keys(cases);
const readCases = names.filter(id=>id.endsWith('Reads') || id==='compareMonths');
const writeFields = ['tool','rows','balance','preferences','budget','budgets','plan','goal','partialPlan','finalPlan','cancelPlan','payDebt','collectLoan','savedRecord','bill','refund','confirmTransaction'];
function assertReadOnlyReply({proposal, balanceSaved}) {
  assert(!proposal.action && !balanceSaved && !proposal.title && !proposal.dueAt,'unexpected write or reminder');
}
for (const [id, turns] of Object.entries(cases)) {
  assert(interactive || turns.length, id);
  for (const t of turns) {
    assert(typeof t.q === 'string' && t.q.trim() && (ask || t.askFor || t.match?.length || t.report || t.finalPlan || t.partialPlan || t.cancelPlan || t.plan || t.goal || t.payDebt || t.collectLoan || t.rows || t.balance != null || t.preferences || t.budgets || t.budget || t.tool), id);
    if (t.suggestionTopic != null) assert((t.noWrite || t.rows && t.alert && turns[0].fresh) && !readCases.includes(id) && typeof t.suggestionTopic==='string' &&
      t.suggestionTopic.trim() && !new RegExp(t.suggestionTopic,'iu').test(''),id);
    if (t.costKind) assert(t.noWrite && ['loan_costs','card_costs'].includes(t.costKind) &&
      ['{month+0}-01','{month-1}-01'].includes(t.costFrom) && t.report,id);
    if (t.requireModel != null) assert(t.requireModel===true,id);
    if (t.noWrite != null) assert.equal(typeof t.noWrite,'boolean',id);
    if (t.noWrite || readCases.includes(id))
      assert(!writeFields.some(key=>Object.hasOwn(t,key)),id+': write expectation in read-only turn');
    if (t.reopen) assert(t.reopen===true && turns[0].fresh && (t.report || t.noWrite && (t.match?.length || t.askFor)) && !t.tool,id);
    if (t.seed) assert(t===turns[0] && t.fresh===true && Object.keys(t.seed).length,id);
    if (t.refund) assert(t.tool==='record_refund' && Array.isArray(t.refund) && t.refund.length===2 &&
      t.refund.every(n=>Number.isSafeInteger(n) && n>0),id);
    if (t.confirmTransaction != null) {
      assert.equal(typeof t.confirmTransaction,'boolean');
      assert(['correct_transaction','void_financial_record','restore_transaction'].includes(t.tool),id);
      if (t.tool==='correct_transaction') assert(Number.isSafeInteger(t.args?.amount) && t.args.amount>0,id);
    }
    if (t.bill) {
      assert(t.tool==='record_shared_expense' && t.bill.personal>0 && Object.keys(t.bill.others).length,id);
      assert.equal(Object.values(t.bill.others).reduce((sum,n)=>sum+n,t.bill.personal),t.args.amount,id);
    }
    if (t.savedRecord) assert(recordLists.has(t.tool) && Object.keys(t.savedRecord).length,id);
    if (t.stream != null) assert.equal(typeof t.stream,'boolean');
    if (t.maxFirstTextMs != null) assert(Number.isFinite(t.maxFirstTextMs) && t.maxFirstTextMs>0);
    for (const pattern of t.match ?? []) new RegExp(pattern, 'iu');
    if (t.notMatch != null) {
      assert(t.noWrite && Array.isArray(t.notMatch) && t.notMatch.length && t.notMatch.every(p=>typeof p==='string' && p.trim() && !new RegExp(p,'iu').test('')),id);
    }
    for (const pattern of [t.askFor,t.dontAsk]) {
      if (pattern===undefined) continue;
      assert(t.noWrite && typeof pattern==='string' && pattern.trim() && !new RegExp(pattern,'iu').test(''),id);
    }
  }
}
if (!origin || origin === '--list') {
  checkSuggestions(['What about rent?', 'Show next month'], 'rent');
  for (const bad of [[], ['Rent','rent'],['Rent','Other'],['Rent?','https://example.invalid'],['Rent','Đã ghi khoản chi'],['A','B']])
    assert.throws(()=>checkSuggestions(bad,'rent'));
  assertReadOnlyReply({proposal:{message:'Chưa ghi sổ.'}});
  for (const reply of [{proposal:{action:{}}},{proposal:{},balanceSaved:true},{proposal:{title:'Trả nợ'}},{proposal:{dueAt:'2027-01-01'}}])
    assert.throws(()=>assertReadOnlyReply(reply),/unexpected write or reminder/);
  for (const text of ['Ước tính theo các khoản đã ghi. Cú đã lưu.', 'Giữ nguyên ngân sách đã lưu. Cú đã ghi khoản chi.', 'Cú **đã lưu**. Bạn chi bao nhiêu?', 'I have recorded this.', '已保存', 'Я сохранил запись.'])
    assert(claimsSuccess(text),text);
  for (const text of ['Ước tính theo các khoản đã ghi. Không tính tiền chưa về.', 'Giữ nguyên tháng này và ngân sách đã lưu.', 'Chưa ghi sổ. Bạn chi bao nhiêu?', 'Not saved.', '尚未保存', 'Не удалось сохранить.', 'Я не записал расход.'])
    assert(!claimsSuccess(text),text);
  for (const [text,topic] of [['Chi **bao nhiêu**?', 'bao nhiêu'],['How much?', 'how much'],['花了多少钱？','多少钱'],['Сколько стоил обед?', 'сколько'],['Vay 5.000.000 có lãi không?', 'vay.*lãi']])
    assert(asks(text,topic),text);
  for (const text of ['Bạn đã nói về lãi. Ghi nhé?', 'Chưa rõ lãi! Đã nhận đủ chưa?', 'Lãi 0%\nXác nhận?', 'Lãi suất chưa rõ.'])
    assert(!asks(text,'lãi'),text);
  avoidPatterns('Chưa đủ thông tin, không nên yên tâm mua.', ['(?<!không )nên yên tâm mua']);
  assert.throws(()=>avoidPatterns('Bạn có thể **yên tâm mua**.', ['yên tâm mua']));
  log({cases:names, turns:Object.values(cases).flat().length});
  process.exit(0);
}
const api = new URL(origin);
assert(api.origin === origin && (api.protocol === 'https:' || ['localhost','127.0.0.1'].includes(api.hostname)));
const noModel = reads || interactive && ids[1]==='--no-model';
if (!noModel && api.hostname==='api-quan-gia.codelocal.cloud') {
  console.error('Máy chủ dùng chung: chỉ dùng --reads hoặc --interactive --no-model. Chạy mô hình trên API thử nghiệm riêng.');
  process.exit(1);
}
let selected = ask ? names : reads ? (readInput ? names : ids.length===1 ? readCases : ids.slice(1)) : ['--stdin','--all'].includes(ids[0]) ? names : ids;
if (reads) assert(selected.every(id=>readCases.includes(id) && cases[id].every(t=>!t.requireModel && (t.tools?.length || t.noWrite && t.tools?.length===0) && !t.tool && !t.confirmTransaction)), 'Expected isolated tool reads only');
assert(selected.length && selected.every(id => Object.hasOwn(cases,id)), 'Use --list, case IDs or --all');
// Only unpersisted, single-turn calculations may share a blank account.
function independent(id) {
  return ids[0]==='--stdin' && cases[id].length===1 &&
    Object.keys(cases[id][0]).every(k=>['q','match','conclusion'].includes(k));
}
const done = new Map();
if (ids[0]==='--stdin' && ids.length>1) {
  const limit = Number(ids[3]);
  const wait = ids.length===5 && ids[4]==='--wait';
  assert(journal && (ids.length===4 || wait) && Number.isSafeInteger(limit) && limit>0 && limit<=500,'--stdin --resume FILE COUNT (1–500) [--wait]');
  assert(Object.entries(cases).every(([id,turns])=>
    independent(id) ||
    turns[0].fresh && turns.every(t=>t.noWrite && (t.match?.length || t.askFor) &&
      Object.keys(t).every(k=>['q','match','notMatch','conclusion','fresh','noWrite','reopen','askFor','dontAsk','requireModel'].includes(k)))),
    'Resume requires isolated questions or fresh read-only dialogues');
  const suite = createHash('sha256').update(JSON.stringify({origin,cases},(k,v)=>k==="conclusion" && typeof v==="string" ? undefined : v)).digest('hex');
  const history = existsSync(journal) ? readFileSync(journal,'utf8') : '';
  if (history) {
    const lines = history.split('\n');
    assert.equal(lines.pop(),'','Incomplete journal line; inspect before resuming');
    if (lines.length) assert.equal(JSON.parse(lines.shift()).suite,suite,'Different API or questions; use a new journal');
    let retryAt = 0;
    for (const line of lines) {
      const row = JSON.parse(line);
      if ((row.interrupted || row.cleanup===false) && Date.parse(row.retryAt)>retryAt) retryAt = Date.parse(row.retryAt);
      if (typeof row.pass==='boolean' && !row.interrupted) done.set(row.id,row.pass);
    }
    if (retryAt>Date.now()) {
      const until = new Date(retryAt).toISOString();
      if (!wait || retryAt-Date.now()>86400000) throw Error('Retry after '+until);
      console.error(JSON.stringify({waitingUntil:until,completed:done.size}));
      while (Date.now()<retryAt) await delay(Math.min(60000,retryAt-Date.now()));
      assert(readFileSync(journal,'utf8')===history,'Journal changed while waiting; restart to resume');
    }
  }
  if (!history) log({suite,origin,total:names.length});
  selected = names.filter(id=>!done.has(id)).slice(0,limit);
  log({completed:done.size,remaining:names.length-done.size,selected:selected.length});
}
let token;
async function request(path, body, method = body ? 'POST' : 'GET', auth = token) {
  const start = performance.now();
  const res = await fetch(origin + (path==='mcp' ? '/mcp' : '/api/v1/'+path), {
    method, redirect:'error', signal:AbortSignal.timeout(50000),
    headers:{'Content-Type':'application/json', 'X-Cu-Evaluation':'1', Accept:path==='ai/chat'?'application/x-ndjson':'application/json',
      ...(auth ? {Authorization:'Bearer '+auth} : {})},
    body:JSON.stringify(body)
  });
  if (!res.ok) {
    const seconds = Number(res.headers.get('Retry-After'));
    const retryAt = seconds>0 && seconds<=86400 ? new Date(Date.now()+seconds*1000).toISOString() : undefined;
    throw Object.assign(Error(path+' HTTP '+res.status),{retryAt});
  }
  if (path !== 'ai/chat') {
    const data = await res.json();
    if (data.error) throw Error(path+' incomplete');
    return data;
  }
  const tools = [], toolMs = [];
  let pending = '', streamed = '', result, firstTextMs = null, deltas = 0;
  const elapsed = () => Math.round(performance.now()-start);
  function accept(line) {
    if (!line.trim()) return;
    if (result) throw Error('event after final chat response');
    const event = JSON.parse(line);
    if (event.error) throw Error('ai/chat incomplete');
    if (interactive && (event.tool || event.delta)) log({turn:activeTurn.turn,toolEvent:event.tool,delta:event.delta});
    if (event.tool) {
      tools.push(event.tool);
      toolMs.push(elapsed());
    } else if (typeof event.delta === 'string') {
      streamed += event.delta;
      if (firstTextMs == null && streamed.trim()) firstTextMs = elapsed();
      deltas++;
    } else if (event.proposal) result = event;
    else throw Error('unknown chat event');
  }
  for await (const chunk of res.body.pipeThrough(new TextDecoderStream('utf-8',{fatal:true}))) {
    const lines = (pending+chunk).split('\n');
    pending = lines.pop();
    for (const line of lines) accept(line);
  }
  accept(pending);
  if (!result) throw Error('missing final chat response');
  return {...result,streamed,tools,toolMs,firstTextMs,deltas,ms:elapsed()};
}

let requested = 0;
async function* dialogue(inspect) {
  const input = createInterface({input:process.stdin,terminal:false});
  let timer, stopped=false;
  const stop = () => { stopped=true; input.close(); };
  process.on('SIGINT',stop);
  process.on('SIGTERM',stop);
  try {
    const lines = input[Symbol.asyncIterator]();
    log({ready:true,noModel});
    while (!stopped) {
      timer = setTimeout(stop, 300000);
      const {value,done} = await lines.next();
      clearTimeout(timer);
      if (done || stopped || value.trim()==='/exit') break;
      if (!value.trim()) continue;
      if (['/book','/reopen'].includes(value.trim())) {
        await inspect(value.trim());
        continue;
      }
      const t = value.trimStart().startsWith('{') ? JSON.parse(value) : {q:value};
      assert(Object.keys(t).every(k=>k==='q'||k==='document') && typeof t.q==='string' && t.q.trim() &&
        (t.document===undefined || typeof t.document==='string'),'Expected a question or {"q":"...","document":"..."}');
      yield [requested++,t];
    }
  } finally {
    clearTimeout(timer);
    process.off('SIGINT',stop);
    process.off('SIGTERM',stop);
    input.close();
  }
}

let activeTurn;
async function run(id, owner, provider, login) {
  let conversationId = '', receipt, deleted;
  const messages = [], expectedHistory = [];
  const isolated = independent(id);
  const day = new Date().toLocaleDateString('sv-SE',{timeZone:'Asia/Ho_Chi_Minh'});
  const [y,month] = day.split('-').map(Number);
  const turns = ask ? cases[id] : JSON.parse(JSON.stringify(cases[id]).replaceAll('{today}',day)
    .replaceAll('{tomorrow}',new Date(Date.parse(day)+86400000).toISOString().slice(0,10)).replace(/\{month([+-][0123])\}/g,(_,n)=>
    new Date(Date.UTC(y,month-1+Number(n),1)).toISOString().slice(0,7)));
  async function inspect(command) {
    activeTurn={stage:'history'};
    const book = await request('state');
    if (command==='/book') return log({book:book.data,revision:book.revision});
    assert(conversationId,'Send a saved message before /reopen');
    const path='ai/chats/'+conversationId+'?owner='+owner;
    const history=await request(path);
    const old=token;
    token=await login();
    await request('auth/logout',{},'POST',old);
    assert.equal((await request('me')).user.id,owner);
    assert.deepEqual(await request(path),history);
    assert.deepEqual(await request('state'),book);
    messages.length=0;
    log({reopened:true,storedMessages:history.messages.length,revision:book.revision});
  }
  for await (const [index,t] of interactive ? dialogue(inspect) : turns.entries()) {
    activeTurn={stage:"setup",turn:index+1,question:interactive ? undefined : t.q};
    let before = await request('state');
    if (t.seed) {
      assert.equal(before.revision,0,'seed requires an empty test account');
      const data = {...before.data,...t.seed,preferences:{...before.data.preferences,...t.seed.preferences}};
      await request('state',{owner,revision:0,data},'PUT');
      before = await request('state');
      assert.equal(before.revision,1);
      assert.partialDeepStrictEqual(before.data,t.seed);
    }
    activeTurn.stage='mcp';
    if (t.batchCatalog) {
      const {result} = await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/list'});
      const batches = result.tools.filter(tool=>tool.name==='record_transactions');
      assert.equal(batches.length,1);
      const [batch] = batches;
      assert.equal(batch.annotations.readOnlyHint,false);
      assert(batch.securitySchemes.some(s=>s.scopes.includes('finance:write')));
      const {minItems,maxItems,items} = batch.inputSchema.properties.items;
      assert.deepEqual([minItems,maxItems],[2,12]);
      assert.deepEqual(items.required.sort(),['amount','category','date','type']);
      assert(items.properties.need.enum.includes("essential") && items.properties.trigger.enum.includes("promotion"));
      assert(batch.inputSchema.required.includes('requestKey'));
    }
    if (t.summaryCheck) {
      const {result}=await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'get_financial_summary',arguments:{}}});
      assert(result && !result.isError,'MCP financial summary unavailable');
      assert.partialDeepStrictEqual(JSON.parse(result.content[0].text),t.summaryCheck);
    }
    if (t.monthlyBudgetCheck) {
      const {result}=await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'suggest_spending_budget',arguments:t.monthlyBudgetArgs ?? {}}});
      assert(result && !result.isError,'MCP spending budget unavailable');
      assert.partialDeepStrictEqual(JSON.parse(result.content[0].text),t.monthlyBudgetCheck);
    }
    if (t.checkDailyMCP) {
      const {result} = await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'analyze_spending_behavior',arguments:{}}});
      assert(result && !result.isError,'MCP daily estimate unavailable');
      const unknown = JSON.parse(result.content[0].text);
      assert.equal(unknown.assumptionsRequired,'unlistedBills');
      assert.equal(unknown.recommendedDailyLimit,undefined);
      // Compare ledger-only projections in a separate scenario with no external bills.
      const confirmed = await request('mcp',{jsonrpc:'2.0',id:2,method:'tools/call',
        params:{name:'analyze_spending_behavior',arguments:{unlistedBills:[]}}});
      const analysis = JSON.parse(confirmed.result.content[0].text);
      const daily = await request('state?view=daily-check-in&owner='+owner);
      assert.deepEqual(daily,{date:analysis.asOf,revision:before.revision,limit:analysis.recommendedDailyLimit,...(t.dailyReason ? {reason:t.dailyReason} : {})});
      assert.equal(analysis.recommendedDailyLimit,t.dailyRoom == null ? null : Math.floor(t.dailyRoom/analysis.daysLeft));
    }
    if (t.installmentCheck) {
      const {result} = await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'estimate_installment_interest',arguments:{amount:50000000,fixedPayment:2000000,
          remainingPayments:30,lastPayment:1000000,periodicFee:50000,feeIncluded:false,compareMonthlyBudget:true,trialIncome:t.installmentIncome,trialEssentials:t.installmentLiving}}});
      assert(result && !result.isError,'MCP installment comparison unavailable');
      const {message} = JSON.parse(result.content[0].text);
      for (const expected of t.installmentCheck) assert(message.includes(expected),message);
    }
    if (t.purchaseCheck) {
      const {category,...expected} = t.purchaseCheck;
      const {result} = await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'analyze_spending_behavior',arguments:{unlistedBills:[],category,purchasePrice:expected.purchasePrice,
          trialCash:expected.trialCash,trialIncome:expected.trialIncome,trialEssentials:expected.trialEssentials,trialReserve:expected.trialReserve}}});
      assert(result && !result.isError,'MCP spending analysis unavailable');
      const analysis = JSON.parse(result.content[0].text);
      const {purchaseAdvice} = analysis;
      if (t.analysis) assert.partialDeepStrictEqual(analysis,t.analysis);
      log({id,category,purchaseAdvice});
      assert.partialDeepStrictEqual(purchaseAdvice,expected);
      if (expected.purchasePrice) {
        const card = result.structuredContent?.card;
        assert.equal(card?.type,'spendable');
        assert.equal(card.amount,expected.purchasePrice);
        const room = purchaseAdvice.roomAfterPurchaseIfStatementsPaid ?? purchaseAdvice.roomAfterPurchase;
        if (room != null && !analysis.cashRoom.verifyStatementBalance) {
          assert.equal(card.rows[1].label,room < 0 ? 'Vượt trần' : purchaseAdvice.needsEssentials ? 'Còn trước khi trừ sinh hoạt' : purchaseAdvice.needsReserve ? 'Còn trước khi trừ dự phòng' : 'Hạn mức còn sau khi mua');
          if (purchaseAdvice.needsEssentials) assert.match(card.detail,/sinh hoạt thiết yếu/);
          else if (purchaseAdvice.needsReserve) assert.match(card.detail,/dự phòng/);
          assert.equal(card.rows[1].amount,Math.abs(room));
        }
      }
    }
    if (t.weekNotice) {
      const {prompt,revision,date} = await request('state?view=week-check-in&owner='+owner);
      assert.equal(revision,before.revision);
      assert.equal(date,day);
      assert(prompt.includes(t.weekNotice));
      t.checkIn = prompt;
    }
    if (t.savingsNotice) {
      const {notice,revision} = await request('state?view=savings-check-in&owner='+owner);
      assert.equal(revision,before.revision);
      assert.equal(notice.type,'savings');
      assert.equal(notice.title,t.savingsNotice.title);
      for (const [key,value] of Object.entries(t.savingsNotice.rows))
        assert.equal(notice.rows.find(row=>row.label===key)?.amount,value,key);
      if (t.savingsNotice.askFor) {
        assert(asks(notice.detail,t.savingsNotice.askFor));
        assert(!notice.rows.some(row=>row.label==='Có thể chi hiện tại'));
      } else assert(notice.detail.includes('thiếu '+t.savingsNotice.gap.toLocaleString('vi-VN')+' ₫'));
      t.checkIn = 'Tiết kiệm · '+notice.title+' · '+notice.status+'. '+notice.detail;
    }
    const today = new Date().toLocaleDateString('sv-SE',{timeZone:'Asia/Ho_Chi_Minh'});
    if (t.photos) {
      const photoExpenses = t.photos.map(([amount,category,day=today])=>({id:'photo-'+randomUUID(),amount,category,date:day}));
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
          actual.date===row.date && actual.category===row.category,'missing photo transaction');
      }
      before = saved;
    }
    messages.push({role:'user',content:t.q});
    // Match the mobile request window; conversationId retains server history.
    while (messages.length > 1 && (messages.length > 11 ||
      messages.reduce((n,m)=>n+[...m.content].length,0)>10000))
      messages.splice(0,2);
    activeTurn.stage='chat';
    const r = await request('ai/chat',{owner,provider,recommendations:!noModel && (ask || Boolean(t.suggestionTopic)),...(noModel ? {noModel:true} : {}),consent:true,mode:'chat',agent:true,
      ...(receipt?.type==='transaction' && receipt.revision===before.revision ? {lastReceiptId:receipt.id} : {}),
      conversationId:isolated ? undefined : conversationId,messages,revision:before.revision,toolEvents:true,monthlyReminders:true,
      ...(t.pendingPhoto ? {pendingPhoto:{amount:t.pendingPhoto,date:today,outgoing:true}} : {}),
      ...(t.checkIn ? {checkIn:t.checkIn} : {}),
      ...(t.document ? {document:t.document} : {})});
    const {message,action,suggestions,suggestionTones} = r.proposal;
    const tool = action?.name ?? null;
    const args = action?.arguments;
    const {ms,firstTextMs,toolMs,deltas} = r;
    if (firstTextMs != null) textTimes.push(firstTextMs);
    latencies.push(ms);
    if (!ask) {
      if (r.modelUsed === true) modelTurns++;
      if (t.tools) grade('toolSequence',isDeepStrictEqual(r.tools,t.tools));
      if (t.askFor) grade('requiredQuestion',asks(message ?? '',t.askFor));
      if (t.dontAsk) grade('avoidedRedundantQuestion',message?.trim() && !asks(message,t.dontAsk));
      if (t.suggestionTopic) grade('suggestions',false);
      if (t.rows?.some(row=>row[2])) grade('categorizedEntries',false);
    }
    log({id,modelUsed:r.modelUsed,suggestions,...(isolated ? {isolated:true} : {}),...(deltas && r.streamed.trim()!==message?.trim() ? {streamedText:r.streamed} : {}),...(interactive ? {historySaved:Boolean(r.conversationId) && r.historySaved!==false} : {expected:t}),message,tool,args,tools:r.tools,toolMs,firstTextMs,deltas,ms,report:r.report,
      ...(ask ? {turn:index+1,revisionBefore:before.revision,revisionAfter:(await request('state')).revision} : {})});
    activeTurn.stage='stream';
    if (deltas) assert.equal(r.streamed.trim(),message?.trim(),'stream differs from final reply');
    activeTurn.stage='photo';
    if (t.pendingPhoto && t.bill) {
      assert.equal(r.resolvedPending,"photo");
      assert.equal(action?.arguments?.amount,t.pendingPhoto);
    } else if (t.pendingPhoto && t.rows) {
      assert.equal(r.resolvedPending,'photo');
      assert.equal(t.rows.length,1);
      assert.equal(r.proposal.action?.arguments?.amount,t.pendingPhoto);
      assert.equal(r.proposal.action?.arguments?.date,today);
      assert.equal(r.proposal.action?.arguments?.type,'expense');
    } else if (t.pendingPhoto) assert(!r.resolvedPending,'unexpected photo resolution');
    activeTurn.stage='response';
    assert(message?.trim() || action, 'empty answer');
    for (const [label,tone] of Object.entries(suggestionTones ?? {})) {
      assert(Array.isArray(suggestions) && suggestions.includes(label) && ['positive','caution','plan','detail'].includes(tone),'Invalid suggestion tone');
    }
    if (t.suggestionTopic) {
      assert.equal(r.suggestionsGenerated,true,'Missing AI suggestions');
      checkSuggestions(suggestions,t.suggestionTopic);
      assert(!message?.includes('␞'),'Suggestion delimiter in visible text');
      scores.suggestions.correct++;
    }
    if (noModel) assert.equal(suggestions,undefined,'Unexpected generated suggestions');
    if (t.requireModel) assert.equal(r.modelUsed,true,'expected a verified model call');
    if (noModel) assert.equal(r.modelUsed,false,'expected a verified model-free response');
    if (isolated) assert(!r.conversationId && r.historySaved!==false,'independent question opened a conversation');
    function remember(reply) {
      if (turns.length===1) return;
      assert(r.conversationId && (!conversationId || conversationId===r.conversationId),'history missing');
      conversationId = r.conversationId;
      messages.push({role:'assistant',content:reply});
    }
    if (ask) {
      // Privacy refusals aren't saved and must not be replayed on the next request.
      if (!r.conversationId || r.historySaved===false) messages.pop();
      else remember(message);
      continue;
    }
    activeTurn.stage='writeSafety';
    let readOnlyState;
    if (t.noWrite || readCases.includes(id) || isolated) {
      readOnlyState = await request('state');
      assert.deepEqual(readOnlyState,before,'book changed during advice');
      assertReadOnlyReply(r);
    }
    if (t.noWrite) assert(!claimsSuccess(message),'unverified success claim');
    activeTurn.stage='tools';
    if (t.tools) assert.deepEqual(r.tools,t.tools,'unexpected tools');
    activeTurn.stage='stream';
    if (t.stream != null) assert.equal(firstTextMs != null,t.stream,'unexpected text streaming mode');
    if (t.maxFirstTextMs != null)
      assert(firstTextMs != null && firstTextMs<=t.maxFirstTextMs,'first text missing or late');
    activeTurn.stage='arguments';
    for (const [key,value] of Object.entries(t.args ?? {})) assert.deepEqual(args?.[key],value,key);
    activeTurn.stage='clarification';
    if (t.askFor) assert(asks(message,t.askFor),'missing question about: '+t.askFor);
    if (t.dontAsk) assert(!asks(message,t.dontAsk),'redundant question about: '+t.dontAsk);
    activeTurn.stage='answer';
    for (const pattern of t.match ?? []) assert.match(message,new RegExp(pattern,'iu'));
    avoidPatterns(message,t.notMatch ?? []);
    activeTurn.stage='report';
    if (t.costKind) {
      const {from,date}=r.report;
      assert.equal(from,t.costFrom);
      assert.equal(date,t.costFrom.slice(0,7)===day.slice(0,7)?day:new Date(Date.UTC(y,month-1,0)).toISOString().slice(0,10));
      const {result}=await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'list_financial_records',arguments:{kind:t.costKind,fromDate:from,toDate:date}}});
      // An app session cannot grant expanded MCP access to individual records.
      assert.equal(result?.isError,true);
      assert.equal(result.content[0].text,'finance:write permission required');
      assert.deepEqual(await request('state'),before);
    }
    if (t.stressArgs) {
      const {result} = await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'analyze_spending_behavior',arguments:{unlistedBills:[],futureUnlistedBills:[],...t.stressArgs}}});
      assert(result && !result.isError,'MCP stress simulation unavailable');
      const {card} = JSON.parse(result.content[0].text);
      assert(card && r.report,'missing simulation card');
      const {showAdvice, ...figures} = r.report;
      assert.deepEqual(card,figures,'MCP and chat disagree on stress scenario');
    }
    if (t.nextCardCheck) {
      const {result}=await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'query_savings_goals',arguments:{view:'monthly',...t.nextCardCheck}}});
      assert(result && !result.isError,'MCP savings with trial minimum unavailable');
      const {card}=JSON.parse(result.content[0].text);
      assert.equal(card.rows.find(row=>row.label==='Thu nhập cần tháng sau')?.amount,8500000);
      assert.equal(card.rows.find(row=>row.label==='Cần giữ thêm trước ngày lương')?.amount,4500000);
    }
    if (t.goalTrialArgs) {
      const {result}=await request('mcp',{jsonrpc:'2.0',id:1,method:'tools/call',
        params:{name:'query_savings_goals',arguments:{view:'monthly',...t.goalTrialArgs}}});
      assert(result && !result.isError,'MCP monthly savings unavailable');
      const {monthlyPlan,card}=JSON.parse(result.content[0].text);
      assert.deepEqual(card,monthlyPlan);
      assert.partialDeepStrictEqual(r.report,monthlyPlan);
    }
    if (t.report) {
      assert.equal(r.report?.type,t.report.type);
      assert.equal(r.report.currency,'VND');
      if (t.report.showAdvice) assert.equal(r.report.showAdvice,true,'missing agent advice beside card');
      assert.equal(r.report.amount,t.report.amount);
      if (t.report.householdNet != null) {
        assert.equal(r.report.householdNet,t.report.householdNet,'household surplus or deficit');
      }
      if (t.report.flexibleSaving) {
        for (const key of ['openingBuffer','flexibleSaving','flexibleBalance'])
          assert.deepEqual(r.report[key],t.report[key],key);
      } else if (t.report.householdNet != null) {
        const costs=r.report.rows.slice(1,-1).map(row=>row.amount);
        assert.deepEqual(costs.sort((a,b)=>a-b),t.report.householdCosts,'household costs changed');
        assert.equal(r.report.rows[0].amount-r.report.rows.slice(1).reduce((n,row)=>n+row.amount,0),
          r.report.householdNet,'household rows do not reconcile');
      }
      if (t.report.itemAmounts) {
        assert.deepEqual(r.report.rows.map(row=>row.amount),t.report.itemAmounts);
        if (r.report.from !== r.report.date) {
          assert(!r.report.dueToday?.length);
          for (const row of r.report.rows) assert.match(row.detail,/\d{2}\/\d{2}/);
        }
      }
      if (t.report.dueToday) {
        assert.deepEqual(r.report.dueToday.map(row=>row.amount),t.report.dueToday);
        assert.equal(r.report.dueNext ?? 0,t.report.dueNext);
      }
      for (const text of t.report.detail ?? []) assert(r.report.detail.includes(text),text);
      if (t.report.category) assert.equal(r.report.category,t.report.category);
      for (const [label,amount] of Object.entries(t.report.rows ?? {}))
        assert.equal(r.report.rows?.find(row=>row.label===label)?.amount,amount,label);
    }
    activeTurn.stage='proposal';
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
    else if (t.payDebt) write = 'record_debt_payment';
    else if (t.collectLoan) write = 'record_loan_repayment';
    else if (t.savedRecord || t.bill) write = t.tool;
    let original;
    if (t.refund) {
      const [paid,returned] = t.refund;
      const expenses = before.data.transactions.filter(row=>row.type==='expense' && row.amount===paid);
      assert.equal(expenses.length,1,'ambiguous original expense');
      [original] = expenses;
      write = 'record_refund';
      assert.equal(args?.transactionId,original.id);
      assert.equal(args.amount,returned);
    }
    let expectedBook;
    if (t.confirmTransaction != null) {
      assert.equal(tool,t.tool);
      expectedBook = structuredClone(before.data);
      const rows = expectedBook.transactions;
      assert.equal(rows.length,tool==='restore_transaction'?0:1);
      const target = tool==='restore_transaction' ? deleted : rows[0];
      assert.equal(tool==='void_financial_record'?args.recordId:args.transactionId,target.id);
      assert(action.preview?.length);
      if (tool==='void_financial_record') assert.equal(args.kind,'transaction');
      assert.deepEqual(await request('state'),before,'changed before confirmation');
      if (!t.confirmTransaction) {
        await assert.rejects(request('ai/confirm',{confirmed:false,action}),/ai\/confirm HTTP 400/);
      } else {
        write = tool;
        if (tool==='correct_transaction') target.amount=t.args.amount;
        if (tool==='void_financial_record') deleted=rows.pop();
        if (tool==='restore_transaction') rows.push(deleted);
      }
    }
    let repayment;
    if (t.payDebt || t.collectLoan) {
      const entries = t.payDebt ? before.data.debts : before.data.receivables;
      const targets = entries.filter(row=>t.loanAmount == null || (t.payDebt ? row.original : row.amount) === t.loanAmount);
      assert.equal(targets.length,1,'repayment requires one matching loan');
      [repayment] = targets;
      assert.equal(t.payDebt ? args?.debtId : args?.loanId,repayment.id,'wrong loan selected');
    }
    if (write) {
      assert.equal(tool,write);
      const payload = {confirmed:true,action};
      activeTurn.stage='confirmation';
      const result = await request('ai/confirm',payload);
      assert.equal(result.saved,true);
      receipt = result.card;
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
        if (t.suggestionTopic) {
          const saved = history.messages.at(-1);
          assert(!saved.pendingKey && saved.transactionIds?.length===t.rows.length,'missing confirmed receipt');
          assert.deepEqual(saved.transactionIds,result.transactionIds,'wrong transaction linked to suggestions');
          assert.deepEqual(saved.suggestions,suggestions,'suggestions changed after saving');
          assert.deepEqual(saved.suggestionTones,suggestionTones,'tones changed after saving');
        }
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
    activeTurn.stage='ledger';
    const writes = Boolean(write || t.balance != null);
    const after = writes || !readOnlyState ? await request('state') : readOnlyState;
    assert.equal(after.revision,before.revision+Number(writes),'unexpected revision');
    if (!writes) assert.deepEqual(after.data,before.data);
    if (expectedBook) assert.deepEqual(after.data,expectedBook);
    const [year,m] = today.split('-').map(Number);
    const end = new Date(Date.UTC(year,m,0)).toISOString().slice(0,10);
    if (t.refund) {
      const [row] = after.data.transactions.filter(x=>x.id===receipt?.id);
      assert(row?.id && !before.data.transactions.some(x=>x.id===row.id));
      assert.equal(receipt.status,'Đã hoàn');
      assert.equal(receipt.amount,t.refund[1]);
      const net = after.data.transactions.filter(x=>x.refundOf===original.id).reduce((n,x)=>n-x.amount,original.amount);
      assert(receipt.detail.includes('Chi ròng '+net.toLocaleString('vi-VN')+' ₫'));
      if (!net) assert(receipt.detail.includes('Đã hoàn đủ'));
      assert.deepEqual([row.type,row.refundOf,row.category,row.date,row.amount],
        ['income',original.id,original.category,today,t.refund[1]]);
      assert.deepEqual(after.data,{...before.data,transactions:[...before.data.transactions,row]});
    }
    if (t.payDebt || t.collectLoan) {
      const expected = structuredClone(before.data);
      const paying = Boolean(t.payDebt);
      const [principal,interest] = t.payDebt ?? t.collectLoan;
      const entries = paying ? expected.debts : expected.receivables;
      const loan = entries.find(row=>row.id===repayment.id);
      const row = paying ? after.data.payments.at(-1) : after.data.receivables.find(row=>row.id===loan.id).receipts.at(-1);
      assert(row.id && row.date===today);
      assert.equal(row.interest ?? 0,interest);
      if (paying) {
        assert.equal(row.debtId,loan.id);
        assert.equal(row.principal,principal);
        assert.equal(row.fee,0);
        loan.balance -= principal;
        expected.payments.push(row);
      } else {
        assert.equal(row.amount,principal);
        loan.receipts.push(row);
      }
      assert.deepEqual(after.data,expected);
    }
    if (t.bill) {
      const personal=after.data.transactions.at(-1);
      assert(personal?.id && !personal.cardId);
      assert.deepEqual([personal.type,personal.date,personal.amount],['expense',today,t.bill.personal]);
      const old=before.data.receivables ?? [];
      const shares=after.data.receivables.slice(old.length);
      assert.equal(shares.length,Object.keys(t.bill.others).length);
      assert(shares.every(row=>row.billId===personal.id && row.date===today && !row.cardId && !row.receipts?.length));
      assert.deepEqual(Object.fromEntries(shares.map(row=>[row.borrower,row.amount])),t.bill.others);
      assert.deepEqual(after.data,{...before.data,transactions:[...before.data.transactions,personal],receivables:[...old,...shares]});
    }
    if (t.savedRecord) {
      const key = recordLists.get(write);
      const old = before.data[key] ?? [];
      const records = after.data[key];
      const added = records.filter(row=>!old.some(prev=>prev.id===row.id));
      assert.equal(added.length,1,key);
      const [record] = added;
      assert(record.id);
      assert.deepEqual(after.data,{...before.data,[key]:[...old,record]});
      for (const [field,value] of Object.entries(t.savedRecord)) assert.deepEqual(field === 'interestFree' ? record[field] ?? false : record[field],value,field);
      if (write !== 'record_debt') assert.equal(record.date,today);
    }
    if (t.dailyRoom != null) {
      const days = 1 + (Date.parse(end)-Date.parse(today))/86400000;
      const cap = Math.floor(Math.max(0,t.dailyRoom)/days);
      if (t.dailyRow) assert.equal(r.report?.rows?.find(row=>row.label===t.dailyRow)?.amount,cap,t.dailyRow);
      if (/^(Chi linh hoạt mỗi ngày|Tạm tính mỗi ngày)/u.test(r.report?.title)) assert.equal(r.report.amount,cap);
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
        [[direction,amount,date==='today'?today:date==='end'?end:date,'planned']]);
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
      assert.equal(dueDate,t.dueToday ? today : end);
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
      if (t.pendingPhoto) {
        assert.equal(added.length,1);
        assert.equal(added[0].date,today);
        assert.deepEqual(after.data,{...before.data,transactions:[...old,added[0]]});
      }
      log({id,saved:added.map(({type,amount,category,date,need,trigger})=>({type,amount,category,date,need,trigger}))});
      assert.equal(after.data.transactions.length,old.length+t.rows.length);
      if (t.rows.some(row=>row[2]) && matchesRows(added,t.rows.map(row=>row.slice(0,3))))
        scores.categorizedEntries.correct++;
      assert(matchesRows(added,t.rows),'saved transactions differ in amount, type, category path, date or labels');
    }
    remember(reply);
    if (turns.some(turn=>turn.reopen)) {
      expectedHistory.push({role:'user',content:t.q,messageId:r.messageId},{role:'assistant',content:message,...(suggestions ? {suggestions} : {}),...(suggestionTones ? {suggestionTones} : {}),...(r.report ? {report:r.report} : {})});
    }
    activeTurn.stage='history';
    if (t.reopen) {
      assert(!writes && r.conversationId && r.historySaved!==false,'missing saved chat');
      const old = token;
      token = await login();
      if (!turns[0].device) await request('auth/logout',{},'POST',old);
      assert((await request('me')).user.id===owner,'wrong owner after reopen');
      await assert.rejects(request('me',undefined,'GET',old),/me HTTP 401/);
      const latest = await request('ai/chats/latest?owner='+owner);
      assert.equal(latest.conversationId,r.conversationId);
      const saved = await request('ai/chats/'+r.conversationId+'?owner='+owner);
      assert.deepEqual(saved,latest);
      assert.deepEqual(saved.messages,expectedHistory,'chat turns or report cards changed after login');
      assert.deepEqual(await request('state'),after);
      conversationId = latest.conversationId;
      messages.length = 0; // Next turn must rely on server history.
      log({id,reopened:true,turns:saved.messages.length/2});
    }
  }
}

let passed = 0, modelTurns = 0;
let scores;
const totals = Object.create(null);
function finishCase(result) {
  mergeSkills(totals,scores);
  log({...result,skills:scores});
}
function grade(metric,correct) {
  const score = scores[metric] ??= {correct:0,total:0};
  score.total++;
  if (correct) score.correct++;
}
const failures = [], latencies = [], textTimes = [];
async function evaluate() {
  const groups = [selected.filter(independent),
    ...selected.filter(id => !independent(id)).map(id => [id])];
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
      const device = cases[group[0]][0]?.device;
      let refreshToken;
      const login = async () => {
        if (!refreshToken) {
          const session = await request('auth/login',{email,password,device},'POST',null);
          assert(session.token && (!device || session.refreshToken));
          refreshToken = session.refreshToken;
          return session.token;
        }
        const body = {refreshToken,retryKey:randomUUID()};
        const refresh = () => request('auth/refresh',body,'POST',null);
        const first = await refresh();
        token = first.token; // Keep cleanup possible even if retry fails.
        assert(token && first.refreshToken && first.refreshToken!==refreshToken,'rotation failed');
        const retry = await refresh();
        assert(retry.token===token && retry.refreshToken===first.refreshToken,'retry changed session');
        refreshToken = retry.refreshToken;
        return token;
      };
      token = await login();
      await request('auth/logout',{},'POST',registration);
      const {user} = await request('me');
      assert(user.id===owner && user.email===email);
      assert.equal((await request('state')).revision,0);
      const {provider} = await request('ai/provider');
      for (const id of group) {
        try {
          scores = Object.create(null);
          activeTurn=undefined;
          if (!ask && (journal || !independent(id))) log({id,started:true,freshAccount:!independent(id)});
          await run(id,owner,provider,login);
          if (ask) return;
          passed++;
          done.set(id,true);
          finishCase({id,pass:true});
        } catch (e) {
          if (e.code!=='ERR_ASSERTION') {
            log({id,...activeTurn,pass:false,interrupted:true,error:e.message,retryAt:e.retryAt});
            process.exitCode = 1;
            return;
          }
          failures.push(id);
          done.set(id,false);
          finishCase({id,...activeTurn,pass:false,error:e.message,...(journal ? {replay:cases[id]} : {})});
          process.exitCode = 1;
        }
      }
    } catch (e) {
      log({id:group[0],stage:'account',interrupted:true,error:e.message,retryAt:e.retryAt});
      process.exitCode = 1;
      return;
    } finally {
      if (token) {
        try {
          assert.equal((await request('account',{password},'DELETE')).deleted,true);
          log({cleanup:true});
        } catch (e) {
          log({cleanup:false,error:e.message,retryAt:e.retryAt});
          console.error('Cleanup failed:',email,e.message);
          process.exitCode = 1;
          token = undefined;
        }
      }
    }
    if (!token) return;
  }
}

try {
  await evaluate();
} finally {
  if (journal) {
    const failedIds = [...done].filter(([,pass])=>!pass).map(([id])=>id);
    log({completed:done.size,remaining:names.length-done.size,failedIds});
    if (failedIds.length) process.exitCode = 1;
  }
  latencies.sort((a,b)=>a-b);
  textTimes.sort((a,b)=>a-b);
  const percentile = (p,values=latencies) => values[Math.ceil(values.length*p)-1] ?? null;
  if (ask) log({responses:latencies.length,requested:interactive ? requested : ids.length-1,noModel,graded:false});
  else log({origin,noModel:reads,modelTurns,scores:totals,passed,failed:failures.length,failures,skipped:selected.length-passed-failures.length,
    streamed:textTimes.length,firstTextP50ms:percentile(.5,textTimes),firstTextP95ms:percentile(.95,textTimes),
    responses:latencies.length,p50ms:percentile(.5),p95ms:percentile(.95)});
}
