// Inspect cu-chat JSONL without calling AI or changing the journal.
import { mergeSkills } from './cu-rows.mjs';
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';

const [path, mode, baseline] = process.argv.slice(2);
assert(path && (baseline ? mode==='--compare' : !mode || mode==='--failed'), 'cu-report.mjs FILE [--failed | --compare BASELINE]');
const route = turn=>turn.modelUsed===true?'model':turn.modelUsed===false?'direct':'unknown';
function readRun(path) {
  const lines = readFileSync(path,'utf8').split('\n');
  assert.equal(lines.pop(),'','Incomplete log line; retry after the write finishes');
  const events = lines.map(line=>JSON.parse(line));
  const journal = Boolean(events[0]?.suite);
  const summary = events.at(-1);
  const header = journal ? events.shift() : {origin:summary?.origin,noModel:summary?.noModel,
    total:summary?.passed+summary?.failed+summary?.skipped};
  assert(Number.isSafeInteger(header.total),'Expected a --resume journal or a completed graded run');
  assert(journal || !mode,'Use the original scenario IDs to replay multi-turn runs');
  const replies = new Map(), results = new Map();
  const interrupted = [];
  const interruptionCounts = Object.create(null);
  const received = {model:0,direct:0,unknown:0};
  const fresh = new Set(), reopened = new Map();
  let interruptions = 0, retryAt = 0, cleaned = 0, cleanupFailures = 0;
  for (const row of events) {
    if (row.started) {
      replies.delete(row.id);
      reopened.delete(row.id);
      if (row.freshAccount) fresh.add(row.id);
    }
    if (row.reopened) {
      if (!reopened.has(row.id)) reopened.set(row.id,new Set());
      reopened.get(row.id).add(row.turns);
    }
    if (row.expected) {
      received[route(row)]++;
      if (!replies.has(row.id)) replies.set(row.id,[]);
      replies.get(row.id).push(row);
    }
    if (row.cleanup===true) cleaned++;
    if (row.cleanup===false) cleanupFailures++;
    if ((row.interrupted || row.cleanup===false) && Date.parse(row.retryAt)>retryAt) retryAt = Date.parse(row.retryAt);
    if (row.interrupted) {
      interruptions++;
      const reason = / HTTP 429$/.test(row.error) ? 'rateLimit'
        : row.stage==='account' || /^auth\//.test(row.error) ? 'account'
        : /HTTP 5\d\d$/.test(row.error) ? 'server'
        : /fetch failed|timed out|timeout|aborted/i.test(row.error) ? 'network'
        : 'other';
      interruptionCounts[reason]=(interruptionCounts[reason] ?? 0)+1;
      interrupted.push({id:row.id,reason,stage:row.stage,turn:row.turn,question:row.question,error:row.error,
        retryAt:row.retryAt,responses:replies.get(row.id)?.length ?? 0});
      replies.delete(row.id);
    }
    else if (typeof row.pass==='boolean') {
      assert(!results.has(row.id),'Duplicate score: '+row.id);
      results.set(row.id,row);
    }
  }
  return {header,results,replies,fresh,reopened,received,interruptions,interrupted,interruptionCounts,cleaned,cleanupFailures,retryAt};
}
const {header,results,replies,fresh,reopened,received,interruptions,interrupted,interruptionCounts,cleaned,cleanupFailures,retryAt}=readRun(path);
// Diagnostic only. The strict grader remains authoritative.
function diagnose(result, reply) {
  const expected=reply?.expected.conclusion;
  if (result.stage!=='answer' || !expected) return result.stage ?? 'unknown';
  const clean=s=>s.normalize('NFC').toLowerCase().replaceAll('−','-').replaceAll('：',':')
    .replace(/[*_`]/g,'').replace(/\s+/gu,'').replace(/[.!。]+$/u,'');
  const line=clean((reply.message ?? '').trim().split('\n').at(-1));
  const want=clean(expected);
  if (line.replaceAll(':+',':')===want.replaceAll(':+',':')) return 'format';
  const shape=s=>s.replace(/:[+-]?\d+/g,':#');
  if (shape(line)===shape(want)) {
    return line.replace(/:[+-]/g,':')===want.replace(/:[+-]/g,':') ? 'sign' : 'value';
  }
  if (want.startsWith('chọn:') && shape(line).replace(/^chọn:(thẳng|góp|hoãn);/,'')===
      shape(want).replace(/^chọn:(thẳng|góp|hoãn);/,'')) return 'choice';
  return 'unparsed';
}
const failureCounts=Object.create(null);
let isolated = 0;
const routes = {model:0,direct:0,unknown:0};
// A conversation is the grading unit. Missing evidence must not inflate model scores.
function pathFor(turns,result) {
  const paths=new Set(turns.map(route));
  if (!turns.length || paths.has('unknown') || result.turn>turns.length) return 'unknown';
  return paths.size===2 ? 'mixed' : route(turns[0]);
}
const scores=Object.fromEntries(['model','direct','mixed','unknown'].map(k=>[k,{passed:0,failed:0}]));
const afterReopen = {passed:0,failed:0};
const groups = Object.create(null), failures = [], retry = Object.create(null);
for (const [id,result] of results) {
  const turns = replies.get(id) ?? [];
  const path=pathFor(turns,result);
  scores[path][result.pass?'passed':'failed']++;
  const reply = result.turn ? turns[result.turn-1] : turns.at(-1);
  if (reply?.isolated===true) isolated++;
  const group = id.split('-')[0];
  const stats = groups[group] ??= {passed:0,failed:0,times:[],first:[]};
  for (const turn of turns) {
    routes[route(turn)]++;
    if (turn.ms != null) stats.times.push(turn.ms);
    if (turn.firstTextMs != null) stats.first.push(turn.firstTextMs);
  }
  for (const n of reopened.get(id) ?? []) {
    if (!result.pass && result.turn===n+1) afterReopen.failed++;
    else if (turns.length>n && (result.pass || result.turn>n+1)) afterReopen.passed++;
  }
  if (result.pass) stats.passed++;
  else {
    stats.failed++;
    const reason=diagnose(result,reply);
    failureCounts[reason]=(failureCounts[reason] ?? 0)+1;
    failures.push({id,path,reason,modelUsed:reply?.modelUsed,askFor:reply?.expected.askFor,dontAsk:reply?.expected.dontAsk,expectedConclusion:reply?.expected.conclusion,expectedTools:reply?.expected.tools,expectedReport:reply?.expected.report,actualReport:reply?.report,turn:result.turn,history:turns.slice(0,reply ? -1 : turns.length).map(t=>({question:t.expected.q,answer:t.message,tools:t.tools})),question:result.question ?? reply?.expected.q,answer:reply?.message,streamedText:reply?.streamedText,tools:reply?.tools,error:result.error});
    if (result.replay) retry[id] = result.replay;
    else if (reply) retry[id] = turns.map(t=>t.expected);
  }
}
if (mode==='--compare') {
  const old=readRun(baseline);
  assert(old.header.suite===header.suite && old.header.total===header.total,'Different evaluation suites');
  const regressions=[], fixes=[], changedRoutes=[];
  let compared=0, passedBefore=0, passedNow=0;
  for (const [id,row] of results) {
    const previous=old.results.get(id);
    if (!previous) continue;
    const before=(old.replies.get(id) ?? []).map(route);
    const now=(replies.get(id) ?? []).map(route);
    if(before.some((r,i)=>i<now.length && r!==now[i])) changedRoutes.push({id,before,now});
    compared++;
    passedBefore+=Number(previous.pass);
    passedNow+=Number(row.pass);
    if (previous.pass!==row.pass) (row.pass ? fixes : regressions).push(id);
  }
  assert(compared,'No completed cases in common');
  console.log(JSON.stringify({compared,uncompared:header.total-compared,passedBefore,passedNow,regressions,fixes,changedRoutes}));
  if (regressions.length) process.exitCode=1;
} else if (mode==='--failed') {
  assert(failures.length && failures.length===Object.keys(retry).length,'No failures or incomplete replay data');
  console.log(JSON.stringify(retry));
} else {
  const p95 = values=>values.sort((a,b)=>a-b)[Math.ceil(values.length*.95)-1] ?? null;
  for(const score of Object.values(scores)){
    const n=score.passed+score.failed;
    score.passRate=n ? score.passed/n : null;
  }
  const skills = Object.create(null);
  for (const row of results.values()) mergeSkills(skills,row.skills);
  const byGroup = Object.entries(groups).map(([group,{passed,failed,times,first}])=>
    ({group,passed,failed,responses:times.length,p95ms:p95(times),streamed:first.length,firstTextP95ms:p95(first)}));
  console.log(JSON.stringify({origin:header.origin,noModel:header.noModel,responses:routes.model+routes.direct+routes.unknown,total:header.total,completed:results.size,isolated,routes,scores,skills,received,afterReopen,freshAccounts:[...results.keys()].filter(id=>fresh.has(id)).length,
    remaining:header.total-results.size,passed:results.size-failures.length,failed:failures.length,interruptions,interrupted,interruptionCounts,cleaned,cleanupFailures,
    waitingUntil:retryAt>Date.now()?new Date(retryAt).toISOString():null,byGroup,failureCounts,failures},null,2));
}
