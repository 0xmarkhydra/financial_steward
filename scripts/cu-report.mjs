// Inspect cu-chat JSONL without calling AI or changing the journal.
import { readFileSync } from 'node:fs';
import assert from 'node:assert/strict';

const [path, mode] = process.argv.slice(2);
assert(path && (!mode || mode==='--failed'), 'cu-report.mjs FILE [--failed]');
const lines = readFileSync(path,'utf8').split('\n');
assert.equal(lines.pop(),'','Incomplete log line; retry after the write finishes');
const [header,...events] = lines.map(line=>JSON.parse(line));
assert(header.suite && Number.isSafeInteger(header.total),'Expected a --resume journal');
const replies = new Map(), results = new Map();
let interruptions = 0, retryAt = 0, cleaned = 0, cleanupFailures = 0;
for (const row of events) {
  if (row.expected) replies.set(row.id,row);
  if (row.cleanup===true) cleaned++;
  if (row.cleanup===false) cleanupFailures++;
  if (row.interrupted) {
    interruptions++;
    if (Date.parse(row.retryAt)>retryAt) retryAt = Date.parse(row.retryAt);
  }
  else if (typeof row.pass==='boolean') {
    assert(!results.has(row.id),'Duplicate score: '+row.id);
    results.set(row.id,row);
  }
}
let isolated = 0;
const groups = Object.create(null), failures = [], retry = Object.create(null);
for (const [id,result] of results) {
  const reply = replies.get(id);
  if (reply?.isolated===true) isolated++;
  const group = id.split('-')[0];
  const stats = groups[group] ??= {passed:0,failed:0,times:[],first:[]};
  if (reply?.ms != null) stats.times.push(reply.ms);
  if (reply?.firstTextMs != null) stats.first.push(reply.firstTextMs);
  if (result.pass) stats.passed++;
  else {
    stats.failed++;
    failures.push({id,question:reply?.expected.q,answer:reply?.message,error:result.error});
    if (reply) retry[id] = [reply.expected];
  }
}
if (mode==='--failed') {
  assert(failures.length && failures.length===Object.keys(retry).length,'No failures or incomplete replay data');
  console.log(JSON.stringify(retry));
} else {
  const p95 = values=>values.sort((a,b)=>a-b)[Math.ceil(values.length*.95)-1] ?? null;
  const byGroup = Object.entries(groups).map(([group,{passed,failed,times,first}])=>
    ({group,passed,failed,p95ms:p95(times),streamed:first.length,firstTextP95ms:p95(first)}));
  console.log(JSON.stringify({origin:header.origin,total:header.total,completed:results.size,isolated,
    remaining:header.total-results.size,passed:results.size-failures.length,failed:failures.length,interruptions,cleaned,cleanupFailures,
    waitingUntil:retryAt>Date.now()?new Date(retryAt).toISOString():null,byGroup,failures},null,2));
}
