import type {FinanceData} from './types';
import {annualLabel,money,loansThrough,debtPeriod,localISO,monthKey,total} from './finance';
import {phuongDate,phuongProjectRound,phuongCycleLabel,phuongThrough} from './phuong';
import {installmentRemaining} from './debtCommand';
import {cardMinimumRemaining,cardRolloverFeeRemaining} from './cardStatements';

export type CalendarCategory='planned-out'|'planned-in'|'actual-out'|'actual-in'|'rollover'|'completed';
export type CalendarSource='debt'|'interest'|'rollover'|'phuong'|'cash-plan'|'transaction'|'payment'|'phuong-entry'|'receivable'|'transfer';
export interface CalendarEvent{
 id:string;
 date:string;
 title:string;
 amount:number;
 interestReceived?:number;
 refundOf?:string;
 cardId?:string;
 kind:CalendarCategory;
 source:CalendarSource;
 detail:string;
 target:'debts'|'rollovers'|'phuong'|'transactions'|'calendar';
 addToExpected:boolean;
}
const monthDue=(month:string,day:number)=>{
 const [year,m]=month.split('-').map(Number);
 const last=new Date(Date.UTC(year,m,0)).getUTCDate();
 return month+'-'+String(Math.min(Math.max(day,1),last)).padStart(2,'0');
};
/**
 * Build a read-only calendar projection. Forecasts never become bank cashflow
 * until a matching actual transaction/payment/phuong entry is recorded.
 * The interest may be part of the contractual minimum, hence is displayed
 * separately but excluded from the summed forecast when a minimum exists.
 * Rollover amount is NOT assumed to be outgoing cash.
 */
export function financeCalendarEvents(data:FinanceData,month:string,asOf=localISO()):CalendarEvent[]{
 const recorded=data.transactions;
 data=loansThrough(phuongThrough(data,asOf),asOf,true);
 const events:CalendarEvent[]=[];
 if(!/^\d{4}-(0[1-9]|1[0-2])$/.test(month))return events;
 const push=(e:CalendarEvent)=>events.push(e);
 for(const debt of data.debts){
  if(debt.createdAt<=asOf&&debt.origin==='new_cash'&&debt.cashReceived&&monthKey(debt.createdAt)===month)
   push({id:'disbursement:'+debt.id,date:debt.createdAt,title:'Giải ngân: '+debt.name,amount:debt.cashReceived,
    kind:'actual-in',source:'debt',target:'debts',addToExpected:false,detail:'Tiền vay thực nhận, không phải thu nhập.'});
  const rate=annualLabel(debt)+' · ';
  if(debt.cardStatements?.length){
   const s=debt.cardStatements.find(row=>row.period===month);
   if(s){
    const left=cardMinimumRemaining(data,debt,s);
    if(left>0)push({id:'card-minimum:'+debt.id+':'+month,date:s.dueDate,title:(s.method==='rollover'?'Đối soát tối thiểu: ':'Nạp tối thiểu: ')+debt.name,amount:left,kind:'planned-out',source:'debt',target:'debts',addToExpected:s.method==='minimum',detail:rate+'Còn thiếu theo sao kê; xác nhận ngân hàng đã ghi nhận. Không cộng trùng với phí đáo.'});
    if(s.method==='rollover'){
     const fee=cardRolloverFeeRemaining(data,debt,s);
     if(fee>0)push({id:'card-fee:'+debt.id+':'+month,date:s.dueDate,title:'Phí đáo: '+debt.name,amount:fee,kind:'planned-out',source:'debt',target:'debts',addToExpected:true,detail:'Phí dịch vụ dự kiến; không phải tiền nạp vào ngân hàng.'});
    }
   }
   continue;
  }
  if(debt.balance<=0)continue;
  if(debt.installments?.length){
   for(const row of debt.installments){
    if(monthKey(row.date)!==month)continue;
    const remaining=installmentRemaining(data,debt,row);
    if(remaining>0)push({id:'installment:'+debt.id+':'+row.date,date:row.date,title:'Trả góp: '+debt.name,amount:remaining,kind:'planned-out',source:'debt',target:'debts',addToExpected:true,detail:rate+'Theo lịch hợp đồng; thanh toán cùng tháng được phân bổ kỳ sớm trước.'});
   }
   continue;
  }
  const {due:min,paid:minPaid,interest:interestPaid}=debtPeriod(data,debt,month);
  const due=monthDue(month,debt.dueDay);
  if(min>minPaid&&due>=debt.createdAt)push({id:'debt:'+debt.id+':'+month,date:due,title:'Trả nợ: '+debt.name,amount:min-minPaid,
   kind:'planned-out',source:'debt',target:'debts',addToExpected:true,detail:rate+'Còn thiếu so với mức tối thiểu kỳ '+month+'. Cần đối chiếu sao kê.'});
  if(debt.interestDueDay&&debt.interestExpected && debt.interestExpected>interestPaid){
   const date=monthDue(month,debt.interestDueDay);
   if(date>=debt.createdAt)push({id:'interest:'+debt.id+':'+month,date,title:'Đóng lãi: '+debt.name,
    amount:debt.interestExpected-interestPaid,kind:'planned-out',source:'interest',target:'debts',
    addToExpected:min===0||minPaid>=min,
    detail:rate+(min>0?'Lãi có thể đã nằm trong mức trả tối thiểu. Chỉ cộng vào tổng dự kiến nếu mức tối thiểu kỳ này đã được ghi đủ; kiểm tra sao kê để tránh cộng trùng.':'Lãi dự kiến khai báo; cần đối chiếu bên cho vay.')});
  }
 }
 for(const rollover of data.rollovers||[]){
  if(monthKey(rollover.dueDate)!==month||rollover.status!=='planned')continue;
  const debt=data.debts.find(d=>d.id===rollover.debtId);
  if(rollover.kind==='card'&&debt?.cardStatements?.some(s=>s.period===month))continue;
  push({id:'rollover:'+rollover.id,date:rollover.dueDate,title:'Đáo hạn: '+(debt?.name||'Khoản nợ'),
   amount:rollover.amount,kind:'rollover',source:'rollover',target:'rollovers',addToExpected:false,
   detail:'Mốc cần xử lý đáo hạn, không được cộng như tiền chi thực tế hay dòng tiền ra dự kiến. Phí dự kiến cần theo dõi riêng.'});
 }
 for(const group of data.phuongGroups||[]){
  if(group.status!=='active')continue;
  for(let round=1;round<=group.rounds;round++){
   const date=phuongDate(group,round),ym=monthKey(date);
   if(ym>month)break;
   if(ym!==month)continue;
   const projection=phuongProjectRound(data,group,round);
   const remaining=projection.expectedOut;
   if(remaining>0)push({id:'phuong:due:'+group.id+':'+round,date,title:'Góp phường: '+group.name+' · Kỳ '+round,
    amount:remaining,kind:'planned-out',source:'phuong',target:'phuong',addToExpected:true,
    detail:'Góp chưa đủ theo bản ghi kỳ này. Lịch tính theo '+phuongCycleLabel(group)+'.'});
   for(const p of projection.payouts)push({id:'phuong:receive:'+group.id+':'+round+':'+p.shareIndex,date,
    title:'Dự kiến lĩnh: '+group.name+' · Kỳ '+round+' · Suất '+p.shareIndex,amount:p.expectedNet||0,
    kind:'planned-in',source:'phuong',target:'phuong',addToExpected:p.expectedNet!==undefined&&p.expectedNet>0,
    detail:p.expectedNet?'Tiền thực nhận dự kiến, không phải lợi nhuận.':'Chưa khai báo số tiền lĩnh.'});
  }
 }
 for(const plan of data.cashPlans||[]){
  if(monthKey(plan.dueDate)!==month || plan.status==='cancelled')continue;
  push({id:'plan:'+plan.id,date:plan.dueDate,title:plan.title,amount:plan.amount,
   kind:plan.status==='completed'?'completed':plan.direction==='in'?'planned-in':'planned-out',
   source:'cash-plan',target:'calendar',addToExpected:plan.status==='planned',
   detail:plan.status==='completed'?(plan.linkedTransactionId&&!recorded.some(t=>t.id===plan.linkedTransactionId)?'Giao dịch liên kết đã bị xóa, cần đối soát lại.':'Đã đánh dấu hoàn thành. Kiểm tra dòng tiền thực tế liên kết.'):plan.note||'Khoản dự kiến, chưa phải giao dịch thực.'});
 }
 for(const l of data.receivables||[]){
  const remaining=l.amount-total(l.receipts.map(p=>p.amount));
  if(l.dueDate&&monthKey(l.dueDate)===month&&remaining>0)push({id:'loan:due:'+l.id,date:l.dueDate,title:'Thu hồi: '+l.borrower,amount:remaining,kind:'planned-in',source:'receivable',target:'calendar',addToExpected:true,detail:'Khoản phải thu còn lại.'});
  if(monthKey(l.date)===month)push({id:'loan:given:'+l.id,date:l.date,title:(l.cardId?'Trả hộ: ':'Cho vay: ')+l.borrower,cardId:l.cardId,amount:l.amount,kind:'actual-out',source:'receivable',target:'calendar',addToExpected:false,detail:l.note||'Tiền gốc cho vay, không phải chi sinh hoạt.'});
  for(const p of l.receipts)if(monthKey(p.date)===month)push({id:'loan:receipt:'+p.id,date:p.date,title:'Thu hồi: '+l.borrower,amount:p.amount+(p.interest??0),interestReceived:p.interest,kind:'actual-in',source:'receivable',target:'calendar',addToExpected:false,detail:p.interest?'Gốc '+money(p.amount)+' · Lãi '+money(p.interest):'Thu hồi gốc, không phải thu nhập.'});
 }
 for(const t of data.transfers??[]){
  if(monthKey(t.date)!==month)continue;
  push({id:'transfer:'+t.id,date:t.date,title:t.from+' → '+t.to+' · '+money(t.amount),amount:t.fee,kind:t.fee?'actual-out':'completed',
   source:'transfer',target:'calendar',addToExpected:false,detail:t.fee?'Phí chuyển tiền: '+money(t.fee):'Chuyển nội bộ · Tổng số dư không đổi'});
 }
 for(const t of data.transactions){
  if(monthKey(t.date)!==month)continue;
  push({id:'actual:transaction:'+t.id,date:t.date,title:t.refundOf?'Hoàn tiền · '+t.category:t.category,refundOf:t.refundOf,cardId:t.cardId,amount:t.amount,kind:t.type==='income'?'actual-in':'actual-out',
   source:'transaction',target:'transactions',addToExpected:false,detail:t.cardId?'Thẻ tín dụng · Không đổi tiền mặt':t.note||'Giao dịch thu/chi đã ghi.'});
 }
 for(const p of data.payments){
  if(monthKey(p.date)!==month)continue;
  const debt=data.debts.find(d=>d.id===p.debtId);
  push({id:'actual:payment:'+p.id,date:p.date,title:'Đã trả nợ: '+(debt?.name||'Khoản nợ'),
   amount:p.principal+p.interest+p.fee,kind:'actual-out',source:'payment',target:'debts',addToExpected:false,
   detail:(debt?'Lãi suất hiện tại: '+annualLabel(debt)+' · ':'')+'Gốc '+p.principal.toLocaleString('vi-VN')+' · Lãi '+p.interest.toLocaleString('vi-VN')+
          ' · Phí '+p.fee.toLocaleString('vi-VN')+'. Kỳ '+(p.period||monthKey(p.date))});
 }
 for(const e of data.phuongEntries||[]){
  if(monthKey(e.date)!==month)continue;
  const group=(data.phuongGroups||[]).find(g=>g.id===e.groupId);
  push({id:'actual:phuong:'+e.id,date:e.date,title:(e.kind==='payout'?'Đã lĩnh':e.kind==='fee'?'Phí phường':'Đã góp')+': '+(group?.name||'Dây phường'),
   amount:e.amount,kind:e.kind==='payout'?'actual-in':'actual-out',source:'phuong-entry',target:'phuong',
   addToExpected:false,detail:'Giao dịch thực tế đã ghi, không được cộng lại từ lịch dự kiến.'});
 }
 const priority:Record<CalendarCategory,number>={'planned-out':0,'planned-in':1,'rollover':2,'actual-out':3,'actual-in':4,'completed':5};
 return events.sort((a,b)=>a.date.localeCompare(b.date)||priority[a.kind]-priority[b.kind]||a.id.localeCompare(b.id));
}
export interface DayCashSummary{
 plannedOut:number;plannedIn:number;actualOut:number;actualIn:number;
 livingExpense:number;debtPayments:number;phuongExpense:number;phuongIncome:number;otherIncome:number;
}
export function calendarTotals(events:CalendarEvent[]):DayCashSummary{
 const result:DayCashSummary={plannedOut:0,plannedIn:0,actualOut:0,actualIn:0,livingExpense:0,debtPayments:0,phuongExpense:0,phuongIncome:0,otherIncome:0};
 for(const e of events){
  if(e.kind==='planned-out'&&e.addToExpected)result.plannedOut+=e.amount;
  if(e.kind==='planned-in'&&e.addToExpected)result.plannedIn+=e.amount;
  if(!e.cardId&&e.kind==='actual-out')result.actualOut+=e.amount;
  if(!e.cardId&&e.kind==='actual-in')result.actualIn+=e.amount;
  if((e.source==='transaction'||e.source==='transfer')&&e.kind==='actual-out')result.livingExpense+=e.amount;
  if(e.refundOf)result.livingExpense-=e.amount;
  else if(e.kind==='actual-in')result.otherIncome+=e.source==='transaction'?e.amount:(e.interestReceived??0);
  if(e.source==='payment')result.debtPayments+=e.amount;
  if(e.source==='phuong-entry'&&e.kind==='actual-out')result.phuongExpense+=e.amount;
  if(e.source==='phuong-entry'&&e.kind==='actual-in')result.phuongIncome+=e.amount;
 }
 return result;
}
export function calendarDays(month:string){
 const [year,m]=month.split('-').map(Number);
 if(!Number.isInteger(year)||!Number.isInteger(m)||m<1||m>12)return [];
 const length=new Date(Date.UTC(year,m,0)).getUTCDate();
 const before=(new Date(Date.UTC(year,m-1,1)).getUTCDay()+6)%7;
 return [...Array<null>(before).fill(null),...Array.from({length},(_,i)=>month+'-'+String(i+1).padStart(2,'0'))] as (string|null)[];
}
export function calendarTodaysEvents(data:FinanceData,asOf=localISO()){
 return financeCalendarEvents(data,monthKey(asOf),asOf).filter(e=>e.date===asOf);
}