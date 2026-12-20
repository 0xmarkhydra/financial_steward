import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';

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
