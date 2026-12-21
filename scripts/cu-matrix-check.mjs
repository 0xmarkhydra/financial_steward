import { matchesRows } from './cu-rows.mjs';
import { createHash } from 'node:crypto';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';

const saved = ['Công tác > Cafe','Ăn uống > Cafe'].map(category =>
  ({type:'expense',amount:50000,category,date:'2026-12-21'}));
const work = ['expense',50000,'Công tác > Cafe','2026-12-21'];
assert(matchesRows(saved,[['expense',50000,'Cafe'],work]));
assert(!matchesRows(saved,[work,work]));
assert(!matchesRows(saved,[work,['expense',50000,'Cafe','2026-12-20']]));
assert(!matchesRows(saved,[work,['expense',50000,'Du lịch > Cafe']]));

const labeled = [{...saved[0],need:'essential'}];
assert(matchesRows(labeled,[[...work,{need:'essential'}]]));
assert(!matchesRows(labeled,[[...work,{need:'flexible'}]]));
assert(!matchesRows(labeled,[[...work,{need:'essential',trigger:'promotion'}]]));

const source = fileURLToPath(new URL('cu-matrix.mjs',import.meta.url));
const cases = JSON.parse(execFileSync(process.execPath,[source,'2304','1152'],{maxBuffer:2**22}));
assert.equal(Object.keys(cases).length,1152);
for (const [id,[turn]] of Object.entries(cases)) {
  const [cash,living,bill,due,salary] = id.split('-').slice(1).map(Number);
  let balance = cash, buffer = 0;
  const months = [];
  for (let m=1; m<=3; m++) {
    if (m>1) balance += salary;
    if (m===due) balance -= bill;
    balance -= living;
    buffer = Math.max(buffer,-balance);
    months.push(balance);
  }
  const pattern = new RegExp(turn.match[0],'iu');
  const answer = ([a,b,c],extra)=>'T1: '+a+'; T2: '+b+'; T3: '+c+'; Bù: '+extra;
  assert.match(answer(months,buffer),pattern,id);
  assert.doesNotMatch(answer(months,buffer+1),pattern,id);
  if (months[0]!==months[1])
    assert.doesNotMatch(answer([months[1],months[0],months[2]],buffer),pattern,id);
  if (buffer>0 && balance>=0) assert.doesNotMatch(answer(months,0),pattern,id);
}

const strict = JSON.parse(execFileSync(process.execPath,[source,'3456','2304'],{maxBuffer:2**22}));
assert.equal(Object.keys(strict).length,2304);
for (const [id,[turn]] of Object.entries(strict)) {
  const [group,...fields] = id.split('-');
  const [a,b,c,fee] = fields.map(Number);
  let answer;
  if (group==='loanfee') {
    const cost = fee+b*c;
    const payout = a*1000-fee;
    answer = 'Nhận: '+payout+'; Trả: '+(payout+cost)+'; Phí và lãi: '+cost;
  } else if (group==='exactcash') {
    const required = b+c;
    answer = a>=required ? 'Chi: '+(a-required)+'; Thiếu: 0' : 'Chi: 0; Thiếu: '+(required-a);
  } else if (group==='exactrate') {
    const annualVND = a*10000*c;
    answer = 'Lãi nghìn đồng: '+Math.floor((annualVND*Math.max(1,b)+6000)/12000);
  } else {
    const label = {exactvi:'Số tháng',exacten:'Months',exactzh:'月数',exactru:'Месяцев'}[group];
    let months = 0;
    while (b+months*c<a) months++;
    answer = label+': '+months;
  }
  const pattern = new RegExp(turn.match[0],'iu');
  assert.match('**'+answer+'**',pattern,id);
  for (const m of answer.matchAll(/\d+/g)) {
    const wrong = answer.slice(0,m.index)+(Number(m[0])+1)+answer.slice(m.index+m[0].length);
    assert.doesNotMatch(answer+'\n'+wrong,pattern,id);
  }
}

const decisions = JSON.parse(execFileSync(process.execPath,[source,'5760','2304'],{maxBuffer:2**22}));
assert.equal(Object.keys(decisions).length,2304);
const choices = new Set();
let hiddenGap = 0;
for (const [id,[turn]] of Object.entries(decisions)) {
  const [group,...fields] = id.split('-');
  const pattern = new RegExp(turn.match[0],'iu');
  if (group==='choice') {
    const [price,months,cash,free,fee,reserve] = fields.map(Number);
    const installment = price/months;
    let total = price*fee/100;
    let possible = cash-total>=reserve;
    for (let i=0;i<months;i++) {
      total += installment;
      if (free<installment) possible = false;
    }
    const options = [];
    if (cash-price>=reserve) options.push(['Thẳng',price]);
    if (possible) options.push(['Góp',total]);
    const best = options.sort((a,b)=>a[1]-b[1])[0]?.[0] ?? 'Hoãn';
    choices.add(best);
    for (const name of ['Thẳng','Góp','Hoãn'])
      assert.equal(pattern.test(`Chọn: ${name}; Mỗi kỳ góp: ${installment}; Tổng nếu góp: ${total}`),name===best,id);
  } else {
    assert.equal(group,'payday');
    const [cash,rent,salary,payday,bill,reserve] = fields.map(Number);
    let balance = cash, gap = Math.max(0,reserve-cash);
    for (let day=1;day<=31;day++) {
      if (day===5) balance -= rent;
      if (day===15) balance -= bill;
      if (day===payday) balance += salary;
      gap = Math.max(gap,reserve-balance);
    }
    if (balance>=reserve && gap>0) hiddenGap++;
    assert.match(`Bù: ${gap}; Cuối tháng chưa bù: ${balance}`,pattern,id);
    assert.doesNotMatch(`Bù: ${gap+1}; Cuối tháng chưa bù: ${balance}`,pattern,id);
  }
}
assert.equal(choices.size,3);
assert(hiddenGap>0);
console.log({hiddenGap});

const mixed = JSON.parse(execFileSync(process.execPath,[source,'--mixed','0','6912'],{maxBuffer:2**24}));
const ids = Object.keys(mixed);
assert.equal(ids.length,6912);
for (let i=0;i<48;i+=16)
  assert.equal(new Set(ids.slice(i,i+16).map(id=>id.split('-')[0])).size,16);
const sample = ids.slice(0,48);
for (const name of ['Thẳng','Góp','Hoãn'])
  assert(sample.some(id=>id.startsWith('choice-') && mixed[id][0].match[0].includes(name)));
assert(sample.some(id=>id.startsWith('loanfee-') && id.split('-')[3]==='0'));
assert(sample.some(id=>{
  if (!id.startsWith('payday-')) return false;
  const [cash,rent,salary,day,bill,reserve] = id.split('-').slice(1).map(Number);
  return cash+salary-rent-bill>=reserve && cash-(day>5?rent:0)-(day>15?bill:0)<reserve;
}));
assert.deepEqual(Object.keys(JSON.parse(execFileSync(process.execPath,[source,'--mixed','16','32']))),sample.slice(16));

const dialogs = JSON.parse(execFileSync(process.execPath,[source,'--dialogs','0','3456'],{maxBuffer:2**24}));
assert.equal(Object.keys(dialogs).length,3456);
for (const turns of [...Object.values(mixed),...Object.values(dialogs)]) {
  for (const turn of turns) assert.match(turn.conclusion,new RegExp(turn.match[0],'iu'),turn.q);
}
const reopened = JSON.parse(execFileSync(process.execPath,[source,'--reopen','0','4']));
for (const [id,turns] of Object.entries(reopened)) {
  assert.deepEqual(turns.map(t=>Boolean(t.reopen)),[false,true,true,false]);
  assert.deepEqual(turns.map(({reopen,...rest})=>rest),dialogs[id]);
}
const labels={dialogvi:'Còn',dialogen:'Net',dialogzh:'结余',dialogru:'Итог'};
for (const [id,turns] of Object.entries(dialogs)) {
  const [lang,...values]=id.split('-');
  const [income,rent,living,debt,saving]=values.map(Number);
  assert.equal(turns.length,4);
  assert(turns[0].fresh && turns.every(t=>t.noWrite));
  for (const [i,t] of turns.entries()) {
    const outflows=[rent,i===0?living:living-2,debt,saving,i===2?rent+1:0];
    const net=outflows.reduce((left,expense)=>left-expense,income);
    const line=n=>labels[lang]+': '+n;
    const pattern=new RegExp(t.match[0],'iu');
    assert.match('**'+line(net)+'**',pattern,id);
    assert.doesNotMatch(line(net)+'\n'+line(net===0?1:-net),pattern,id);
    assert.doesNotMatch(line(net*10+1),pattern,id);
  }
}

const clarification=JSON.parse(execFileSync(process.execPath,[source,'--clarify','0','1440'],{maxBuffer:2**24}));
assert.equal(Object.keys(clarification).length,1440);
assert.equal(new Set(Object.keys(clarification).slice(0,8).map(id=>id.split('-')[0])).size,8);
for(const [id,turns] of Object.entries(clarification)){
  const [topic,...numbers]=id.split('-');
  const original=dialogs[['dialog'+topic.slice(-2),...numbers].join('-')];
  assert.equal(turns.length,5);
  assert(turns.every(t=>t.requireModel && t.noWrite));
  assert(turns[0].fresh && turns[0].askFor && turns[0].dontAsk);
  assert.deepEqual(turns.map(t=>!!t.reopen),[true,true,true,true,false]);
  assert.deepEqual(turns.slice(1).map(t=>t.match),original.map(t=>t.match));
}

// Independently minimize sum of squared contributions under all three caps.
// Descending enumeration breaks equal-cost ties in favor of earlier months.
const fund=JSON.parse(execFileSync(process.execPath,[source,'--fund','0','1728'],{maxBuffer:2**24}));
assert.equal(Object.keys(fund).length,1728);
let short=0, changed=0;
for(const [id,turns] of Object.entries(fund)){
  const [goal,income,cost,fee,due]=id.split('-').slice(1).map(Number);
  assert.equal(turns.length,3);
  assert(turns[0].fresh && turns.every(t=>t.noWrite && t.requireModel));
  assert.deepEqual(turns.map(t=>!!t.reopen),[true,true,false]);
  for(const [i,t] of turns.entries()){
    const caps=Array(3).fill(income-cost-2);
    caps[i===0?due-1:due%3]-=fee;
    if(i===2) caps[0]+=5;
    const total=Math.min(goal-5,caps.reduce((a,b)=>a+b));
    const gap=goal-5-total;
    if(gap>0) short++;
    let best=Infinity, expected;
    for(let a=caps[0];a>=0;a--) for(let b=caps[1];b>=0;b--){
      const c=total-a-b;
      if(c<0 || c>caps[2]) continue;
      const score=a*a+b*b+c*c;
      if(score<best){best=score;expected=[a,b,c];}
    }
    const [a,b,c]=expected;
    const line=(x,y,z,g)=>`M1: ${x}; M2: ${y}; M3: ${z}; Gap: ${g}`;
    const pattern=new RegExp(t.match[0],'iu');
    assert.equal(t.conclusion,line(a,b,c,gap),id);
    assert.match(t.conclusion,pattern,id);
    assert.doesNotMatch(line(a,b,c,gap+1),pattern,id);
    if(a!==b) assert.doesNotMatch(line(b,a,c,gap),pattern,id);
    if(i && turns[i-1].conclusion!==t.conclusion){
      changed++;
      assert.doesNotMatch(turns[i-1].conclusion,pattern,id);
    }
  }
}
assert(short>0 && short<5184 && changed>0);
console.log({fundTurns:5184,short,changed});

// A completed journal must not open a new account, even after waiting.
const dir = mkdtempSync(join(tmpdir(),'cu-resume-'));
try {
  const path = join(dir,'journal.jsonl');
  const origin = 'http://127.0.0.1:1';
  const sample = {test:[{q:'2+2?',match:['4']}]};
  const suite = createHash('sha256').update(JSON.stringify({origin,cases:sample})).digest('hex');
  const retryAt = new Date(Date.now()+2000).toISOString();
  const events = [{origin,suite,total:1},{id:'test',pass:true},{interrupted:true,retryAt},{cleanup:true}];
  writeFileSync(path,events.map(e=>JSON.stringify(e)).join('\n')+'\n');
  const cli = name=>fileURLToPath(new URL(name,import.meta.url));
  const report = ()=>JSON.parse(execFileSync(process.execPath,[cli('cu-report.mjs'),path]));
  assert.equal(report().waitingUntil,retryAt);
  execFileSync(process.execPath,[cli('cu-chat.mjs'),origin,'--stdin','--resume',path,'1','--wait'],
    {input:JSON.stringify(sample),timeout:10000});
  assert(Date.now()>=Date.parse(retryAt));
  const result = report();
  assert.equal(result.waitingUntil,null);
  assert.equal(result.remaining,0);
  assert.equal(result.cleaned,1);
  const [id,turns]=Object.entries(dialogs)[0];
  const attempt=[{id,started:true},{id,expected:turns[0],message:'partial'}];
  const log=[{origin,suite:'dialogs',total:1},...attempt,{id,started:true},
    ...turns.slice(0,3).map(expected=>({id,expected,message:'response'})),
    {id,turn:3,pass:false,error:'wrong sign'}];
  writeFileSync(path,log.map(e=>JSON.stringify(e)).join('\n')+'\n');
  const replay=JSON.parse(execFileSync(process.execPath,[cli('cu-report.mjs'),path,'--failed']));
  assert.deepEqual(replay,{[id]:turns.slice(0,3)});
  assert.equal(report().failures[0].history.length,2);
  const compare = ()=>JSON.parse(execFileSync(process.execPath,[cli('cu-report.mjs'),path,'--compare',path+'.old']));
  writeFileSync(path+'.old',readFileSync(path));
  writeFileSync(path,[log[0],{id,pass:true}].map(e=>JSON.stringify(e)).join('\n')+'\n');
  assert.deepEqual(compare(),{compared:1,uncompared:0,passedBefore:0,passedNow:1,regressions:[],fixes:[id],changedRoutes:[]});
  assert.throws(()=>execFileSync(process.execPath,[cli('cu-report.mjs'),path+'.old','--compare',path]),
    e=>e.status===1 && JSON.parse(e.stdout).regressions[0]===id);
  const session = [
    {id:'plan',expected:{q:'Budget?'},message:'Income?',ms:800,tools:['analyze_spending_behavior']},
    {id:'plan',expected:{q:'12 million'},message:'Missing',ms:100},
    {id:'plan',pass:false,error:'wrong amount',skills:{requiredQuestion:{correct:1,total:2}}}, {cleanup:true},
    {origin,noModel:true,passed:0,failed:1,skipped:0}
  ];
  writeFileSync(path,session.map(e=>JSON.stringify(e)).join('\n')+'\n');
  const graded = report();
  assert.equal(graded.responses,2);
  assert.deepEqual(graded.skills.requiredQuestion,{correct:1,total:2});
  assert.equal(graded.byGroup[0].p95ms,800);
  assert.equal(graded.failures[0].history[0].answer,'Income?');
  assert.equal(graded.failures[0].question,'12 million');
  const memorySuite = createHash('sha256').update(JSON.stringify({origin,cases:reopened},
    (key,value)=>key==='conclusion'?undefined:value)).digest('hex');
  writeFileSync(path,[{origin,suite:memorySuite,total:4},...Object.keys(reopened).map(id=>({id,pass:true}))]
    .map(e=>JSON.stringify(e)).join('\n')+'\n');
  execFileSync(process.execPath,[cli('cu-chat.mjs'),origin,'--stdin','--resume',path,'4'],
    {input:JSON.stringify(reopened),timeout:10000});
  const resumed = [{id,started:true},{id,expected:turns[0]}, {id,expected:turns[1]},
    {id,reopened:true,turns:2}, {id,expected:turns[2]}, {id,reopened:true,turns:3},
    {id,expected:turns[3]}, {id,pass:false,turn:4,stage:'answer'}];
  writeFileSync(path,[log[0],...resumed].map(e=>JSON.stringify(e)).join('\n')+'\n');
  assert.deepEqual(report().afterReopen,{passed:1,failed:1});
  const interrupted = [{id,started:true},{id,expected:turns[0],modelUsed:true,ms:70},
    {id,pass:false,interrupted:true,turn:2,stage:'chat',error:'ai/chat HTTP 429',retryAt},{cleanup:true}];
  writeFileSync(path,[log[0],...interrupted,...resumed].map(e=>JSON.stringify(e)).join('\n')+'\n');
  const recovered=report();
  assert.equal(recovered.interrupted[0].responses,1);
  assert.equal(recovered.interrupted[0].retryAt,retryAt);
  assert.equal(recovered.responses,4);
  assert.equal(recovered.received.model,1);
  assert.equal(recovered.routes.model,0);
  assert.equal(recovered.completed,1);
  assert.equal(recovered.failures[0].history.length,3);
  assert.equal(recovered.scores.model.passRate,null);
  assert.equal(recovered.scores.unknown.failed,1);
  const routesLog=(first)=>[{origin,suite:'routing',total:6},
    ...[[first,true],[true],[true,false],[false],[true,undefined]].flatMap((flags,i)=>[
      ...flags.map(modelUsed=>({id:'case'+i,expected:{q:'test'},modelUsed})),
      {id:'case'+i,pass:i!==1}
    ]),{id:'setup',pass:false,stage:'setup',turn:1}].map(e=>JSON.stringify(e)).join('\n')+'\n';
  writeFileSync(path+'.old',routesLog(false));
  writeFileSync(path,routesLog(true));
  assert.deepEqual(report().scores,{
    model:{passed:1,failed:1,passRate:0.5},direct:{passed:1,failed:0,passRate:1},
    mixed:{passed:1,failed:0,passRate:1},unknown:{passed:1,failed:1,passRate:0.5}
  });
  assert.deepEqual(compare().changedRoutes,[{id:'case0',before:['direct','model'],now:['model','model']}]);
  // Simulate account throttling before chat, without a network request.
  const mock=join(dir,'throttle.mjs');
  writeFileSync(mock,`globalThis.fetch=async url=>{
    if(url.endsWith('/auth/register')) return Response.json({token:'fake'});
    if(url.endsWith('/account')) return Response.json({deleted:true});
    return new Response(null,{status:429,headers:{'Retry-After':'60'}});
  };`);
  const throttled=path+'.account';
  assert.throws(()=>execFileSync(process.execPath,['--import',mock,cli('cu-chat.mjs'),origin,'--stdin','--resume',throttled,'1'],
    {input:JSON.stringify(Object.fromEntries(Object.entries(clarification).slice(0,1)))}),e=>e.status===1);
  const blocked=JSON.parse(execFileSync(process.execPath,[cli('cu-report.mjs'),throttled]));
  assert.equal(blocked.interrupted[0].stage,'account');
  assert.equal(blocked.remaining,1);
  assert.equal(blocked.failed,0);
  assert.equal(blocked.cleaned,1);
  assert(Date.parse(blocked.waitingUntil)>Date.now());
  assert.equal(blocked.interruptionCounts.rateLimit,1);
  // Mismatched streams must retain both texts and replay the entire scenario.
  writeFileSync(mock,`let email;
    globalThis.fetch=async (url,opts)=>{
      const path=new URL(url).pathname.slice('/api/v1/'.length);
      if(path==='auth/register') email=JSON.parse(opts.body).email;
      if(path==='ai/chat') return new Response(JSON.stringify({delta:'wrong'})+'\\n'+
        JSON.stringify({modelUsed:true,proposal:{message:'final'}}));
      if(path==='account') return Response.json({deleted:true});
      return Response.json({token:'fake',revision:0,user:{id:'test',email}});
    };`);
  const broken=path+'.stream';
  const full=Object.fromEntries(Object.entries(clarification).slice(0,1));
  assert.throws(()=>execFileSync(process.execPath,['--import',mock,cli('cu-chat.mjs'),origin,'--stdin','--resume',broken,'1'],
    {input:JSON.stringify(full)}),e=>e.status===1);
  const mismatch=JSON.parse(execFileSync(process.execPath,[cli('cu-report.mjs'),broken]));
  assert.equal(mismatch.received.model,1);
  assert.equal(mismatch.failureCounts.stream,1);
  assert.equal(mismatch.failures[0].answer,'final');
  assert.equal(mismatch.failures[0].streamedText,'wrong');
  assert.deepEqual(JSON.parse(execFileSync(process.execPath,[cli('cu-report.mjs'),broken,'--failed'])),full);
  // Malformed suggestions count as failed attempts; silence isn't a successful clarification.
  writeFileSync(mock,`let email;
    globalThis.fetch=async (url,opts)=>{
      if(url.endsWith('/auth/register')) email=JSON.parse(opts.body).email;
      if(url.endsWith('/ai/chat')) {
        const q=JSON.parse(opts.body).messages[0].content;
        const proposal={message:q==='empty'?'':q==='delimiter'?'ok␞':'ok',suggestions:['budget','loan']};
        if(q==='tone') proposal.suggestionTones={loan:'unknown'};
        return Response.json({proposal,suggestionsGenerated:true,modelUsed:q==='empty'?'true':true});
      }
      if(url.endsWith('/account')) return Response.json({deleted:true});
      return Response.json({token:'fake',revision:0,user:{id:'test',email}});
    };`);
  const badReplies=Object.fromEntries(['empty','tone','delimiter'].map(q=>[q,[{
    q,noWrite:true,match:['ok'],dontAsk:'income',suggestionTopic:'loan'
  }]]));
  assert.throws(()=>execFileSync(process.execPath,['--import',mock,cli('cu-chat.mjs'),origin,'--stdin'],
    {input:JSON.stringify(badReplies)}),e=>{
      const summary=JSON.parse(e.stdout.toString().trim().split('\n').at(-1));
      assert.equal(summary.failed,3);
      assert.equal(summary.modelTurns,2); // Only a verified boolean counts as a model call.
      assert.deepEqual(summary.scores.suggestions,{correct:0,total:3});
      assert.deepEqual(summary.scores.avoidedRedundantQuestion,{correct:2,total:3});
      return e.status===1;
    });
  const scenarios = [
    ['sign','Còn: -2','Còn: 2'],
    ['value','Còn: -2','Còn: -3'],
    ['choice','Chọn: Góp; Mỗi kỳ góp: 2000','Chọn: Hoãn; Mỗi kỳ góp: 2000'],
    ['format','Còn: -2','__Còn: −2__'],
    ['unparsed','Còn: -2','Cần bù thêm hai triệu'],
    ['tools','Còn: -2','Còn: -2']
  ];
  const eventsByStage=scenarios.flatMap(([id,conclusion,message])=>[
    {id,expected:{q:'Test',conclusion},message,modelUsed:id==='tools'?false:id==='format'?undefined:true},
    {id,pass:false,stage:id==='tools'?'tools':'answer'}
  ]);
  const summary={origin,noModel:false,passed:0,failed:scenarios.length,skipped:0};
  writeFileSync(path,[...eventsByStage,summary].map(e=>JSON.stringify(e)).join('\n')+'\n');
  const diagnostics=report();
  assert.deepEqual(diagnostics.failures.map(f=>f.reason),scenarios.map(([reason])=>reason));
  assert.equal(diagnostics.failureCounts.sign,1);
  assert.equal(diagnostics.passed,0);
  assert.deepEqual(diagnostics.routes,{model:4,direct:1,unknown:1});
  assert.equal(diagnostics.failures.find(f=>f.id==='tools').modelUsed,false);
} finally {
  rmSync(dir,{recursive:true});
}
