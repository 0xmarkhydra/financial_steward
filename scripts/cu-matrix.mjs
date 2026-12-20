// Generate deterministic, read-only advice cases for cu-chat.mjs --stdin.
import assert from 'node:assert/strict';

const [offset = 0, size = 12] = process.argv.slice(2).map(Number);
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
        cases[name+'-'+key] = [{q,match:[String.raw`(?:^|\n)\s*\*{0,2}Kết quả\s*:[*\s]*${sign}${amount}\s*[*\s]*VND[* .\s]*$`]}];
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
          cases['timeline-'+key] = [{q,match:['(?:^|\\n)[ *]*'+fields.join('[ *]*;[ *]*')+'[ *.\\s]*$']}];
        }
// Retest with exact conclusions while preserving existing journal hashes.
function exact(id,q,line) {
  const expected = line.replaceAll(':', '[：:]').replaceAll(' ', '[ \\t]*');
  cases[id] = [{q,match:['(?:^|\\n)[ \\t*]*'+expected+'[ \\t*。.!]*\\s*$']}];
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
const entries = Object.entries(cases);
assert(offset < entries.length && new Set(entries.map(([,t])=>t[0].q)).size === entries.length);
console.error(JSON.stringify({total:entries.length, offset, selected:Math.min(size,entries.length-offset)}));
console.log(JSON.stringify(Object.fromEntries(entries.slice(offset,offset+size))));
