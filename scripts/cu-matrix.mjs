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
const entries = Object.entries(cases);
assert(offset < entries.length && new Set(entries.map(([,t])=>t[0].q)).size === entries.length);
console.error(JSON.stringify({total:entries.length, offset, selected:Math.min(size,entries.length-offset)}));
console.log(JSON.stringify(Object.fromEntries(entries.slice(offset,offset+size))));
