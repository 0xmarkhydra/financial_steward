export type EntryType = 'income' | 'expense';
export type DebtKind = 'bank' | 'card' | 'personal' | 'installment' | 'other';
export type Strategy = 'avalanche' | 'snowball';
export interface Installment {date:string;principal:number;interest:number;fee:number;}
export interface PayoffTerms {percent:number;verified:boolean;source:string;}
export type DebtOrigin = 'opening_spent' | 'opening_remaining' | 'new_cash' | 'non_cash';
export type RepaymentType = 'interest_only' | 'installment' | 'flexible';
export interface CashOpening { date:string; amount:number; }
export type CardPaymentMethod = 'minimum' | 'rollover';
export interface CardStatement { period:string; dueDate:string; overdueDate?:string; statementBalance:number; minimumDue:number; method:CardPaymentMethod; rolloverFee?:number; }
export interface Debt {wallet?:string; interestFree?:boolean; fixedPlan?:{priorPaid?:{principal:number;interest:number;fee:number};months:number;lastPayment:number;fees:number;periodicFee?:number;estimatedAnnualRate:number;firstDueDate?:string}; cardStatements?:CardStatement[]; origin?:DebtOrigin; cashReceived?:number; repaymentType?:RepaymentType; installments?:Installment[]; payoffTerms?:PayoffTerms; id: string; name: string; lender: string; kind: DebtKind; original: number; balance: number; apr: number; minimum: number; dueDay: number; interestDueDay?: number; interestExpected?: number; createdAt: string; note: string; }
export type SpendingNeed = 'essential' | 'flexible';
export type SpendingTrigger = 'planned' | 'impulse' | 'promotion' | 'emotion' | 'social';
export interface Transaction {originalCurrency?:string;originalAmount?:string;cardId?:string;wallet?:string; refundOf?:string; id: string; type: EntryType; amount: number; category: string; date: string; note: string; need?: SpendingNeed; trigger?: SpendingTrigger; }
export interface Payment {wallet?:string; cardMethod?:CardPaymentMethod; id: string; debtId: string; date: string; period?: string; principal: number; interest: number; fee: number; note: string; }
export interface Budget { category: string; limit: number; }
export interface Preferences {
  planConfigured?:boolean;
  categories?:{id:string;kind:EntryType;name:string;archived?:boolean;mergedInto?:string}[];
  expenseAliases?:{name:string;group:string}[]; defaultWallet?:string; monthlyIncome: number; essentials: number; reserve: number; strategy: Strategy; }
export interface Rollover { id:string; debtId:string; kind:'card'|'loan'; dueDate:string; amount:number; fee:number; funding:'own'|'bank_transfer'|'refinance'|'other'; status:'planned'|'completed'|'cancelled'; completedAt:string; note:string; }
export type PhuongCycle = 'daily' | 'weekly' | 'monthly';
export interface PhuongPayoutPlan {shareIndex:number;round:number;expectedNet?:number;expectedIncrement?:number;expectedWithheld?:number;coversRound?:boolean;}
export interface PhuongGroup { id:string; name:string; organizer:string; role:'member'|'organizer'; contribution:number; cycle:PhuongCycle; intervalDays?:number; intervalMonths?:number; shareCount?:number; anchorRound?:number; monthlyDays?:number[]; payoutPlans?:PhuongPayoutPlan[]; startDate:string; rounds:number; payoutRound?:number; payoutExpected?:number; status:'active'|'completed'|'paused'|'draft'; note:string; }
export interface PhuongEntry {wallet?:string; id:string; groupId:string; date:string; round:number; shareIndex?:number; postPayoutIncrement?:number; withheldContribution?:number; coversRound?:boolean; kind:'contribution'|'payout'|'fee'; amount:number; note:string; }
export interface AgentMessage {id:string; role:'user'|'assistant';content:string;createdAt:string;}
export interface CashPlan {id:string;seriesId?:string;title:string;direction:'in'|'out';amount:number;dueDate:string;status:'planned'|'completed'|'cancelled';note:string;completedAt?:string;linkedTransactionId?:string;}
export interface Receivable {billId?:string;cardId?:string;wallet?:string;id:string;borrower:string;amount:number;date:string;dueDate?:string;note:string;receipts:{wallet?:string;id:string;amount:number;interest?:number;date:string}[];}
export interface Transfer {id:string;date:string;from:string;to:string;amount:number;fee:number;}
export interface FinanceData {savingsGoals?:{id:string;name:string;target:number;saved:number;dueDate?:string}[]; walletOpenings?:(CashOpening & {name:string})[]; transfers?:Transfer[]; cashOpening?:CashOpening; receivables?:Receivable[]; version: 1; debts: Debt[]; transactions: Transaction[]; payments: Payment[]; budgets: Budget[]; periodBudgets?:(Budget & {period:"day"|"week"})[]; preferences: Preferences; rollovers?:Rollover[]; phuongGroups?:PhuongGroup[]; phuongEntries?:PhuongEntry[]; agentChat?:AgentMessage[]; cashPlans?:CashPlan[]; }
export const EXPENSE_CATEGORIES = ['Ăn uống','Nhà ở','Đi lại','Mua sắm','Sức khỏe','Gia đình','Học tập','Giải trí','Hóa đơn','Khác'];
export const INCOME_CATEGORIES = ['Lương','Kinh doanh','Dự án','Đầu tư','Thưởng','Khác'];
export const EMPTY_DATA: FinanceData = { version: 1, walletOpenings:[], transfers: [], debts: [], transactions: [], payments: [], budgets: [], receivables:[], phuongGroups:[], phuongEntries:[], agentChat:[], cashPlans:[], preferences: {monthlyIncome: 0, essentials: 0, reserve: 0, strategy: 'avalanche'} };
export const DEBT_KINDS: Record<DebtKind,string> = {bank:'Vay ngân hàng',card:'Thẻ tín dụng',personal:'Vay cá nhân',installment:'Trả góp',other:'Khoản khác'};