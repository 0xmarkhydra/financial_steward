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
// Read-only projection: imported balances already deducted every payment.
export function loansThrough(data:FinanceData,asOf=localISO(),includePlanned=false):FinanceData {
  const future=new Map<string,number>();
  for(const p of data.payments)if(p.date>asOf)future.set(p.debtId,(future.get(p.debtId)??0)+p.principal);
  for(const t of data.transactions)if(t.cardId&&t.date>asOf)future.set(t.cardId,(future.get(t.cardId)??0)-spending(t));
  for(const l of data.receivables??[])if(l.cardId&&l.date>asOf)future.set(l.cardId,(future.get(l.cardId)??0)-l.amount);
  return {...data,
    payments:data.payments.filter(p=>p.date<=asOf),
    transactions:data.transactions.filter(t=>t.date<=asOf),
    transfers:data.transfers?.filter(t=>t.date<=asOf),
    debts:data.debts.filter(d=>includePlanned||d.createdAt<=asOf).map(d=>future.has(d.id)?{...d,balance:d.balance+future.get(d.id)!}:d),
    receivables:data.receivables?.filter(l=>l.date<=asOf).map(l=>({...l,receipts:l.receipts.filter(p=>p.date<=asOf)}))
  };
}
export function closedPeriod(d:Debt,p:Pick<FinanceData['payments'][number],'date'|'period'>){
  const plan=d.fixedPlan;
  return !!plan?.priorPaid && !!plan.firstDueDate && (p.period||monthKey(p.date))<monthKey(plan.firstDueDate);
}
export function priorMatches(d:Debt,history:FinanceData['payments']){
  const prior=d.fixedPlan?.priorPaid;
  if(!prior)return true;
  const closed=history.filter(p=>closedPeriod(d,p));
  return (['principal','interest','fee'] as const).every(k=>total(closed.map(p=>p[k]))===prior[k]);
}
export function debtPeriod(data:Pick<FinanceData,'payments'>,d:Debt,month:string){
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
export function monthStats(data: FinanceData, month: string, asOf=localISO()) {
  data=loansThrough(data,asOf);
  const trans = cashTransactions(data).filter(t=>monthKey(t.date)===month);
  const pay = data.payments.filter(p=>monthKey(p.date)===month);
  const loans=data.receivables||[];
  const receipts=loans.flatMap(l=>l.receipts).filter(p=>monthKey(p.date)===month);
  const income=total(trans.filter(t=>t.type==='income'&&!t.refundOf).map(t=>t.amount))+total(receipts.map(p=>p.interest??0));
  const expense=total(trans.map(spending));
  const debtPaid=total(pay.map(p=>p.principal+p.interest+p.fee));
  const phuong=(data.phuongEntries||[]).filter(e=>e.date<=asOf&&monthKey(e.date)===month);
  const phuongReceived=total(phuong.filter(e=>e.kind==='payout').map(e=>e.amount));
  const phuongPaid=total(phuong.filter(e=>e.kind==='contribution'||e.kind==='fee').map(e=>e.amount));
  const loanDisbursed=total(loans.filter(l=>!l.cardId&&monthKey(l.date)===month).map(l=>l.amount));
  const loanRepaid=total(receipts.map(p=>p.amount));
  const receivableBalance=total(loans.map(l=>l.amount-total(l.receipts.map(p=>p.amount))));
  const borrowed=total(data.debts.filter(d=>d.origin==='new_cash'&&monthKey(d.createdAt)===month).map(d=>d.cashReceived||0));
  return {income,expense,debtPaid,phuongReceived,phuongPaid,loanDisbursed,loanRepaid,receivableBalance,borrowed,
    remaining:income+phuongReceived-expense+total(trans.filter(t=>t.cardId).map(spending))-debtPaid-phuongPaid-loanDisbursed+loanRepaid+borrowed,
    principalPaid:total(pay.map(p=>p.principal)),interestPaid:total(pay.map(p=>p.interest)),feesPaid:total(pay.map(p=>p.fee))};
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
  if(d.kind==='card')return;
  if(d.fixedPlan)return d.fixedPlan.estimatedAnnualRate;
  if(d.installments?.length){
    if(!d.dueDay)return;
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
export interface Forecast { months: number|null; interest: number; paid: number; schedule: {month:number; remaining:number; paid:number}[]; shortfall: number; reason?:string; }
export function forecast(debts:Debt[], budget:number, strategy:Strategy, payments:FinanceData['payments']=[], start=thisMonth()):Forecast {
  const active=debtOrder(debts,strategy);
  const flexible=active.filter(d=>!d.fixedPlan&&!d.installments?.length);
  const minimum=total(flexible.map(d=>d.repaymentType==='interest_only'?d.minimum:Math.min(d.minimum,d.balance)));
  const fixed=new Map<string,number>();
  let committed=0,interest=0,paid=0;
  const unavailable=(reason:string,required=minimum):Forecast=>({months:null,interest:0,paid:0,schedule:[],shortfall:Math.max(0,required-budget),reason});
  if(!active.length)return {months:0,interest:0,paid:0,schedule:[],shortfall:0};
  for(const d of active){
    const plan=d.fixedPlan;
    if(!plan&&!d.installments?.length){
      if(annualRate(d)===undefined)return unavailable(d.name+': cần bổ sung lãi suất hoặc xác nhận không tính lãi.');
      continue;
    }
    // Keep contractual payments intact; excess budget cannot imply early payoff.
    const periods=new Map<string,number>();
    const add=(month:string,amount:number)=>periods.set(month,(periods.get(month)||0)+amount);
    if(plan){
      const first=monthKey(plan.firstDueDate||dueDate(d,d.createdAt));
      for(let i=0;i<plan.months;i++)add(addMonths(first,i),i===plan.months-1?plan.lastPayment:d.minimum);
    }else for(const r of d.installments!)add(monthKey(r.date),r.principal+r.interest+r.fee);
    const all=payments.filter(p=>p.debtId===d.id);
    const history=plan?.priorPaid?all.filter(p=>!closedPeriod(d,p)):all;
    for(const p of history)add(p.period||monthKey(p.date),-p.principal-p.interest-p.fee);
    const fees=(plan?.fees??total(d.installments!.map(r=>r.fee)))-total(history.map(p=>p.fee));
    const left=total([...periods.values()]);
    const reconcile=d.name+': cần đối chiếu lịch trả, gốc, lãi và phí đã đóng.';
    if(!priorMatches(d,all)||fees<0||left<d.balance+fees||d.original-total(all.map(p=>p.principal))!==d.balance)return unavailable(reconcile);
    committed+=left;
    interest+=left-d.balance-fees;
    for(const [month,amount] of periods){
      if(amount<0||(month<start&&amount>0))return unavailable(reconcile);
      fixed.set(month,(fixed.get(month)||0)+amount);
    }
  }
  const cashUsed=total(payments.filter(p=>monthKey(p.date)===start).map(p=>p.principal+p.interest+p.fee));
  const firstPeriod=new Map(flexible.map(d=>[d.id,debtPeriod({payments},d,start)]));
  const balances=new Map(flexible.map(d=>[d.id,d.balance]));
  const schedule:Forecast['schedule']=[];
  for(let month=1;month<=600;month++) {
    const period=addMonths(start,month-1);
    const available=month===1?Math.max(0,budget-cashUsed):budget;
    let periodPaid=fixed.get(period)||0;
    committed-=periodPaid;
    let required=periodPaid;
    const minimums=new Map<string,number>();
    for(const d of flexible){
      const bal=balances.get(d.id)||0;
      if(bal<=0)continue;
      const prior=month===1?firstPeriod.get(d.id):undefined;
      const expected=d.repaymentType==='interest_only'?d.minimum:d.interestExpected||bal*d.apr/1200;
      const cost=Math.max(0,expected-(prior?.interest??0));
      balances.set(d.id,bal+cost);
      interest+=cost;
      const due=Math.min(bal+cost,Math.max(0,d.minimum-(prior?.paid??0)));
      minimums.set(d.id,due);
      required+=due;
    }
    if(required>available)return unavailable('Tháng '+period+' vượt ngân sách trả nợ.',required+budget-available);
    for(const minimumOnly of [true,false])for(const d of flexible){
      const bal=balances.get(d.id)||0;
      const installment=Math.min(bal,minimumOnly?minimums.get(d.id)??0:available-periodPaid);
      balances.set(d.id,bal-installment);
      periodPaid+=installment;
    }
    const remaining=committed+total([...balances.values()]);
    paid+=periodPaid;
    schedule.push({month,remaining:Math.round(remaining),paid:Math.round(periodPaid)});
    if(remaining<1)return {months:month,interest:Math.round(interest),paid:Math.round(paid),schedule,shortfall:0};
  }
  return unavailable('Chưa thể trả hết trong 50 năm với ngân sách này.');
}
export function spendByCategory(data:FinanceData,month:string,asOf=localISO()) {
  const sums=new Map<string,number>();
  cashTransactions(data).filter(t=>t.date<=asOf&&spending(t)&&monthKey(t.date)===month).forEach(t=>sums.set(t.category,(sums.get(t.category)||0)+spending(t)));
  return [...sums.entries()].map(([name,value])=>({name,value})).sort((a,b)=>b.value-a.value);
}
export function lastMonths(data:FinanceData,month:string,count=6) {return Array.from({length:count},(_,i)=>{const m=addMonths(month,i-count+1);return {month:m,label:m.split('-').reverse().join('/'),...monthStats(data,m)};});}
