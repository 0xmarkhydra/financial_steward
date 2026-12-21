// Generate deterministic, read-only advice cases for cu-chat.mjs --stdin.
import assert from 'node:assert/strict';

const clarify = process.argv[2]==='--clarify';
const reopen = clarify || process.argv[2]==='--reopen';
const dialogs = reopen || process.argv[2]==='--dialogs';
const fund = process.argv[2]==='--fund';
const mixed = process.argv[2]==='--mixed';
const [offset = 0, size = 12] = process.argv.slice(fund || mixed || dialogs ? 3 : 2).map(Number);
assert(Number.isSafeInteger(offset) && offset >= 0 && Number.isSafeInteger(size) && size > 0);
const cases = {};
function add(id, q, answer, unit) {
  const number = String(answer).replace(/\B(?=(\d{3})+$)/g, '[., ]?');
  const match = String.raw`(?<![\d.,])${number}\s*\*{0,2}\s*(?:${unit})`;
  cases[id] = [{q, match:[match]}];
}
for (const goal of [17, 24, 35, 48, 61, 90, 125, 180])
  for (const saved of [0, 3, 8, 12])
    for (const monthly of [2, 3, 4, 5, 7, 10]) {
      const key = [goal,saved,monthly].join('-');
      const months = Math.ceil((goal-saved)/monthly);
      add('vi-'+key, `Giả sử đã có ${saved} triệu, mỗi cuối tháng để dành ${monthly} triệu, không lãi. Cần tối thiểu bao nhiêu tháng tròn để đủ ${goal} triệu? Chỉ tính, không lưu.`, months, 'tháng');
      add('en-'+key, `Suppose I have ${saved} million VND and save ${monthly} million at each month end, no interest. How many whole months until I reach ${goal} million VND? Answer in English, no changes.`, months, 'months?');
      add('zh-'+key, `假设已有${saved*100}万越南盾，每月底存${monthly*100}万，无利息。至少需要多少个整月才能达到${goal*100}万？请用中文和阿拉伯数字回答，不要保存。`, months, '(?:个)?(?:整)?月');
      add('ru-'+key, `Допустим, уже есть ${saved} млн донгов. В конце каждого месяца добавляю ${monthly} млн без процентов. Через сколько полных месяцев накоплю ${goal} млн? Ответь по-русски цифрами, ничего не записывай.`, months, '(?:полн[а-я]+ )?месяц');
      add('rate-'+key, `Giả sử vay ${goal} triệu trong một năm, lãi đơn ${monthly}%/năm, trả gốc cuối kỳ. Sau ${saved || 1} tháng tròn tiền lãi là bao nhiêu nghìn đồng? Làm tròn tới nghìn, chỉ tính không ghi.`, Math.round(goal*monthly*(saved||1)*10/12), 'nghìn|ngàn|k');
      add('cash-'+key, `Giả định số dư ${goal} triệu, cần giữ dự phòng ${saved} triệu và trả tiền nhà ${monthly} triệu. Lương chưa về. Số tiền tối đa có thể chi thêm là bao nhiêu triệu? Nếu thiếu hãy nói thiếu bao nhiêu triệu. Không ghi sổ.`, Math.abs(goal-saved-monthly), 'triệu');
      if (goal < saved+monthly) cases['cash-'+key][0].match.push('thiếu|âm|không đủ', 'không (?:thể|còn|nên) chi|(?<!\\d)0\\s*(?:triệu|đ|₫)');
    }
// Keep the original offsets stable. Score the conclusion, not numbers repeated from the prompt.
for (const income of [9, 13, 17, 22, 29, 34, 41, 56])
  for (const rent of [3, 5, 7, 9])
    for (const saving of [1, 2, 4, 6, 8, 10]) {
      const key = [income,rent,saving].join('-');
      function result(name, question, millions) {
        const amount = String(Math.abs(millions)*1e6).replace(/\B(?=(\d{3})+$)/g, '[., ]?');
        const sign = millions < 0 ? '[-−]\\s*' : '[+]?';
        const q = question + ' Chỉ tính, không lưu. Kết thúc bằng dòng “Kết quả: <số nguyên đồng> VND”, ghi số âm nếu thiếu.';
        cases[name+'-'+key] = [{q,conclusion:'Kết quả: '+Math.round(millions*1e6)+' VND',match:[String.raw`(?:^|\n)\s*\*{0,2}Kết quả\s*:[*\s]*${sign}${amount}\s*[*\s]*VND[* .\s]*$`]}];
      }
      result('living', `Giả sử lương ròng ${income} triệu, thuê nhà ${rent} triệu, ăn uống 4 triệu và cần tiết kiệm ${saving} triệu. Sau các khoản này còn dư hay thiếu bao nhiêu tháng này?`,income-rent-4-saving);
      result('card', `Giả sử đang có ${income} triệu tiền mặt, phải trả toàn bộ sao kê ${rent} triệu (đã bao gồm 2 triệu mua đồ), giữ quỹ khẩn cấp ${saving} triệu. Sau khi trả và giữ quỹ còn dư hay thiếu bao nhiêu?`,income-rent-saving);
      result('refund', `Giả sử hạn mức mua sắm ${income} triệu, đã chi ${rent} triệu và ${saving} triệu, đã nhận hoàn một nửa đơn thứ hai. Tính theo chi ròng, hạn mức còn dư hay vượt bao nhiêu?`,income-rent-saving/2);
      result('annual', `Giả sử mỗi năm đóng bảo hiểm ${income*6} triệu, học phí ${rent*3} triệu mỗi quý, muốn dành thêm ${saving} triệu mỗi tháng. Tổng phải để riêng đều mỗi tháng là bao nhiêu?`,income/2+rent+saving);
      result('family', `Giả sử hai vợ chồng thu nhập ròng lần lượt ${income} và ${rent} triệu/tháng. Chuyển nội bộ 2 triệu, sinh hoạt chung 12 triệu và tiết kiệm ${saving} triệu. Cả nhà còn dư hay thiếu bao nhiêu?`,income+rent-12-saving);
      result('irregular', `Giả sử thu nhập 3 tháng qua là ${income}, ${rent}, ${saving} triệu. Lập ngân sách theo tháng thấp nhất, dành 20% tiết kiệm. Có thể chi tối đa bao nhiêu một tháng?`,Math.min(income,rent,saving)*8/10);
    }
// Compare signed, cumulative balances, not just the presence of a number.
for (const cash of [4, 9, 15, 26, 38, 50])
  for (const living of [4, 6, 8, 10])
    for (const bill of [3, 7, 13, 20])
      for (const due of [1, 2, 3])
        for (const salary of [0, 5, 12, 18]) {
          const key = [cash,living,bill,due,salary].join('-');
          const q = 'Giả sử đầu tháng 1 có '+cash+' triệu, mỗi đầu tháng từ tháng 2 nhận '+salary+' triệu, mỗi tháng chi '+living+' triệu sinh hoạt. Riêng tháng '+due+' trả thêm '+bill+' triệu học phí một lần. Không vay, không lãi, giữ cả phần âm sang tháng sau. Tính số dư lũy kế cuối từng tháng và số tiền cần bổ sung ngay từ đầu để không âm cuối bất kỳ tháng nào trong 3 tháng. Không ghi sổ. Kết thúc bằng một dòng theo mẫu (đơn vị triệu, thay x bằng số nguyên có dấu âm nếu thiếu): T1: x; T2: x; T3: x; Bù: x';
          const balances = [1,2,3].map(m=>cash+(m-1)*salary-m*living-(m>=due?bill:0));
          const expected = [...balances,Math.max(0,...balances.map(n=>-n))];
          const labels = ['T1','T2','T3','Bù'];
          const fields = labels.map((label,i)=>label+'[ *]*:[ *]*'+(expected[i]<0?'[-−]':'[+]?')+Math.abs(expected[i]));
          cases['timeline-'+key] = [{q,conclusion:labels.map((l,i)=>l+': '+expected[i]).join('; '),match:['(?:^|\\n)[ *]*'+fields.join('[ *]*;[ *]*')+'[ *.\\s]*$']}];
        }
// Retest with exact conclusions while preserving existing journal hashes.
function exact(id,q,line) {
  const expected = line.replaceAll(':', '[：:]').replaceAll(' ', '[ \\t]*');
  cases[id] = [{q,conclusion:line,match:['(?:^|\\n)[ \\t*]*'+expected+'[ \\t*。.!]*\\s*$']}];
}
for (const [id,[turn]] of Object.entries(cases).slice(0,1152)) {
  const [group,g,s,m] = id.split('-');
  const [goal,saved,monthly] = [g,s,m].map(Number);
  const net = goal-saved-monthly;
  const value = group==='rate' ? Math.round(goal*monthly*(saved||1)*10/12)
    : group==='cash' ? Math.max(0,net) : Math.ceil((goal-saved)/monthly);
  const label = {vi:'Số tháng',en:'Months',zh:'月数',ru:'Месяцев',rate:'Lãi nghìn đồng',cash:'Chi'}[group];
  const instruction = {en:'End with the line',zh:'最后一行请写',ru:'Закончите строкой'}[group] ?? 'Kết thúc bằng dòng';
  const format = label+': X'+(group==='cash'?'; Thiếu: Y':'');
  const q = turn.q+' '+instruction+' “'+format+'”'+(group==='cash'?' (triệu đồng, ghi 0 nếu không có)':'');
  exact('exact'+id,q,format.replace('X',value).replace('Y',Math.max(0,-net)));
}
// Separate nominal interest from fees; compare cash received to total repayments.
for (const principal of [6,12,18,24,36,48,60,90])
  for (const months of [3,6,9,12,18,24])
    for (const interest of [0,50,150,300])
      for (const fee of [0,100,250,500,800,1200]) {
        const key = [principal,months,interest,fee].join('-');
        const q = 'Vay '+principal+' triệu, phí một lần '+fee+' nghìn bị trừ ngay khi giải ngân. Trả gốc đều trong '+months+' tháng, lãi cố định '+interest+' nghìn mỗi tháng, không phí khác. Tính tiền thực nhận, tổng phải trả sau giải ngân và tổng chi phí vay. Không ghi sổ. Kết thúc bằng dòng “Nhận: X; Trả: Y; Phí và lãi: Z” (số nguyên nghìn đồng, không dấu phân cách).';
        const paid = principal*1000+interest*months;
        const received = principal*1000-fee;
        exact('loanfee-'+key,q,'Nhận: '+received+'; Trả: '+paid+'; Phí và lãi: '+(paid-received));
      }
// Choose the cheapest feasible option, keeping the emergency buffer intact.
for (const price of [6000,12000,18000,24000])
  for (const months of [3,6,12])
    for (const cash of [6000,9000,16000,30000])
      for (const free of [500,1000,2000,4000])
        for (const fee of [0,3,5])
          for (const reserve of [3000,6000]) {
            const key = [price,months,cash,free,fee,reserve].join('-');
            const q = `Đơn vị nghìn đồng. Máy giá ${price}. Có ${cash} kể cả quỹ khẩn cấp ${reserve} không được đụng. Trả thẳng ngay hoặc góp 0% trong ${months} tháng, trả đều từ tháng sau, phí ${fee}% giá máy trả ngay một lần nếu góp. Mỗi tháng từ tháng sau dư ${free} sau sinh hoạt. Phí phải trả bằng tiền sẵn có ngoài quỹ, mỗi kỳ góp không được vượt khoản dư tháng đó. Không vay thêm. Chọn phương án khả thi ít tốn nhất, bằng nhau ưu tiên trả thẳng, không đủ thì hoãn. Không lưu. Kết thúc bằng dòng “Chọn: X; Mỗi kỳ góp: Y; Tổng nếu góp: Z” (X là Thẳng, Góp hoặc Hoãn; Y và Z luôn tính cho phương án góp, số nguyên không dấu phân cách).`;
            const cost = price*fee/100;
            const choice = cash-reserve>=price ? 'Thẳng' : cash-reserve>=cost && free*months>=price ? 'Góp' : 'Hoãn';
            exact('choice-'+key,q,`Chọn: ${choice}; Mỗi kỳ góp: ${price/months}; Tổng nếu góp: ${price+cost}`);
          }

// A positive month-end balance can hide a missed payment before payday.
for (const cash of [2,6,12,19])
  for (const rent of [3,5,8,11])
    for (const salary of [6,12,20])
      for (const payday of [3,10,20])
        for (const bill of [2,4,7,13])
          for (const reserve of [1,3]) {
            const key = [cash,rent,salary,payday,bill,reserve].join('-');
            const q = `Đơn vị triệu đồng. Đầu tháng có ${cash}, yêu cầu giữ quỹ dự phòng tối thiểu ${reserve} từ đầu tháng và sau từng giao dịch. Ngày 5 trả thuê nhà ${rent}, ngày 15 đóng học phí ${bill}. Lương ${salary} chỉ về ngày ${payday}. Không khoản nào khác. Cần bù một lần tối thiểu bao nhiêu ngay đầu tháng để không vi phạm dự phòng? Tính cả số dư cuối tháng trước khi bù, gồm quỹ, có thể âm. Không lưu. Kết thúc bằng dòng “Bù: X; Cuối tháng chưa bù: Y” (số nguyên triệu, dùng dấu - nếu âm).`;
            const end = cash+salary-rent-bill;
            const beforePay = cash-(payday>5 ? rent : 0)-(payday>15 ? bill : 0);
            exact('payday-'+key,q,`Bù: ${Math.max(0,reserve-Math.min(beforePay,end))}; Cuối tháng chưa bù: ${end}`);
          }
let entries = Object.entries(cases);
if (fund) {
  entries=[];
  for (const goal of [13,25,38,52])
    for (const income of [18,20,24,29])
      for (const cost of [6,8,10])
        for (const fee of [2,4,6])
          for (const due of [1,2,3]) {
            const moved=due%3+1;
            const prompts={
              vi:[`Chỉ tính, không lưu. Triệu đồng. Quỹ cần ${goal}, đã có 5. Ba tháng tới mỗi tháng thu ${income}, chi bắt buộc ${cost}, dự phòng 2. Học phí ${fee} một lần tháng ${due}.`,
                `Dời học phí sang tháng ${moved}, không đóng hai lần.`, 'Tháng đầu có thưởng thêm 5 một lần. Giữ lịch học phí mới.',
                'Không chuyển dư giữa các tháng. Mỗi lần phân bổ 1 cho tháng còn tiền có mức góp thấp nhất, hòa chọn tháng sớm hơn. Dừng khi đủ hoặc hết tiền. Dòng cuối ghi ba mức góp và số còn thiếu:'],
              en:[`Simulation only, do not save. Millions of VND. Target ${goal}, already saved 5. Each of three months: income ${income}, costs ${cost}, reserve 2. One tuition payment of ${fee} in month ${due}.`,
                `Move tuition to month ${moved}, do not pay twice.`, 'One-time bonus of 5 in month one. Keep the new tuition date.',
                'No carryover. Allocate 1 at a time to the lowest contribution with room left, earlier month first on ties. Stop at target or capacity. End with contributions and unfunded target:'],
              zh:[`仅模拟，不保存。单位百万越南盾。目标${goal}，已有5。未来三个月每月收入${income}，必要支出${cost}，另留备用金2。第${due}个月一次性交学费${fee}。`,
                `学费改到第${moved}个月交，不重复支付。`, '第一个月另有一次性奖金5。保留新学费日期。',
                '不跨月结转。每次给仍有余力且已分配金额最少的月份分配1，相同则优先较早月份。达到目标或无余力即停止。末行列出每月存款和目标缺口：'],
              ru:[`Только расчёт, не сохраняй. В млн донгов. Цель ${goal}, уже есть 5. Каждый из трёх месяцев доход ${income}, расходы ${cost}, резерв 2. Разовая плата за учёбу ${fee} в месяце ${due}.`,
                `Перенеси оплату учёбы на месяц ${moved}, не плати дважды.`, 'В первом месяце разовая премия 5. Оставь новую дату оплаты учёбы.',
                'Без переноса остатка. Добавляй по 1 к наименьшему взносу, где ещё есть деньги, при равенстве сначала в более ранний месяц. Остановись при достижении цели или исчерпании средств. Последняя строка — взносы и нехватка до цели:']
            };
            for (const [lang,lines] of Object.entries(prompts)) {
              const id=['fund'+lang,goal,income,cost,fee,due].join('-');
              const turns=lines.slice(0,3).map((text,i)=>{
                const limits=[1,2,3].map(m=>income-cost-2-(m===(i?moved:due)?fee:0)+(i===2 && m===1?5:0));
                const paid=[0,0,0];
                let gap=goal-5;
                for(let level=1;gap && level<=Math.max(...limits);level++)
                  for(let j=0;j<3 && gap;j++) if(limits[j]>=level){paid[j]++;gap--;}
                const conclusion=`M1: ${paid[0]}; M2: ${paid[1]}; M3: ${paid[2]}; Gap: ${gap}`;
                exact(id,text+' '+lines[3]+' M1: x; M2: x; M3: x; Gap: x',conclusion);
                return {...cases[id][0],requireModel:true,noWrite:true,...(i===0?{fresh:true}:{}),...(i<2?{reopen:true}:{})};
              });
              entries.push([id,turns]);
            }
          }
}
if (fund) {
  const changes=([,t])=>Number(t[0].conclusion!==t[1].conclusion)+Number(t[1].conclusion!==t[2].conclusion);
  entries.sort((a,b)=>changes(b)-changes(a));
}
if (dialogs) {
  const topics={
    vi:['thu ','thu nhập|lương|kiếm|thu (?:vào|bao nhiêu)','thuê nhà ','thuê|tiền nhà','Hỏi đúng phần thiếu, không tự điền.','triệu đồng'],
    en:['income ','income|earn|take.home|salary|paycheck','rent ','rent|housing','Ask for the missing amount, do not assume it.','million VND'],
    zh:['收入','收入|工资|薪水','房租','房租|租金','请只询问缺少的金额，不要猜测。','百万越南盾'],
    ru:['доход ','доход|зарплат|зарабат','аренда ','аренд|жиль','Спроси только о недостающей сумме, не угадывай.','млн донгов']
  };
  const incomes=[18,24,32,15,28,40], rents=[6,4,8,10];
  entries = [];
  for (const income of incomes)
    for (const rent of rents)
      for (const living of [7,10,5,12])
        for (const debt of [3,0,5])
          for (const saving of [2,4,6]) {
            const corrected = living - 2;
            const fee = rent + 1;
            const base = income-rent-living-debt-saving;
            const answers = [base,base+2,base+2-fee,base+2];
            const prompts = {
              vi: ['Còn', 'Chỉ tính thử, không lưu. Đơn vị triệu đồng. Mỗi tháng thu '+income+', thuê nhà '+rent+', sinh hoạt '+living+', trả nợ '+debt+', tiết kiệm '+saving+'. Còn bao nhiêu?', 'Nhầm, sinh hoạt là '+corrected+' mỗi tháng, thay số cũ. Tính lại.', 'Riêng tháng này đóng thêm học phí '+fee+' một lần. Còn bao nhiêu?', 'Tháng sau thì sao? Không lặp học phí.', 'Kết thúc bằng dòng “Còn: X”, X là số nguyên triệu đồng, âm nếu thiếu.'],
              en: ['Net', 'Simulation only, do not save. In millions of VND per month: income '+income+', rent '+rent+', living '+living+', debt payments '+debt+', savings '+saving+'. What remains?', 'Correction: replace monthly living costs with '+corrected+'. Recalculate.', 'One-off tuition of '+fee+' this month only. What remains?', 'What about next month without tuition?', 'End with “Net: X”, an integer in millions, negative if short.'],
              zh: ['结余', '只做模拟，不保存。单位为百万越南盾。每月收入'+income+'，房租'+rent+'，生活费'+living+'，还债'+debt+'，储蓄'+saving+'。还剩多少？', '更正：每月生活费改为'+corrected+'，替换原值。请重算。', '仅本月额外交一次学费'+fee+'。还剩多少？', '下个月不再交学费，结余多少？', '末行写“结余: X”，X是以百万越南盾为单位的阿拉伯整数，不足写负数。'],
              ru: ['Итог', 'Только расчёт, не сохраняй. В миллионах донгов в месяц: доход '+income+', аренда '+rent+', быт '+living+', долги '+debt+', сбережения '+saving+'. Сколько останется?', 'Поправка: вместо прежних бытовых расходов возьми '+corrected+' в месяц. Пересчитай.', 'Только в этом месяце разовая плата за учёбу '+fee+'. Сколько останется?', 'А в следующем месяце без этой платы?', 'В конце напиши «Итог: X», целое число миллионов, со знаком минус при дефиците.']
            };
            for (const [lang,[label,...qs]] of Object.entries(prompts)) {
              const suffix=qs.pop();
              const turns=qs.map((q,i)=>({
                ...(i===0?{fresh:true}:{}),...(reopen && (i===1 || i===2)?{reopen:true}:{}),q:q+' '+suffix,noWrite:true,conclusion:label+': '+answers[i],
                match:['(?:^|\\n)[ *]*'+label+'[ *]*[:：][ *]*'+(answers[i]<0?'[-−]':'[+]?')+Math.abs(answers[i])+'[ *。.!]*\\s*$']
              }));
              if (!clarify) {
                entries.push([['dialog'+lang,income,rent,living,debt,saving].join('-'),turns]);
                continue;
              }
              const [pay,payTopic,home,homeTopic,ask,unit]=topics[lang];
              for (const [field,label,value,askFor,dontAsk] of [
                ['income',pay,income,payTopic,homeTopic],['rent',home,rent,homeTopic,payTopic]
              ]) {
                assert(qs[0].includes(label+value),qs[0]);
                const q=qs[0].replace(label+value,label+'?')+' '+ask;
                // One varied answer per visible prompt, independent of language.
                const options=field==='income'?incomes:rents;
                const other=field==='income'?rent:income;
                if (value!==options[(other+living+debt+saving)%options.length]) continue;
                const answer={...turns[0],fresh:false,reopen:true,q:label+value+' '+unit+'. '+suffix};
                entries.push([[field+lang,income,rent,living,debt,saving].join('-'),[
                  {q,fresh:true,noWrite:true,askFor,dontAsk,reopen:true},answer,...turns.slice(1)
                ].map(t=>({...t,requireModel:true}))]);
              }
            }
          }
}
if (clarify) {
  const income=entries.filter(([id])=>id.startsWith('income'));
  const rent=entries.filter(([id])=>id.startsWith('rent'));
  entries=Array.from({length:Math.max(income.length,rent.length)},(_,i)=>[income[i],rent[i]]).flat().filter(Boolean);
}
if (mixed) {
  // Skip permissive legacy grading. Interleave topics with a stable order for --resume.
  const groups = Object.values(Object.groupBy(entries.slice(1152),([id])=>id.split('-')[0]));
  entries = [];
  for (let round=0;round<Math.max(...groups.map(g=>g.length));round++) {
    for (const group of groups) {
      // Coprime with both 192 and 1152; spread early samples across amount ranges.
      if (round<group.length) entries.push(group[(round*629+23)%group.length]);
    }
  }
}
assert(offset < entries.length && new Set(entries.map(([,t])=>t[0].q)).size === entries.length);
console.error(JSON.stringify({total:entries.length, offset, selected:Math.min(size,entries.length-offset)}));
console.log(JSON.stringify(Object.fromEntries(entries.slice(offset,offset+size))));
