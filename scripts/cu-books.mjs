// Synthetic ledger snapshots for cu-chat --reads --stdin. No AI calls.
import assert from 'node:assert/strict';

const [offset=0,count=8] = process.argv.slice(2).map(Number);
const incomes=[1,3,5,8,12,20];
const total=incomes.length**3*4**3;
assert(Number.isSafeInteger(offset) && offset>=0 && offset<total &&
  Number.isSafeInteger(count) && count>0 && count<=50,'cu-books.mjs OFFSET COUNT (1–50)');
const cases={};
for (let index=offset;index<Math.min(total,offset+count);index++) {
  // Coprime stride spreads early samples over different months and incomes.
  let code=(index*7919+101)%total;
  function pick(options) {
    const value=options[code%options.length];
    code=Math.floor(code/options.length);
    return value;
  }
  const [a,b,c]=Array.from({length:3},()=>pick(incomes)*1e6);
  const essentials=pick([2,4,6,9])*1e6;
  const amount=pick([500001,2e6,7e6,15e6]);
  const due=pick([-1,0,1,2]);
  const bills=[0,0,0];
  bills[Math.max(0,due)]=amount;
  // Closed-form prefix balances; do not reuse the server's running sum.
  const balances=[a-essentials-bills[0],a+b-2*essentials-bills[0]-bills[1],a+b+c-3*essentials-amount];
  const minimumOpening=Math.max(0,-Math.min(...balances));
  const incomeReplay={minimumOpening,netWithoutOpening:balances[2],cumulativeNetByMonth:balances,
    minimumMonthlyTopUp:Math.ceil(Math.max(0,-balances[0],-balances[1]/2,-balances[2]/3))};
  if (minimumOpening) incomeReplay.peakShortfallMonth=balances.indexOf(-minimumOpening)+1;
  const low=Math.min(a,b,c);
  const net=low-essentials-bills[0];
  const rows={[net<0?'Thiếu theo kế hoạch':'Còn trước các khoản khác']:Math.abs(net)};
  if (minimumOpening) rows['Cần có từ đầu kỳ']=minimumOpening;
  const seed={
    preferences:{essentials},
    transactions:[a,b,c].map((amount,i)=>({id:'pay'+i,date:'{month-'+(3-i)+'}-01',type:'income',category:'Lương',amount})),
    cashPlans:[{id:'bill',title:'Học phí',amount,direction:'out',status:'planned',
      dueDate:'{month'+(due<0?'':'+')+due+'}-01'}]
  };
  cases['book-'+index+'Reads']=[{fresh:true,seed,q:'Thu nhập thất thường, nên lập ngân sách thế nào?',
    noWrite:true,tools:['analyze_spending_behavior'],purchaseCheck:{category:'Cafe'},
    analysis:{incomeReplay,billsAndGoalsByMonth:bills,lowIncomeAfterBillsAndGoals:net},
    report:{type:'spendable',amount:low,rows}}];
}
console.error(JSON.stringify({total,offset,selected:Object.keys(cases).length}));
console.log(JSON.stringify(cases));
