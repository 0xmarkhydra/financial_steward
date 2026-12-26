import type { FinanceData, Debt, Transaction, Payment, Budget, Preferences, Rollover, PhuongGroup, PhuongEntry, AgentMessage, CashPlan, Receivable, Transfer } from './types';
import { priorMatches } from './finance';
import { EMPTY_DATA, DEBT_KINDS } from './types';
export const STORAGE_KEY = 'financial-steward-v1';
const obj=(x:unknown): x is Record<string,unknown>=>typeof x==='object'&&x!==null&&!Array.isArray(x);
const str=(x:unknown,max=300): x is string=>typeof x==='string'&&x.length<=max;
const num=(x:unknown): x is number=>typeof x==='number'&&Number.isFinite(x)&&x>=0&&x<=1e15;
const id=(x:unknown)=>str(x,100)&&Boolean(x);
const date=(x:unknown): x is string=>{if(!str(x,10)||!/^\d{4}-\d{2}-\d{2}$/.test(x))return false;const [y,m,d]=x.split('-').map(Number);const parsed=new Date(Date.UTC(y,m-1,d));return parsed.getUTCFullYear()===y&&parsed.getUTCMonth()===m-1&&parsed.getUTCDate()===d;};
function validInstallments(d:Record<string,unknown>):boolean {
 const rows=d.installments;
 const plan=d.fixedPlan;
 if(d.interestFree!==undefined && (typeof d.interestFree!=='boolean'||(d.interestFree&&(d.apr!==0||d.interestExpected||d.interestDueDay||d.repaymentType==='interest_only'))))return false;
 if(plan!==undefined){
   if(!obj(plan)||rows!==undefined||d.kind==='card'||d.repaymentType!=='installment'||!num(d.original)||!d.original||!num(d.minimum)||!d.minimum||
     !num(plan.months)||!Number.isInteger(plan.months)||plan.months<1||plan.months>600||!num(plan.lastPayment)||!plan.lastPayment||
     !num(plan.fees)||!num(plan.estimatedAnnualRate)||!Number.isInteger(plan.lastPayment)||!Number.isInteger(plan.fees))return false;
   const fee=plan.periodicFee;
   if(fee!==undefined&&(!num(fee)||!Number.isInteger(fee)||fee>=Math.min(d.minimum,plan.lastPayment)||(fee>0&&fee*plan.months!==plan.fees)))return false;
   const prior=plan.priorPaid;
   let principal=d.original;
   if(prior!==undefined){
     if(!obj(prior)||!plan.firstDueDate||!num(prior.principal)||!num(prior.interest)||!num(prior.fee)||
       ![prior.principal,prior.interest,prior.fee].every(Number.isSafeInteger))return false;
     principal-=prior.principal;
     if(principal<=0||principal<Number(d.balance))return false;
   }
   const sum=(plan.months-1)*d.minimum+plan.lastPayment;
   if(!Number.isSafeInteger(sum)||sum-plan.fees<principal||(d.interestFree&&sum-plan.fees!==principal))return false;
   if(plan.firstDueDate!==undefined){
     if(!date(plan.firstDueDate)||plan.firstDueDate<String(d.createdAt))return false;
     const [year,month,day]=plan.firstDueDate.split('-').map(Number);
     if(day!==Math.min(Number(d.dueDay),new Date(Date.UTC(year,month,0)).getUTCDate()))return false;
   }
 }
 if(rows!==undefined){
   if(!Array.isArray(rows)||rows.length<1||rows.length>600)return false;
   let prev=String(d.createdAt),sum=0;
   for(const row of rows){if(!obj(row)||!date(row.date)||row.date<=prev||!num(row.principal)||!num(row.interest)||!num(row.fee)||![row.principal,row.interest,row.fee].every(Number.isInteger)||row.principal+row.interest+row.fee<=0)return false;prev=row.date;sum+=row.principal;}
   if(sum!==d.original)return false;
 }
 const terms=d.payoffTerms;
 return terms===undefined||(obj(terms)&&num(terms.percent)&&terms.percent<=100&&typeof terms.verified==='boolean'&&str(terms.source,2000)&&!!terms.source.trim());
}
function validCardStatements(d:Record<string,unknown>):boolean {
 const rows=d.cardStatements;
 if(rows===undefined)return true;
 if(!Array.isArray(rows)||rows.length>600||(rows.length>0&&d.kind!=='card'))return false;
 const seen=new Set<string>();
 for(const s of rows){
   if(!obj(s)||!str(s.period,7)||!date(s.period+'-01')||seen.has(s.period)||!date(s.dueDate)||s.dueDate.slice(0,7)!==s.period||
      (s.overdueDate!==undefined&&(!date(s.overdueDate)||s.overdueDate<s.dueDate))||
      !num(s.statementBalance)||!num(s.minimumDue)||!Number.isInteger(s.statementBalance)||!Number.isInteger(s.minimumDue)||s.minimumDue>s.statementBalance||
      (s.method!=='minimum'&&s.method!=='rollover')||
      (s.rolloverFee!==undefined&&(!num(s.rolloverFee)||!Number.isInteger(s.rolloverFee)))||(s.method==='minimum'&&!!s.rolloverFee))return false;
   seen.add(s.period);
 }
 return true;
}
function validDebt(d:unknown): d is Debt {
  return obj(d)&&id(d.id)&&str(d.name,140)&&str(d.lender,140)&&typeof d.kind==='string'&&d.kind in DEBT_KINDS&&num(d.original)&&num(d.balance)&&(d.kind==='card'||d.balance<=d.original)&&num(d.apr)&&d.apr<=1000&&num(d.minimum)&&(d.interestExpected===undefined||num(d.interestExpected))&&(d.interestDueDay===undefined||(typeof d.interestDueDay==='number'&&Number.isInteger(d.interestDueDay)&&d.interestDueDay>=1&&d.interestDueDay<=31))&&typeof d.dueDay==='number'&&Number.isInteger(d.dueDay)&&(d.dueDay>=1||(d.dueDay===0&&d.repaymentType==='flexible'&&d.minimum===0&&d.kind!=='card'&&d.kind!=='installment'&&!d.installments))&&d.dueDay<=31&&date(d.createdAt)&&str(d.note,2000)&&validInstallments(d)&&validCardStatements(d)&&(d.origin===undefined||['opening_spent','opening_remaining','new_cash','non_cash'].includes(String(d.origin)))&&(d.repaymentType===undefined||['interest_only','installment','flexible'].includes(String(d.repaymentType)))&&(d.origin==='new_cash'?(num(d.cashReceived)&&Number.isInteger(d.cashReceived)&&d.cashReceived>0&&d.cashReceived<=d.original):(d.cashReceived===undefined||d.cashReceived===0));
}
function validTransfer(t:unknown):t is Transfer {
 const account=(v:unknown):v is string=>str(v,140)&&v.length>0&&v.trim().split(/\s+/).join(' ')===v&&new TextEncoder().encode(v).length<=140&&!v.includes('\0');
 return obj(t)&&id(t.id)&&date(t.date)&&account(t.from)&&account(t.to)&&t.from.toLowerCase()!==t.to.toLowerCase()
   &&typeof t.amount==='number'&&Number.isSafeInteger(t.amount)&&t.amount>0&&typeof t.fee==='number'&&Number.isSafeInteger(t.fee)&&t.fee>=0&&t.amount+t.fee<=9e15;
}
function validTransaction(t:unknown):t is Transaction {
  return obj(t)&&id(t.id)&&(t.refundOf===undefined||(t.type==='income'&&id(t.refundOf)))&&(t.type==='income'||t.type==='expense')&&num(t.amount)&&t.amount>0&&str(t.category,100)&&date(t.date)&&str(t.note,2000)&&
    ((t.originalCurrency===undefined&&t.originalAmount===undefined)||(!t.refundOf&&typeof t.originalCurrency==='string'&&/^[A-Z]{3,4}$/.test(t.originalCurrency)&&typeof t.originalAmount==='string'&&/^(0|[1-9][0-9]{0,14})(?:[.][0-9]{1,18})?$/.test(t.originalAmount)&&Number(t.originalAmount)>0))&&
    (t.need===undefined||((t.type==='expense'||t.refundOf!==undefined)&&['essential','flexible'].includes(String(t.need))))&&
    (t.trigger===undefined||((t.type==='expense'||t.refundOf!==undefined)&&['planned','impulse','promotion','emotion','social'].includes(String(t.trigger))));
}
function validPayment(p:unknown):p is Payment {
  return obj(p)&&id(p.id)&&id(p.debtId)&&date(p.date)&&(p.period===undefined||(str(p.period,7)&&/^\d{4}-(0[1-9]|1[0-2])$/.test(p.period)))&&num(p.principal)&&num(p.interest)&&num(p.fee)&&p.principal+p.interest+p.fee>0&&str(p.note,2000)&&(p.cardMethod===undefined||(!!p.period&&(p.cardMethod==='minimum'||(p.cardMethod==='rollover'&&p.principal===0&&p.interest===0))));
}
function validBudget(b:unknown):b is Budget {return obj(b)&&str(b.category,100)&&num(b.limit);}
function validPreferences(p:unknown):p is Preferences {return obj(p)&&(p.planConfigured===undefined||typeof p.planConfigured==='boolean')&&num(p.monthlyIncome)&&num(p.essentials)&&num(p.reserve)&&(p.strategy==='avalanche'||p.strategy==='snowball');}
function validRollover(v:unknown):v is Rollover{return obj(v)&&id(v.id)&&id(v.debtId)&&(v.kind==='card'||v.kind==='loan')&&date(v.dueDate)&&num(v.amount)&&v.amount>0&&num(v.fee)&&['own','bank_transfer','refinance','other'].includes(String(v.funding))&&['planned','completed','cancelled'].includes(String(v.status))&&(v.completedAt===''||date(v.completedAt))&&str(v.note,2000);}
function validPhuongGroup(v:unknown):v is PhuongGroup {
 return obj(v)&&id(v.id)&&str(v.name,140)&&Boolean(v.name)&&str(v.organizer,140)&&['member','organizer'].includes(String(v.role))&&num(v.contribution)&&v.contribution>0&&['daily','weekly','monthly'].includes(String(v.cycle))&&(v.intervalDays===undefined||(typeof v.intervalDays==='number'&&Number.isInteger(v.intervalDays)&&v.intervalDays>=1&&v.intervalDays<=3660))&&(v.intervalMonths===undefined||(typeof v.intervalMonths==='number'&&Number.isInteger(v.intervalMonths)&&v.intervalMonths>=1&&v.intervalMonths<=120))&&!(v.intervalDays&&v.intervalMonths)&&(v.shareCount===undefined||(typeof v.shareCount==='number'&&Number.isInteger(v.shareCount)&&v.shareCount>=1&&v.shareCount<=520&&(!v.rounds||v.shareCount<=Number(v.rounds))))&&(date(v.startDate)||(v.status==='draft'&&v.startDate===''))&&typeof v.rounds==='number'&&Number.isInteger(v.rounds)&&v.rounds>=(v.status==='draft'?0:1)&&v.rounds<=520&&(v.payoutRound===undefined||(typeof v.payoutRound==='number'&&Number.isInteger(v.payoutRound)&&v.payoutRound>=1&&(!v.rounds||v.payoutRound<=v.rounds)))&&(v.payoutExpected===undefined||num(v.payoutExpected))&&['active','paused','completed','draft'].includes(String(v.status))&&str(v.note,2000)&&(v.anchorRound===undefined||(typeof v.anchorRound==='number'&&Number.isInteger(v.anchorRound)&&v.anchorRound>=1&&v.anchorRound<=520&&(!v.rounds||v.anchorRound<=v.rounds)))&&(v.monthlyDays===undefined||(Array.isArray(v.monthlyDays)&&v.monthlyDays.length>=1&&v.monthlyDays.length<=28&&!v.intervalDays&&!v.intervalMonths&&v.monthlyDays.every((day,i,a)=>typeof day==='number'&&Number.isInteger(day)&&day>=1&&day<=28&&(i===0||day>a[i-1]))&&(!v.startDate||v.monthlyDays.includes(Number(String(v.startDate).slice(8,10))))))&&(v.payoutPlans===undefined||(Array.isArray(v.payoutPlans)&&!v.payoutRound&&!v.payoutExpected&&new Set(v.payoutPlans.map(p=>p?.shareIndex)).size===v.payoutPlans.length&&v.payoutPlans.every(p=>obj(p)&&typeof p.shareIndex==='number'&&Number.isInteger(p.shareIndex)&&p.shareIndex>=1&&p.shareIndex<=Number(v.shareCount||1)&&typeof p.round==='number'&&Number.isInteger(p.round)&&p.round>=1&&p.round<=520&&(!v.rounds||p.round<=Number(v.rounds))&&(p.expectedNet===undefined||num(p.expectedNet)&&p.expectedNet>0)&&(p.expectedIncrement===undefined||num(p.expectedIncrement))&&(p.expectedWithheld===undefined||num(p.expectedWithheld))&&(p.coversRound===undefined||typeof p.coversRound==='boolean')&&(!p.coversRound||p.expectedNet!==undefined))));
}
function validPhuongEntry(v:unknown):v is PhuongEntry{
 return obj(v)&&id(v.id)&&id(v.groupId)&&date(v.date)&&typeof v.round==='number'&&Number.isInteger(v.round)&&v.round>=1&&v.round<=520&&['contribution','payout','fee'].includes(String(v.kind))&&(v.shareIndex===undefined||(typeof v.shareIndex==='number'&&Number.isInteger(v.shareIndex)&&v.shareIndex>=1))&&(v.postPayoutIncrement===undefined||num(v.postPayoutIncrement))&&(v.withheldContribution===undefined||num(v.withheldContribution))&&(v.coversRound===undefined||typeof v.coversRound==='boolean')&&(v.kind==='payout'||(v.shareIndex===undefined&&v.postPayoutIncrement===undefined&&!v.withheldContribution&&!v.coversRound))&&num(v.amount)&&v.amount>0&&str(v.note,2000);
}
function validAgentMessage(v:unknown):v is AgentMessage{
 return obj(v)&&id(v.id)&&['user','assistant'].includes(String(v.role))&&str(v.content,1200)&&Boolean(v.content)&&date(v.createdAt);
}
function validCashPlan(v:unknown):v is CashPlan {
 return obj(v)&&id(v.id)&&str(v.title,140)&&Boolean(v.title.trim())&&['in','out'].includes(String(v.direction))&&num(v.amount)&&v.amount>0&&date(v.dueDate)&&['planned','completed','cancelled'].includes(String(v.status))&&str(v.note,2000)&&(v.completedAt===undefined||date(v.completedAt))&&(v.seriesId===undefined||id(v.seriesId))&&(v.linkedTransactionId===undefined||id(v.linkedTransactionId));
}
function validReceivable(v:unknown):v is Receivable {
 return obj(v)&&id(v.id)&&str(v.borrower,140)&&!!v.borrower.trim()&&num(v.amount)&&v.amount>0&&date(v.date)&&str(v.note,2000)&&(v.dueDate===undefined||(date(v.dueDate)&&v.dueDate>=v.date))&&Array.isArray(v.receipts)&&v.receipts.length<=10000&&v.receipts.every(p=>obj(p)&&id(p.id)&&num(p.amount)&&Number.isInteger(p.amount)&&(p.interest===undefined||num(p.interest)&&Number.isInteger(p.interest))&&p.amount+(p.interest??0)>0&&date(p.date)&&p.date>=String(v.date))&&v.receipts.reduce((sum,p)=>sum+p.amount,0)<=v.amount;
}
// ponytail: this mirrors the v1 server schema; update it when server fields change.
const backupFields:Record<string,string[]>={
  transfers:['id','date','from','to','amount','fee'],
  walletOpenings:['name','date','amount'],
  savingsGoals:['id','name','target','saved','dueDate'],
  root:['version','savingsGoals','walletOpenings','transfers','cashOpening','receivables','debts','transactions','payments','budgets','periodBudgets','preferences','rollovers','phuongGroups','phuongEntries','agentChat','cashPlans'],
  cashOpening:['date','amount'],receivables:['billId','cardId','wallet','id','borrower','amount','date','dueDate','note','receipts'],receipts:['wallet','id','amount','interest','date'],
  priorPaid:['principal','interest','fee'],
  fixedPlan:['priorPaid','months','lastPayment','fees','periodicFee','estimatedAnnualRate','firstDueDate'],
  debts:['wallet','fixedPlan','interestFree','id','name','lender','kind','original','balance','apr','minimum','dueDay','interestDueDay','interestExpected','createdAt','note','origin','cashReceived','repaymentType','installments','payoffTerms','cardStatements'],
  cardStatements:['period','dueDate','overdueDate','statementBalance','minimumDue','method','rolloverFee'],
  installments:['date','principal','interest','fee'],payoffTerms:['percent','verified','source'],
  transactions:['originalCurrency','originalAmount','cardId','wallet','id','refundOf','type','amount','category','date','note','need','trigger'],payments:['wallet','id','debtId','date','period','principal','interest','fee','note','cardMethod'],
  budgets:['category','limit'],periodBudgets:['category','period','limit'],expenseAliases:['name','group'],categories:['id','kind','name','archived','mergedInto'],preferences:['planConfigured','categories','expenseAliases','defaultWallet','monthlyIncome','essentials','reserve','strategy'],rollovers:['id','debtId','kind','dueDate','amount','fee','funding','status','completedAt','note'],
  phuongGroups:['id','name','organizer','role','contribution','cycle','intervalDays','intervalMonths','shareCount','anchorRound','monthlyDays','payoutPlans','startDate','rounds','payoutRound','payoutExpected','status','note'],
  payoutPlans:['shareIndex','round','expectedNet','expectedIncrement','expectedWithheld','coversRound'],
  phuongEntries:['wallet','id','groupId','shareIndex','postPayoutIncrement','withheldContribution','coversRound','date','round','kind','amount','note'],
  agentChat:['id','role','content','createdAt'],cashPlans:['id','seriesId','title','direction','amount','dueDate','status','note','completedAt','linkedTransactionId'],
};
const moneyFields=new Set(['statementBalance','minimumDue','rolloverFee','amount','original','balance','minimum','interestExpected','cashReceived','principal','interest','fee','limit','monthlyIncome','essentials','reserve','contribution','payoutExpected','expectedNet','expectedIncrement','expectedWithheld','postPayoutIncrement','withheldContribution']);
function backupError(value:unknown,key='root',unknownOnly=false):string {
  if(Array.isArray(value)){
    for(const item of value){const error=Array.isArray(item)&&!unknownOnly?'dữ liệu không hợp lệ':backupError(item,key,unknownOnly);if(error)return error;}
    return '';
  }
  if(!obj(value))return !unknownOnly&&moneyFields.has(key)&&typeof value==='number'&&!Number.isInteger(value)?'số tiền phải là số nguyên':'';
  const allowed=backupFields[key];
  if(!allowed)return 'trường không hỗ trợ';
  for(const [name,item] of Object.entries(value)){
    if(!allowed.includes(name))return 'trường không hỗ trợ';
    const error=backupError(item,name,unknownOnly);if(error)return error;
  }
  return '';
}
function incompleteRecord(next:unknown,previous:unknown):boolean {
  if(!obj(next)||!obj(previous))return false;
  return Object.entries(previous).some(([key,old])=>{
    if(old===undefined)return false;
    if(!Object.hasOwn(next,key)||next[key]===undefined)return true;
    const value=next[key];
    if(obj(old)&&obj(value))return incompleteRecord(value,old);
    if(!Array.isArray(old)||!Array.isArray(value))return false;
    // ponytail: known record keys only; add a stable identity when a new nested array is introduced.
    const identity=key==='budgets'?'category':key==='payoutPlans'?'shareIndex':key==='installments'?'date':key==='cardStatements'?'period':'id';
    const existing=new Map(old.filter(obj).filter(row=>row[identity]!==undefined).map(row=>[row[identity],row]));
    return value.some(row=>obj(row)&&row[identity]!==undefined&&existing.has(row[identity])&&incompleteRecord(row,existing.get(row[identity])));
  });
}
function validateRestored(data:FinanceData):FinanceData {
  const totals=new Map<string,number>();
  for(const payment of data.payments)totals.set(payment.debtId,(totals.get(payment.debtId)||0)+payment.principal);
  for(const t of data.transactions)if(t.cardId)totals.set(t.cardId,(totals.get(t.cardId)||0)+(t.refundOf?t.amount:-t.amount));
  for(const l of data.receivables??[])if(l.cardId)totals.set(l.cardId,(totals.get(l.cardId)||0)-l.amount);
  // ponytail: mirror this server invariant; the server still validates the complete state.
  if(data.debts.some(debt=>Math.abs(debt.balance+(totals.get(debt.id)||0)-debt.original)>(debt.kind==='card'?0:1)))throw new Error('Dư nợ không khớp với lịch sử thanh toán. Không thay đổi dữ liệu.');
  // The server reads at most 4 MiB including the state envelope; 19 digits cover its BIGINT revision.
  if(new TextEncoder().encode(JSON.stringify({data,revision:9e18})).length>4*1024*1024)throw new Error('Bản sao lưu vượt dung lượng máy chủ cho phép. Không thay đổi dữ liệu.');
  return data;
}
export function parseData(input:unknown,current?:FinanceData):FinanceData {
  if(current&&backupError(current,'root',true))throw new Error('Dữ liệu hiện tại có trường không hỗ trợ. Không thay đổi dữ liệu; hãy cập nhật ứng dụng trước khi khôi phục.');
  if(current&&obj(input)&&input.version===2){
    if(input.format!=='financial-steward-finance'||Object.keys(input).some(key=>!['format','version','finance'].includes(key))||!obj(input.finance)||!Object.hasOwn(input.finance,'cashOpening')||!['receivables','rollovers','phuongGroups','phuongEntries','agentChat','cashPlans'].every(key=>Array.isArray((input.finance as Record<string,unknown>)[key])))throw new Error('Bản sao lưu không đầy đủ hoặc không hỗ trợ. Không thay đổi dữ liệu.');
    const error=backupError(input.finance);
    if(error)throw new Error('Bản sao lưu có '+error+'. Không thay đổi dữ liệu; hãy dùng tệp được hỗ trợ.');
    if(current.savingsGoals?.length&&!Array.isArray(input.finance.savingsGoals))throw new Error('Bản sao lưu thiếu mục tiêu tiết kiệm.');
    if(current.periodBudgets?.length&&!Array.isArray(input.finance.periodBudgets))throw new Error('Bản sao lưu thiếu hạn mức ngày hoặc tuần.');
    if(current.walletOpenings?.length&&!Array.isArray(input.finance.walletOpenings))throw new Error('Bản sao lưu thiếu số dư ví.');
    if(current.transfers?.length&&!Array.isArray(input.finance.transfers))throw new Error('Bản sao lưu thiếu chuyển nội bộ. Không thay đổi dữ liệu.');
    const finance={...input.finance};
    if(finance.cashOpening===null)delete finance.cashOpening;
    return validateRestored(parseData(finance));
  }
  if(!obj(input)||input.version!==1||!Array.isArray(input.debts)||!Array.isArray(input.transactions)||!Array.isArray(input.payments)||!Array.isArray(input.budgets)||!validPreferences(input.preferences)) throw new Error('Tệp không đúng định dạng Financial Steward.');
  // ponytail: reject incomplete legacy snapshots; add a versioned format for reminders and explicit deletion.
  if(current){
    const error=backupError(input);
    if(error)throw new Error('Bản sao lưu có '+error+'. Không thay đổi dữ liệu; hãy dùng tệp được hỗ trợ.');
    if(Object.entries(current).some(([key,value])=>(!Object.hasOwn(input,key)||input[key]===undefined)&&value!==undefined&&value!==null&&(!Array.isArray(value)||value.length>0)))throw new Error('Bản sao lưu thiếu nhóm dữ liệu hiện có. Không thay đổi dữ liệu; hãy xuất dữ liệu hiện tại và chuẩn bị bản sao lưu đầy đủ.');
    const merged={...current,...input};
    if(incompleteRecord(merged,current))throw new Error('Bản sao lưu thiếu thông tin trong bản ghi hiện tại. Không thay đổi dữ liệu; hãy xuất dữ liệu hiện tại và chuẩn bị bản sao lưu đầy đủ.');
    return validateRestored(parseData(merged));
  }
  if(input.debts.length>10000||input.transactions.length>100000||input.payments.length>100000||input.budgets.length>1000)throw new Error('Tệp dữ liệu vượt giới hạn.');
  if(!input.debts.every(validDebt)||!input.transactions.every(validTransaction)||!input.payments.every(validPayment)||!input.budgets.every(validBudget))throw new Error('Tệp có dữ liệu không hợp lệ.');
  const debts=input.debts as Debt[];const transactions=input.transactions as Transaction[];const payments=input.payments as Payment[];const budgets=input.budgets as Budget[];
  const uniques=(ids:string[])=>new Set(ids).size===ids.length;
  const transfers=input.transfers===undefined?[]:input.transfers;
  if(!Array.isArray(transfers)||transfers.length>10000||!transfers.every(validTransfer)||!uniques([...transactions,...transfers].map(t=>t.id)))throw new Error('Chuyển nội bộ không hợp lệ.');
  const cards=new Map(debts.filter(d=>d.kind==='card').map(d=>[d.id,d.createdAt]));
  for(const t of transactions)if(t.cardId!==undefined&&(!id(t.cardId)||!cards.has(t.cardId)||t.date<cards.get(t.cardId)!||t.wallet!==undefined||(t.type!=='expense'&&!t.refundOf)))throw new Error('Giao dịch thẻ không hợp lệ.');
  const available=new Map(transactions.filter(t=>t.type==='expense').map(t=>[t.id,{...t}]));
  for(const t of transactions)if(t.refundOf){
    const source=available.get(t.refundOf);
    if(!source||source.cardId!==t.cardId||source.date>t.date||source.amount<t.amount||!Number.isSafeInteger(t.amount)||source.category!==t.category||source.need!==t.need||source.trigger!==t.trigger)throw new Error('Khoản hoàn không khớp giao dịch gốc.');
    source.amount-=t.amount;
  }
  if(!uniques(debts.map(d=>d.id))||!uniques(transactions.map(t=>t.id))||!uniques(payments.map(p=>p.id))||!uniques(budgets.map(b=>b.category)))throw new Error('Tệp có bản ghi trùng lặp.');
  const history=new Map(debts.map(d=>[d.id,[] as Payment[]]));
  for(const p of payments){
    const rows=history.get(p.debtId);
    if(!rows)throw new Error('Có thanh toán không thuộc khoản nợ nào.');
    rows.push(p);
  }
  if(debts.some(d=>!priorMatches(d,history.get(d.id)!)))throw new Error('Gốc, lãi hoặc phí đã trả không khớp lịch cũ.');
  const rollovers=input.rollovers===undefined?[]:input.rollovers;
  if(!Array.isArray(rollovers)||rollovers.length>10000||!rollovers.every(validRollover)||!uniques(rollovers.map(v=>v.id))||rollovers.some(v=>!debts.some(d=>d.id===v.debtId)))throw new Error('Dữ liệu đáo hạn không hợp lệ.');
  const phuongGroups=input.phuongGroups===undefined?[]:input.phuongGroups;
  const phuongEntries=input.phuongEntries===undefined?[]:input.phuongEntries;
  const agentChat=input.agentChat===undefined?[]:input.agentChat;
  if(!Array.isArray(phuongGroups)||phuongGroups.length>500||!phuongGroups.every(validPhuongGroup)||!uniques(phuongGroups.map(g=>g.id)))throw new Error('Dữ liệu dây phường không hợp lệ.');
  if(!Array.isArray(phuongEntries)||phuongEntries.length>20000||!phuongEntries.every(validPhuongEntry)||!uniques(phuongEntries.map(e=>e.id))||phuongEntries.some(e=>!phuongGroups.some(g=>g.id===e.groupId&&g.status!=='draft'&&e.round<=g.rounds&&(e.shareIndex||0)<=(g.shareCount||1)&&(!(g.shareCount&&g.shareCount>1&&e.kind==='payout')||!!e.shareIndex&&e.postPayoutIncrement!==undefined))))throw new Error('Dữ liệu góp/lĩnh phường không hợp lệ.');
  const sharePayouts=phuongEntries.filter(e=>e.kind==='payout'&&(e.shareIndex!==undefined||e.postPayoutIncrement!==undefined)).map(e=>e.groupId+':'+(e.shareIndex||1));
  if(!uniques(sharePayouts))throw new Error('Một suất phường đã được lĩnh nhiều lần.');
  if(!Array.isArray(agentChat)||agentChat.length>150||!agentChat.every(validAgentMessage)||!uniques(agentChat.map(m=>m.id)))throw new Error('Lịch sử hội thoại không hợp lệ.');
  const cashPlans=input.cashPlans===undefined?[]:input.cashPlans;
  if(!Array.isArray(cashPlans)||cashPlans.length>10000||!cashPlans.every(validCashPlan)||!uniques(cashPlans.map(v=>v.id)))throw new Error('Lịch dự kiến thu/chi không hợp lệ.');
  const receivables=input.receivables===undefined?[]:input.receivables;
  if(!Array.isArray(receivables)||receivables.length>10000||!receivables.every(validReceivable)||!uniques(receivables.map(v=>v.id))||!uniques(receivables.flatMap(v=>v.receipts.map(p=>p.id))))throw new Error('Khoản phải thu không hợp lệ.');
  for(const l of receivables)if(l.cardId!==undefined&&(!id(l.cardId)||!cards.has(l.cardId)||l.date<cards.get(l.cardId)!||l.wallet!==undefined))throw new Error('Khoản phải thu qua thẻ không hợp lệ.');
  for(const l of receivables)if(l.billId!==undefined){
    const bill=available.get(l.billId);
    if(!bill||l.date!==bill.date||l.cardId!==bill.cardId||l.wallet!==bill.wallet)throw new Error('Hóa đơn đã chia không khớp khoản phải thu.');
  }
  const goals=input.savingsGoals;
  if(goals!==undefined&&(!Array.isArray(goals)||goals.length>100||!goals.every(g=>obj(g)&&str(g.id,100)&&g.id&&str(g.name,100)&&g.name&&g.name.trim().split(/\s+/).join(' ')===g.name&&num(g.target)&&g.target>0&&Number.isSafeInteger(g.target)&&num(g.saved)&&Number.isSafeInteger(g.saved)&&(g.dueDate===undefined||date(g.dueDate)))||!uniques(goals.map(g=>g.id))||!uniques(goals.map(g=>g.name.toLowerCase()))||goals.reduce((n,g)=>n+g.saved,0)>9e15))throw new Error('Mục tiêu tiết kiệm không hợp lệ.');
  const periodBudgets=input.periodBudgets;
  if(periodBudgets!==undefined&&(!Array.isArray(periodBudgets)||periodBudgets.length>40||!periodBudgets.every(b=>obj(b)&&validBudget(b)&&b.limit>0&&(b.period==='day'||b.period==='week'))||!uniques(periodBudgets.map(b=>b.period+':'+b.category))))throw new Error('Hạn mức ngày hoặc tuần không hợp lệ.');
  const walletOpenings=input.walletOpenings===undefined?[]:input.walletOpenings;
  const validWallet=(w:unknown):w is string=>str(w,140)&&/\p{L}/u.test(w)&&!/\p{Cc}/u.test(w)&&w.trim().split(/\s+/).join(' ')===w&&(w.match(/\p{Nd}/gu)?.length??0)<=4;
  const categories=input.preferences.categories;
  if(categories!==undefined && (!Array.isArray(categories) || categories.length>2000 || categories.some(c=>
    !obj(c) || !id(c.id) || (c.kind!=='expense' && c.kind!=='income') ||
    !str(c.name,100) || !c.name.trim() || new TextEncoder().encode(c.name).length>100 ||
    (c.archived!==undefined && typeof c.archived!=='boolean') ||
    (c.mergedInto!==undefined && (typeof c.mergedInto!=='string' || (c.mergedInto!=='' && !c.archived)))
  ) || !uniques(categories.map(c=>c.id))))throw new Error('Danh mục thu chi không hợp lệ.');
  const aliases=input.preferences.expenseAliases;
  if(aliases!==undefined&&(!Array.isArray(aliases)||aliases.length>50||aliases.some(a=>!obj(a)||!validWallet(a.name)||!str(a.group,100)||!a.group.trim())))throw new Error('Quy tắc phân loại không hợp lệ.');
  if(input.preferences.defaultWallet!==undefined&&!validWallet(input.preferences.defaultWallet))throw new Error('Ví mặc định không hợp lệ.');
  if(!Array.isArray(walletOpenings)||walletOpenings.length>100||!walletOpenings.every(w=>obj(w)&&validWallet(w.name)&&date(w.date)&&typeof w.amount==='number'&&Number.isSafeInteger(w.amount)&&Math.abs(w.amount)<=9e15)||!uniques(walletOpenings.map(w=>w.name.toLowerCase())))throw new Error('Số dư ví không hợp lệ.');
  const walletRows=[...transactions,...payments,...phuongEntries,...debts,...receivables,...receivables.flatMap(l=>l.receipts)];
  if(walletRows.some(r=>r.wallet!==undefined&&!validWallet(r.wallet))||debts.some(d=>d.wallet&&d.origin!=='new_cash'))throw new Error('Ví giao dịch không hợp lệ.');
  const opening=input.cashOpening;
  if(opening!==undefined&&(!obj(opening)||!date(opening.date)||!num(opening.amount)||!Number.isInteger(opening.amount)))throw new Error('Số dư đầu ngày không hợp lệ.');
  return {version:1,...(goals===undefined?{}:{savingsGoals:goals}),...(periodBudgets===undefined?{}:{periodBudgets}),walletOpenings,transfers,receivables,debts,transactions,payments,budgets,preferences:input.preferences as Preferences,rollovers,phuongGroups,phuongEntries,agentChat,cashPlans,cashOpening:opening as FinanceData['cashOpening']};
}
export function loadData():FinanceData {
  try {const raw=localStorage.getItem(STORAGE_KEY);return raw?parseData(JSON.parse(raw)):structuredClone(EMPTY_DATA);}
  catch {return structuredClone(EMPTY_DATA);}
}
export function saveData(data:FinanceData):void {localStorage.setItem(STORAGE_KEY,JSON.stringify(data));}
export function exportData(data:FinanceData):void {
  const finance={...data,walletOpenings:data.walletOpenings??[],transfers:data.transfers??[],cashOpening:data.cashOpening===undefined?null:data.cashOpening,receivables:data.receivables===undefined?[]:data.receivables,rollovers:data.rollovers===undefined?[]:data.rollovers,phuongGroups:data.phuongGroups===undefined?[]:data.phuongGroups,phuongEntries:data.phuongEntries===undefined?[]:data.phuongEntries,agentChat:data.agentChat===undefined?[]:data.agentChat,cashPlans:data.cashPlans===undefined?[]:data.cashPlans};
  const backup={format:'financial-steward-finance',version:2,finance};
  const blob=new Blob([JSON.stringify(backup,null,2)],{type:'application/json'});
  const url=URL.createObjectURL(blob);const a=document.createElement('a');a.href=url;a.download='financial-steward-'+new Date().toISOString().slice(0,10)+'.json';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);
}
