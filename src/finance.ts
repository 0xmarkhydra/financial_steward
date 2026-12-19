import type { Debt, FinanceData, Transaction, Strategy } from './types';
export function cashTransactions(data:FinanceData):Transaction[]{
 if(!data.transfers?.length)return data.transactions;
 return data.transactions.concat(data.transfers.filter(t=>t.fee>0).map(t=>({
  id:t.id,date:t.date,amount:t.fee,type:'expense' as const,category:'Phí chuyển tiền',note:''
 })));
}
export const spending=(t:Transaction)=>t.refundOf?-t.amount:t.type==='expense'?t.amount:0;
export const money = (n: number) => new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 0 }).format(Number.isFinite(n) ? Math.round(n) : 0) + ' ₫';
export const shortMoney = (n: number) => Math.abs(n)>=1e9 ? (n/1e9).toLocaleString('vi-VN',{maximumFractionDigits:1})+' tỷ' : Math.abs(n)>=1e6 ? (n/1e6).toLocaleString('vi-VN',{maximumFractionDigits:1})+' tr' : money(n);
export const dateLabel = (date: string) => { const [y,m,d] = date.split('-'); return y && m && d ? [d,m,y].join('/') : date; };
export const monthKey = (date: string) => date.slice(0,7);
export const localISO = (d: Date = new Date()) => [d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-');
export const thisMonth = () => localISO().slice(0,7);
export const addMonths = (month: string, offset: number) => { const [year,m]=month.split('-').map(Number); const d=new Date(year,m-1+offset,1);return monthKey(localISO(d)); };
export const total = (xs: number[]) => xs.reduce((a,b)=>a+b,0);
export function debtPeriod(data:FinanceData,d:Debt,month:string){
  const payments=data.payments.filter(p=>p.debtId===d.id&&(p.period||monthKey(p.date))===month);
  const interest=total(payments.map(p=>p.interest));
  const principal=total(payments.map(p=>p.principal));
  const paid=d.repaymentType==='interest_only'?interest:principal+interest+total(payments.map(p=>p.fee));
  let due=d.repaymentType==='interest_only'?d.minimum:Math.min(d.minimum,d.balance+principal);
  const plan=d.fixedPlan;
  if(plan){
    const [year,m,day]=(plan.firstDueDate||d.createdAt).split('-').map(Number);
    const [y,n]=month.split('-').map(Number);
    const index=(y-year)*12+n-m-(day>Math.min(d.dueDay,new Date(Date.UTC(year,m,0)).getUTCDate())?1:0);
    due=index<0||index>=plan.months?0:index===plan.months-1?plan.lastPayment:d.minimum;
  }else if(d.installments?.length){
    due=total(d.installments.filter(r=>monthKey(r.date)===month).map(r=>r.principal+r.interest+r.fee));
  }
  return {due,paid,interest};
}
// Opening cash is a start-of-day snapshot; only recorded cash events on or after that date count.
export function cashMovement(data:FinanceData,from:string,to:string){
  const inRange=(date:string)=>date>=from&&date<=to;
  const tx=total(cashTransactions(data).filter(t=>!t.cardId&&inRange(t.date)).map(t=>t.type==='income'?t.amount:-t.amount));
  const payments=total(data.payments.filter(p=>inRange(p.date)).map(p=>p.principal+p.interest+p.fee));
  const phuong=total((data.phuongEntries||[]).filter(e=>inRange(e.date)).map(e=>e.kind==='payout'?e.amount:-e.amount));
  const loans=data.receivables||[];
  const lent=total(loans.filter(l=>!l.cardId&&inRange(l.date)).map(l=>l.amount));
  const collected=total(loans.flatMap(l=>l.receipts).filter(p=>inRange(p.date)).map(p=>p.amount+(p.interest??0)));
  const borrowed=total(data.debts.filter(d=>d.origin==='new_cash'&&inRange(d.createdAt)).map(d=>d.cashReceived||0));
  return {net:tx-payments+phuong-lent+collected+borrowed,borrowed};
}
export function currentCash(data:FinanceData,today=localISO()):number|null{
  const opening=data.cashOpening;
  if(!opening||opening.date>today)return null;
  return opening.amount+cashMovement(data,opening.date,today).net;
}
export function monthStats(data: FinanceData, month: string) {
  const trans = cashTransactions(data).filter(t=>monthKey(t.date)===month);
  const pay = data.payments.filter(p=>monthKey(p.date)===month);
  const loans=data.receivables||[];
  const receipts=loans.flatMap(l=>l.receipts).filter(p=>monthKey(p.date)===month);
  const income=total(trans.filter(t=>t.type==='income'&&!t.refundOf).map(t=>t.amount))+total(receipts.map(p=>p.interest??0));
  const expense=total(trans.map(spending));
  const debtPaid=total(pay.map(p=>p.principal+p.interest+p.fee));
  const phuong=(data.phuongEntries||[]).filter(e=>monthKey(e.date)===month);
  const phuongReceived=total(phuong.filter(e=>e.kind==='payout').map(e=>e.amount));
  const phuongPaid=total(phuong.filter(e=>e.kind==='contribution'||e.kind==='fee').map(e=>e.amount));
  const loanDisbursed=total(loans.filter(l=>!l.cardId&&monthKey(l.date)===month).map(l=>l.amount));
  const loanRepaid=total(receipts.map(p=>p.amount));
  const receivableBalance=total(loans.map(l=>l.amount-total(l.receipts.map(p=>p.amount))));
  const borrowed=total(data.debts.filter(d=>d.origin==='new_cash'&&monthKey(d.createdAt)===month).map(d=>d.cashReceived||0));
  return {income,expense,debtPaid,phuongReceived,phuongPaid,loanDisbursed,loanRepaid,receivableBalance,borrowed,
    remaining:income+phuongReceived-expense+total(trans.filter(t=>t.cardId).map(spending))-debtPaid-phuongPaid-loanDisbursed+loanRepaid+borrowed,
    principalPaid:total(pay.map(p=>p.principal)),interestPaid:total(pay.map(p=>p.interest+p.fee))};
}
export function dueDate(debt:Debt,today=localISO()) {
  const [y,m,d]=today.split('-').map(Number);
  const day=Math.min(debt.dueDay,new Date(y,m,0).getDate());
  const current=localISO(new Date(y,m-1,day));
  if(current>=today) return current;
  const next=new Date(y,m,1);
  return localISO(new Date(next.getFullYear(),next.getMonth(),Math.min(debt.dueDay,new Date(next.getFullYear(),next.getMonth()+1,0).getDate())));
}
export function daysUntil(iso:string,today=localISO()) { const d=(s:string)=>{const [y,m,day]=s.split('-').map(Number);return Date.UTC(y,m-1,day)};return Math.round((d(iso)-d(today))/86400000); }
export function annualRate(d:Debt):number|undefined {
  if(d.apr>0)return d.apr;
  if(d.interestFree)return 0;
  if(d.fixedPlan)return d.fixedPlan.estimatedAnnualRate;
  if(d.installments?.length){
    if(d.kind==='card'||!d.dueDay)return;
    let balance=d.original, exposure=0, interest=0;
    for(const [i,row] of d.installments.entries()){
      if(balance<=0||row.date!==dueDate(d,addMonths(monthKey(d.createdAt),i+1)+'-01'))return;
      exposure+=balance;interest+=row.interest;balance-=row.principal;
    }
    return balance===0?interest*1200/exposure:undefined;
  }
  const monthly=d.interestExpected||(d.repaymentType==='interest_only'?d.minimum:0);
  if(monthly>0&&d.original>0)return monthly*1200/d.original;
}
export function annualLabel(d:Debt){
  const rate=annualRate(d);
  if(rate===undefined)return 'Chưa rõ lãi suất (%/năm)';
  return (d.apr>0||d.interestFree?'':'≈ ')+rate.toLocaleString('vi-VN',{maximumFractionDigits:2})+'%/năm';
}
export function debtOrder(debts:Debt[],strategy:Strategy):Debt[] { return [...debts].filter(d=>d.balance>0).sort((a,b)=>strategy==='avalanche' ? ((annualRate(b)??0)-(annualRate(a)??0))||(a.balance-b.balance) : (a.balance-b.balance)||(b.apr-a.apr)); }
export interface Forecast { months: number|null; interest: number; paid: number; schedule: {month:number; remaining:number; paid:number; interest:number}[]; shortfall: number; }
export function forecast(debts:Debt[], income:number, essentials:number, reserve:number, strategy:Strategy):Forecast {
  const active=debtOrder(debts,strategy);
  const budget=Math.max(0,income-essentials-reserve);
  const shortfall=Math.max(0,total(active.map(d=>d.minimum))-budget);
  if(!active.length) return {months:0,interest:0,paid:0,schedule:[],shortfall:0};
  if(budget<=0) return {months:null,interest:0,paid:0,schedule:[],shortfall};
  const balances=new Map(active.map(d=>[d.id,d.balance]));
  const schedule:Forecast['schedule']=[];let interest=0,paid=0;
  for(let month=1;month<=600;month++) {
    let remainingBudget=budget;let periodInterest=0;let periodPaid=0;
    for(const d of active){const bal=balances.get(d.id)||0;if(bal<=0)continue;const cost=bal*d.apr/1200;balances.set(d.id,bal+cost);periodInterest+=cost;}
    for(const d of active){const bal=balances.get(d.id)||0;if(bal<=0)continue;const installment=Math.min(bal,d.minimum,remainingBudget);balances.set(d.id,bal-installment);remainingBudget-=installment;periodPaid+=installment;}
    for(const d of active){if(remainingBudget<=0)break;const bal=balances.get(d.id)||0;if(bal<=0)continue;const installment=Math.min(bal,remainingBudget);balances.set(d.id,bal-installment);remainingBudget-=installment;periodPaid+=installment;}
    const remaining=total([...balances.values()]);interest+=periodInterest;paid+=periodPaid;
    schedule.push({month,remaining:Math.round(remaining),paid:Math.round(periodPaid),interest:Math.round(periodInterest)});
    if(remaining<1) return {months:month,interest:Math.round(interest),paid:Math.round(paid),schedule,shortfall};
  }
  return {months:null,interest:Math.round(interest),paid:Math.round(paid),schedule,shortfall};
}
export function spendByCategory(data:FinanceData,month:string) {
  const sums=new Map<string,number>();
  cashTransactions(data).filter(t=>spending(t)&&monthKey(t.date)===month).forEach(t=>sums.set(t.category,(sums.get(t.category)||0)+spending(t)));
  return [...sums.entries()].map(([name,value])=>({name,value})).sort((a,b)=>b.value-a.value);
}
export function lastMonths(data:FinanceData,month:string,count=6) {return Array.from({length:count},(_,i)=>{const m=addMonths(month,i-count+1);return {month:m,label:m.split('-').reverse().join('/'),...monthStats(data,m)};});}