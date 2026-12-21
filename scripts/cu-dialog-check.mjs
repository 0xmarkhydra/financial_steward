// Drive a real session one reply at a time. No model calls or personal data.
import assert from 'node:assert/strict';
import {spawn,execFileSync} from 'node:child_process';
import {once} from 'node:events';
import {createInterface} from 'node:readline';
import {fileURLToPath} from 'node:url';

const api = process.argv[2];
assert(api, 'cu-dialog-check.mjs API_URL');
const child = spawn(process.execPath, [fileURLToPath(new URL('cu-chat.mjs', import.meta.url)),
  api,'--interactive','--no-model'], {stdio:['pipe','pipe','inherit']});
const closed = once(child,'close');
const lines = createInterface({input:child.stdout});
const months = new Set();
let tools=0, turns=0, cleaned=false, inspected=false, reopened=false;
try {
  for await (const line of lines) {
    const event = JSON.parse(line);
    if (event.ready) {
      assert(event.noModel);
      child.stdin.write(JSON.stringify({q:'Phân tích tệp',document:'Mã OTP của tôi là 123456'})+'\n');
    } else if (event.book) {
      assert.equal(event.revision,0);
      assert.equal(event.book.transactions.length,0);
      inspected=true;
    } else if (event.reopened) {
      assert(inspected);
      assert.equal(event.storedMessages,8);
      reopened=true;
    } else if (event.toolEvent) {
      assert.equal(event.toolEvent,'analyze_spending_behavior');
      tools++;
    } else if (event.id==='dialog') {
      if (event.turn===1) {
        assert.equal(event.historySaved,false);
        assert.match(event.message,/chưa gửi/);
        assert(!line.includes('123456'));
        child.stdin.write('Thu nhập thất thường, nên lập ngân sách thế nào?\n');
        continue;
      }
      assert(event.historySaved);
      assert.equal(event.turn,++turns+1);
      assert.equal(event.revisionBefore,0);
      assert.equal(event.revisionAfter,0);
      assert.equal(event.tool,null);
      const month = event.message.match(/Tháng (\d{2}\/\d{4}) chưa có khoản thu/);
      if (month) {
        assert(!months.has(month[1]) && months.size<3);
        months.add(month[1]);
        child.stdin.write(JSON.stringify({q:[8,12,10][months.size-1]+' triệu'})+'\n');
      } else if (turns===4) {
        assert.match(event.message,/sinh hoạt thiết yếu/);
        child.stdin.write('/book\n/reopen\n5 triệu\n');
      } else if (turns===5) {
        assert(reopened);
        const left = event.report.rows.find(r=>r.label==='Còn trước các khoản khác').amount;
        assert.equal(left,3000000);
        child.stdin.write('Nếu để dành thêm '+(left/1e6+1)+' triệu thì sao?\n');
      } else {
        assert.equal(turns,6);
        assert.equal(event.report.rows.find(r=>r.label==='Thiếu theo kế hoạch').amount,1000000);
        child.stdin.end('/exit\n');
      }
    } else if (event.cleanup) cleaned=true;
  }
} finally {
  if (!child.stdin.writableEnded) child.stdin.end();
  await closed;
}
assert.equal(child.exitCode,0);
assert.deepEqual([turns,tools,months.size,cleaned],[6,6,3,true]);
console.log({turns,tools,cleaned});

// No fresh flag: a real photo write in one scenario must not affect the next.
const spending = {q:'Hôm nay tôi đã chi bao nhiêu tiền rồi?',tools:['query_spending'],noWrite:true};
const trial = {tools:['analyze_spending_behavior'],noWrite:true,match:['chưa có khoản thu']};
const input = JSON.stringify({
  historyReads:[
    {...trial,fresh:true,q:'Thu nhập thất thường, nên lập ngân sách thế nào?'},
    {...trial,q:'8 triệu',reopen:true},
    {...trial,q:'12 triệu',reopen:true},
    {...trial,q:'10 triệu',match:['sinh hoạt thiết yếu']}
  ],
  firstReads:[{...spending,photos:[[70000,'Ăn sáng']],report:{type:'spending',amount:70000}}],
  secondReads:[{...spending,report:{type:'spending_limit',amount:0}}]
});
const output = execFileSync(process.execPath,[fileURLToPath(new URL('cu-chat.mjs',import.meta.url)),
  api,'--reads','--stdin'],{input,encoding:'utf8'});
const events = output.trim().split('\n').map(line=>JSON.parse(line));
assert.equal(events.at(-1).passed,3);
assert.equal(events.filter(row=>row.freshAccount).length,3);
assert.equal(events.filter(row=>row.cleanup).length,3);
assert.deepEqual(events.filter(row=>row.reopened).map(row=>row.turns),[2,3]);
console.log({independentBooks:2,reopened:2});
