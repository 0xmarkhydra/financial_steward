import { describe, expect, it, vi } from 'vitest';
import { exportData, parseData } from './storage';
import { EMPTY_DATA } from './types';
import type { FinanceData } from './types';

const legacy = () => ({
  version: 1,
  debts: [{ id: 'd', name: 'Nợ', lender: '', kind: 'bank', original: 100, balance: 100, apr: 0, minimum: 0, dueDay: 1, createdAt: '2026-01-01', note: '' }],
  transactions: [], payments: [], budgets: [],
  preferences: { monthlyIncome: 1, essentials: 0, reserve: 0, strategy: 'avalanche' },
});

const current = (): FinanceData => ({
  ...structuredClone(EMPTY_DATA),
  debts: [{ id: 'd', name: 'Nợ mới', lender: '', kind: 'bank', original: 100, balance: 100, apr: 0, minimum: 0, dueDay: 1, createdAt: '2026-01-01', note: '' }],
  cashOpening: { date: '2026-02-01', amount: 200 },
  receivables: [{ id: 'r', borrower: 'A', amount: 100, date: '2026-02-01', note: '', receipts: [{ id: 'rp', amount: 20, date: '2026-02-02' }] }],
  cashPlans: [{ id: 'c', title: 'Điện', direction: 'out', amount: 20, dueDate: '2026-03-01', status: 'planned', note: '' }],
  rollovers: [{ id: 'roll', debtId: 'd', kind: 'loan', dueDate: '2026-03-01', amount: 20, fee: 0, funding: 'own', status: 'planned', completedAt: '', note: '' }],
  phuongGroups: [{ id: 'g', name: 'Hụi', organizer: '', role: 'member', contribution: 10, cycle: 'monthly', startDate: '2026-01-01', rounds: 2, status: 'active', note: '' }],
  phuongEntries: [{ id: 'e', groupId: 'g', date: '2026-01-01', round: 1, kind: 'contribution', amount: 10, note: '' }],
  agentChat: [{ id: 'm', role: 'user', content: 'Xin chào', createdAt: '2026-01-01' }],
});

async function exported(data:FinanceData) {
  const anchor = { href: '', download: '', click() {} };
  vi.stubGlobal('document', { createElement: () => anchor });
  try { exportData(data); return await (await fetch(anchor.href)).json(); }
  finally { URL.revokeObjectURL(anchor.href); vi.unstubAllGlobals(); }
}

describe('legacy backup import', () => {
  it('keeps a flat monthly fee through export and rejects conflicting totals', async () => {
    const data = current();
    data.debts[0] = {...data.debts[0], repaymentType:'installment', minimum:60,
      fixedPlan:{months:2,lastPayment:50,periodicFee:5,fees:10,estimatedAnnualRate:0}};
    const backup = await exported(data);
    expect(parseData(backup,current()).debts[0].fixedPlan).toEqual(data.debts[0].fixedPlan);
    backup.finance.debts[0].fixedPlan.periodicFee = 4;
    expect(() => parseData(backup,current())).toThrow();
  });
  it('exports omitted server fields explicitly and restores their empty values', async () => {
    const serverData: FinanceData = {
      version: 1, debts: [], transactions: [], payments: [], budgets: [],
      preferences: { monthlyIncome: 0, essentials: 0, reserve: 0, strategy: 'avalanche' },
    };
    const backup = await exported(serverData);
    expect(backup).toMatchObject({ format: 'financial-steward-finance', version: 2, finance: { cashOpening: null, receivables: [], rollovers: [], phuongGroups: [], phuongEntries: [], agentChat: [], cashPlans: [] } });
    // The v1 parser rejects the envelope before reading any finance data.
    expect(() => parseData(backup)).toThrow();
    const restored = parseData(backup, current());
    expect(restored.cashOpening).toBeUndefined();
    expect(restored.receivables).toEqual([]);
    expect(restored.cashPlans).toEqual([]);
    expect(restored.phuongGroups).toEqual([]);
    expect(restored.phuongEntries).toEqual([]);
    expect(restored.agentChat).toEqual([]);
    expect(restored.rollovers).toEqual([]);
    expect(JSON.parse(JSON.stringify(restored))).not.toHaveProperty('cashOpening');
  });

  it('round-trips nonempty records and opening balance in the versioned envelope', async () => {
    const before = current();
    before.walletOpenings=[{name:"Bank",date:"2026-02-01",amount:52}];
    before.transfers=[{id:'transfer1',date:'2026-02-01',amount:50,fee:2,from:'Bank',to:'Ví'}];
    const backup = await exported(before);
    expect(() => parseData(backup)).toThrow();
    expect(parseData(backup, before)).toEqual(before);
    delete backup.finance.transfers;
    expect(()=>parseData(backup,before)).toThrow(/thiếu chuyển nội bộ/);
  });

  it('restores a v2 snapshot even after an existing record gains an optional field', async () => {
    const backup = await exported(current());
    const later = current();
    later.debts[0].interestExpected = 5;
    expect(parseData(backup, later).debts[0].interestExpected).toBeUndefined();
  });

  it('rejects v2 restore when current data contains an unknown top-level field', () => {
    const source = current();
    const before = { ...current(), futureSensitiveField: 'preserve' };
    const snapshot = structuredClone(before);
    const backup = { format: 'financial-steward-finance', version: 2, finance: source };
    expect(() => parseData(backup, before)).toThrow(/dữ liệu hiện tại.*không hỗ trợ/i);
    expect(before).toEqual(snapshot);
  });

  it('rejects v1 restore when current deleted records contain unknown nested fields', () => {
    const source = current();
    const before = { ...current(), debts: [{ ...source.debts[0], balance: 99.5, futureSensitiveField: 'preserve' }] };
    const snapshot = structuredClone(before);
    const backup = { ...source, debts: [], rollovers: [] };
    expect(() => parseData(backup, before)).toThrow(/dữ liệu hiện tại.*không hỗ trợ/i);
    expect(before).toEqual(snapshot);
  });

  it('allows v2 restore over known invalid current money without unknown fields', () => {
    const source = current();
    const before = { ...current(), debts: [{ ...source.debts[0], balance: 99.5 }] };
    const backup = { format: 'financial-steward-finance', version: 2, finance: source };
    expect(parseData(backup, before).debts[0].balance).toBe(100);
  });

  it('rejects an unknown nested field in a v2 snapshot', () => {
    const before = current();
    const backup = { format: 'financial-steward-finance', version: 2, finance: { ...before, debts: [{ ...before.debts[0], futureProperty: 1 }] } };
    expect(() => parseData(backup, before)).toThrow(/không hỗ trợ/);
  });

  it('rejects fractional money in a v2 snapshot', () => {
    const before = current();
    const backup = { format: 'financial-steward-finance', version: 2, finance: { ...before, debts: [{ ...before.debts[0], balance: 99.5 }] } };
    expect(() => parseData(backup, before)).toThrow(/số tiền phải là số nguyên/);
  });

  it('preserves malformed null array values in exports instead of erasing them', async () => {
    const backup = await exported({ ...structuredClone(EMPTY_DATA), cashPlans: null } as unknown as FinanceData);
    expect(backup.finance.cashPlans).toBeNull();
    expect(() => parseData(backup, current())).toThrow();
  });

  it('rejects malformed envelopes and legacy null cash opening without changing data', () => {
    const before = current();
    const snapshot = structuredClone(before);
    expect(() => parseData({ format: 'financial-steward-finance', version: 2, finance: { ...before, cashOpening: null }, extra: [] }, before)).toThrow();
    expect(() => parseData({ format: 'financial-steward-finance', version: 2, finance: { ...legacy(), cashOpening: null } }, before)).toThrow();
    expect(() => parseData({ ...before, cashOpening: null }, before)).toThrow();
    expect(before).toEqual(snapshot);
  });

  it('rejects a legacy file that would mix cash opening and linked plans from another snapshot', () => {
    const before = current();
    before.transactions = [{ id: 't', type: 'income', amount: 200, category: 'Thu', date: '2026-02-02', note: '' }];
    before.cashPlans![0] = { ...before.cashPlans![0], status: 'completed', completedAt: '2026-02-02', linkedTransactionId: 't' };
    const snapshot = structuredClone(before);
    expect(() => parseData(legacy(), before)).toThrow(/không thay đổi/i);
    expect(before).toEqual(snapshot);
  });

  it.each(['cashOpening', 'receivables', 'cashPlans', 'rollovers', 'phuongGroups', 'phuongEntries', 'agentChat'])(
    'rejects a file missing nonempty %s', field => {
      const before = current();
      const input: Record<string, unknown> = { ...before, ...legacy() };
      delete input[field];
      expect(() => parseData(input, before)).toThrow(/không thay đổi/i);
    },
  );

  it('accepts a legacy file when omitted fields are empty', () => {
    const restored = parseData(legacy(), structuredClone(EMPTY_DATA));
    expect(restored.debts[0].name).toBe('Nợ');
    expect(restored.cashPlans).toEqual([]);
    expect(restored.receivables).toEqual([]);
  });

  it('rejects a backup whose debt balance does not reconcile with payments', () => {
    const before = structuredClone(EMPTY_DATA);
    const snapshot = structuredClone(before);
    const backup = legacy();
    backup.debts[0].balance = 50;
    expect(() => parseData(backup, before)).toThrow(/dư nợ/i);
    expect(before).toEqual(snapshot);
  });

  it('rejects an import whose UTF-8 state request exceeds the server limit', () => {
    const before = structuredClone(EMPTY_DATA);
    const backup = {
      ...legacy(),
      transactions: Array.from({ length: 2400 }, (_, i) => ({
        id: `t${i}`, type: 'income', amount: 1, category: 'Thu', date: '2026-02-01', note: 'ế'.repeat(600),
      })),
    };
    expect(() => parseData(backup, before)).toThrow(/dung lượng/i);
    expect(before).toEqual(EMPTY_DATA);
  });

  it('accepts reconciled debt histories with the server’s one-unit tolerance', () => {
    const before = structuredClone(EMPTY_DATA);
    const backup = {
      ...legacy(),
      debts: [{ ...legacy().debts[0], balance: 69 }, { ...legacy().debts[0], id: 'd2', original: 200, balance: 150 }],
      payments: [
        { id: 'p1', debtId: 'd', date: '2026-02-01', principal: 30, interest: 1, fee: 0, note: '' },
        { id: 'p2', debtId: 'd2', date: '2026-02-01', principal: 50, interest: 0, fee: 0, note: '' },
      ],
    };
    expect(parseData(backup, before).payments).toEqual(backup.payments);
    backup.debts[0].balance = 68;
    expect(() => parseData(backup, before)).toThrow(/dư nợ/i);
  });

  it('does not apply the import-only reconciliation rule to local data reads', () => {
    const data = legacy();
    data.debts[0].balance = 50;
    expect(parseData(data).debts[0].balance).toBe(50);
  });

  it('accepts an import with multibyte text below the request limit', () => {
    const backup = {
      ...legacy(),
      transactions: Array.from({ length: 100 }, (_, i) => ({
        id: `t${i}`, type: 'income', amount: 1, category: 'Thu', date: '2026-02-01', note: 'ế'.repeat(600),
      })),
    };
    expect(parseData(backup, structuredClone(EMPTY_DATA)).transactions).toHaveLength(100);
  });

  it('applies the request-size limit to versioned finance snapshots', () => {
    const before = current();
    const finance = {
      ...before,
      transactions: Array.from({ length: 2400 }, (_, i) => ({
        id: `t${i}`, type: 'income', amount: 1, category: 'Thu', date: '2026-02-01', note: 'ế'.repeat(600),
      })),
    };
    expect(() => parseData({ format: 'financial-steward-finance', version: 2, finance }, before)).toThrow(/dung lượng/i);
  });

  it('treats a zero opening balance as meaningful existing data', () => {
    const before = { ...structuredClone(EMPTY_DATA), cashOpening: { date: '2026-02-01', amount: 0 } };
    expect(() => parseData(legacy(), before)).toThrow(/không thay đổi/i);
  });

  it('rejects unknown backup fields instead of silently discarding them', () => {
    const before = current();
    expect(() => parseData({ ...before, ...legacy(), reminders: [] }, before)).toThrow(/không hỗ trợ/i);
    expect(() => parseData({ ...before, ...legacy(), futureRecords: [{ id: 'future' }] }, before)).toThrow(/không hỗ trợ/i);
  });

  it('rejects a fractional money amount before it is offered for import', () => {
    const input = { ...legacy(), transactions: [{ id: 't', type: 'income', amount: 100.5, category: 'Thu', date: '2026-02-01', note: '' }] };
    expect(() => parseData(input, structuredClone(EMPTY_DATA))).toThrow();
  });

  it('rejects fractional balances and plans but permits fractional interest rates', () => {
    const backup = legacy();
    expect(() => parseData({ ...backup, debts: [{ ...backup.debts[0], balance: 99.5 }] }, structuredClone(EMPTY_DATA))).toThrow();
    expect(() => parseData({ ...backup, cashPlans: [{ id: 'p', title: 'Điện', direction: 'out', amount: 2.5, dueDate: '2026-03-01', status: 'planned', note: '' }] }, structuredClone(EMPTY_DATA))).toThrow();
    expect(parseData({ ...backup, debts: [{ ...backup.debts[0], apr: 5.5 }] }, structuredClone(EMPTY_DATA)).debts[0].apr).toBe(5.5);
  });

  it('rejects unknown nested fields before it is offered for import', () => {
    const input = { ...legacy(), transactions: [{ id: 't', type: 'income', amount: 100, category: 'Thu', date: '2026-02-01', note: '', futureProperty: 'unknown' }] };
    expect(() => parseData(input, structuredClone(EMPTY_DATA))).toThrow();
  });

  it('keeps savings goals separate from expenses and rejects duplicate names', () => {
    const goal = {id:'g',name:'Du lịch',target:10000000,saved:2500000,dueDate:'2027-12-31'};
    const restored = parseData({...legacy(), savingsGoals:[goal]});
    expect(restored.savingsGoals).toEqual([goal]);
    const cap={category:'Ăn uống',period:'week' as const,limit:1400000};
    expect(parseData({...legacy(),periodBudgets:[cap]}).periodBudgets).toEqual([cap]);
    expect(parseData(legacy())).not.toHaveProperty('periodBudgets');
    expect(()=>parseData({...legacy(),periodBudgets:[{...cap,period:'year'}]})).toThrow();
    expect(()=>parseData({...legacy(),periodBudgets:[cap,cap]})).toThrow();
    expect(restored.transactions).toHaveLength(0);
    expect(() => parseData({...legacy(), savingsGoals:[goal,{...goal,id:'other',name:'du lịch'}]})).toThrow();
  });

  it('restores confirmed zeros and custom categories without accepting corrupt flags or duplicate IDs', () => {
    const data=structuredClone(EMPTY_DATA);
    data.preferences.planConfigured=true;
    const category={id:'a',kind:'expense' as const,name:'Gia đình > Học phí'};
    data.preferences.categories=[category];
    const restore=(preferences:unknown)=>parseData({...data,preferences}, data);
    expect(restore(data.preferences).preferences).toEqual(data.preferences);
    expect(()=>restore({...data.preferences,planConfigured:'false'})).toThrow();
    expect(()=>restore({...data.preferences,categories:[category,category]})).toThrow();
    expect(()=>restore({...data.preferences,categories:[{...category,mergedInto:'b'}]})).toThrow();
  });

  it('keeps default wallet nicknames but rejects account numbers', () => {
    const input = legacy();
    const restore = (defaultWallet:string) => parseData({...input, preferences:{...input.preferences,defaultWallet}}, structuredClone(EMPTY_DATA));
    expect(restore('Tiền mặt').preferences.defaultWallet).toBe('Tiền mặt');
    expect(() => restore('VCB 123456789')).toThrow();
  });

  it('rejects unknown fields in nested loan receipts and preferences', () => {
    const input = legacy();
    expect(() => parseData({ ...input, preferences: { ...input.preferences, futureProperty: 1 } }, structuredClone(EMPTY_DATA))).toThrow();
    expect(() => parseData({ ...input, receivables: [{ id: 'r', borrower: 'A', amount: 100, date: '2026-02-01', note: '', receipts: [{ id: 'x', amount: 20, date: '2026-02-02', futureProperty: 1 }] }] }, structuredClone(EMPTY_DATA))).toThrow();
  });

  it('restores explicit empty fields instead of preserving their old records', () => {
    const before = current();
    const restored = parseData({ ...before, ...legacy(), receivables: [], cashPlans: [] }, before);
    expect(restored.receivables).toEqual([]);
    expect(restored.cashPlans).toEqual([]);
  });

  it('restores present nested records exactly instead of mixing snapshots', () => {
    const before = current();
    const restored = parseData({ ...before, ...legacy(), receivables: [{ id: 'r', borrower: 'A', amount: 100, date: '2026-02-01', note: '', receipts: [] }] }, before);
    expect(restored.receivables?.[0].receipts).toEqual([]);
  });

  it('rejects a partial matching record without mutating current data', () => {
    const before = current();
    before.debts[0].installments = [{ date: '2026-02-01', principal: 100, interest: 0, fee: 0 }];
    const snapshot = structuredClone(before);
    expect(() => parseData({ ...before, ...legacy() }, before)).toThrow(/thiếu thông tin/);
    expect(before).toEqual(snapshot);
  });

  it('rejects omitted fields on matching nested payout plans', () => {
    const before = current();
    before.phuongGroups![0].payoutPlans = [{ shareIndex: 1, round: 1, expectedNet: 20, coversRound: true }];
    const group = { ...before.phuongGroups![0], payoutPlans: [{ shareIndex: 1, round: 1, expectedNet: 20 }] };
    expect(() => parseData({ ...before, ...legacy(), phuongGroups: [group] }, before)).toThrow(/thiếu thông tin/);
  });

  it('allows replacing an entire record or an explicitly present value', () => {
    const before = current();
    before.rollovers = [];
    before.debts[0].interestExpected = 5;
    expect(parseData({ ...before, ...legacy(), debts: [] }, before).debts).toEqual([]);
    const incoming = legacy();
    expect(parseData({ ...before, ...incoming, debts: [{ ...incoming.debts[0], interestExpected: 0 }] }, before).debts[0].interestExpected).toBe(0);
  });

  it('rejects incompatible preserved references and malformed backup data', () => {
    const before = current();
    expect(() => parseData({ ...before, ...legacy(), debts: [] }, before)).toThrow();
    expect(() => parseData({ ...before, ...legacy(), cashPlans: null }, before)).toThrow();
    expect(() => parseData({ version: 1 }, current())).toThrow();
  });
});
