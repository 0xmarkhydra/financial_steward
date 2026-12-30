import 'package:app/main.dart';
import 'package:app/book.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('Dự phòng khoản vay không phải tiền đã chi hoặc hạn đã xác minh', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(360, 780);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    const name = 'FE CREDIT – FlexiMoney';
    final debt = <String,dynamic>{
      'id':'test', 'kind':'bank', 'name':'$name (ngày và mức trả tạm tính)',
      'apr':53, 'original':30000000, 'balance':30000000, 'note':'Chi tiết hợp đồng mẫu',
    };
    h.b.token = 'test';
    h.b.data = {'debts':[debt]};
    h.showEvent(Event('2026-12-21', debt['name'], -1900000, false, 'debts', debt));
    await t.pumpAndSettle();
    expect(find.text(name), findsOneWidget);
    expect(find.text('Dự phòng tạm tính'), findsOneWidget);
    expect(find.text('1.900.000 ₫'), findsOneWidget);
    expect(find.textContaining('53%/năm'), findsOneWidget);
    expect(find.text('Chi tiết hợp đồng mẫu'), findsNothing);
    expect(find.text('Đối chiếu với Cú'), findsOneWidget);
    await t.tap(find.text('Ghi chú'));
    await t.pumpAndSettle();
    expect(find.text('Chi tiết hợp đồng mẫu'), findsOneWidget);
    expect(h.b.items('payments'), isEmpty);
    h.b.token = '';
  });
  testWidgets('Tuần giao năm có hạn kỳ sau; ảnh mới và tải lại sổ không để lại số cũ', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    final b = h.b;
    final december = DateTime(2025, 12, 31), january = DateTime(2026, 1, 1);
    b.data = {
      'debts': [{'id':'d','name':'Khoản vay','dueDay':1,'minimum':200000,
        'balance':1000000,'createdAt':'2025-12-15'}],
      'transactions': <J>[],
    };
    h.week = true;
    h.select(december);
    await t.pumpAndSettle();
    await t.binding.handlePopRoute();
    await t.pumpAndSettle();
    expect(h.on(january).single.value, -200000);
    expect(h.month, isEmpty);
    expect(find.bySemanticsLabel(RegExp('1/1, .*(cần trả|quá hạn) 200.000')), findsOneWidget);
    h.update(() {
      b.items('transactions').add({'date':'2025-12-31','amount':70000,'type':'expense','category':'Ăn'});
      b.revision++;
    });
    await t.pumpAndSettle();
    expect(h.on(december).single.value, -70000);
    h.select(january);
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Đóng'));
    await t.pumpAndSettle();
    expect(h.month.single.value, -200000);
    expect(h.on(december).single.value, -70000);
    h.update(() => b.data = {});
    await t.pumpAndSettle();
    expect(h.month, isEmpty);
    expect(h.on(december), isEmpty);
  });
  testWidgets('Đổi nhóm chi đồng bộ hai lần hoàn, chặn hoàn vượt tiền mua', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['transactions'] = [
      for (final id in ['buy','r1','r2'])
        {'id':id, 'category':'Sách', 'date':iso(h.b.today), 'type':id=='buy'?'expense':'income',
         'amount':id=='buy'?150000:50000, if(id!='buy') 'refundOf':'buy'},
    ];
    Future<void> change(String id, String value) async {
      h.entry(old:h.b.events(h.b.today).firstWhere((e)=>e.raw['id']==id));
      await t.pumpAndSettle();
      await t.enterText(find.byType(TextFormField).first,value);
      await t.ensureVisible(find.text('Lưu'));
      await t.tap(find.text('Lưu'));
      await t.pumpAndSettle();
    }
    await change('buy','Giáo dục');
    expect(h.b.items('transactions').map((t)=>t['category']).toSet(),{'Giáo dục'});
    await change('r2','70000');
    expect(total(h.b.items('transactions').map(spending)),30000);
    await change('r1','90000');
    expect(total(h.b.items('transactions').map(spending)),30000);
  });
  testWidgets('Hủy từ kỳ đã chọn phải xác nhận và giữ kỳ đã thu', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['cashPlans'] = [
      for (var i = 1; i <= 5; i++)
        {'id':'p$i', 'seriesId':i == 5 ? 'other' : 'p1', 'title':'Lương', 'amount':1000000,
         'dueDate':'2027-01-0$i', 'direction':'in','status':i == 3 ? 'completed' : 'planned'},
    ];
    h.showEvent(h.b.events(DateTime(2027,1)).firstWhere((e) => e.raw['id'] == 'p2'));
    await t.pumpAndSettle();
    await t.tap(find.text('Hủy từ kỳ này trở đi'));
    await t.pumpAndSettle();
    expect(find.text('Hủy 2 kỳ dự kiến?'), findsOneWidget);
    expect(h.b.items('cashPlans')[1]['status'], 'planned');
    await t.tap(find.text('Xác nhận hủy'));
    await t.pumpAndSettle();
    expect(h.b.items('cashPlans').map((p)=>p['status']), ['planned','cancelled','completed','cancelled','planned']);
  });
  testWidgets('Ngân sách: sửa đúng nhóm, xóa phải xác nhận, không cộng nhóm con', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['budgets'] = [
      {'category':'Ăn uống','limit':3000000},
      {'category':'Cà phê','limit':500000},
    ];
    h.module('budgets');
    await t.pumpAndSettle();
    expect(find.text('2 nhóm ngân sách'),findsOneWidget);
    await t.tap(find.text('Cà phê').last);
    await t.pumpAndSettle();
    await t.tap(find.text('Sửa hạn mức'));
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextFormField).last,'650000');
    await t.tap(find.text('Lưu'));
    await t.pumpAndSettle();
    expect(h.b.items('budgets').map((v)=>v['limit']),[3000000,650000]);
    for (final cancel in [true,false]) {
      h.manageBudget(h.b.items('budgets').last);
      await t.pumpAndSettle();
      await t.tap(find.text('Xóa ngân sách'));
      await t.pumpAndSettle();
      expect(h.b.items('budgets'),hasLength(2));
      await t.tap(find.text(cancel?'Hủy':'Xác nhận xóa'));
      await t.pumpAndSettle();
    }
    expect(h.b.items('budgets').single['category'],'Ăn uống');
  });
  testWidgets('Hạn mức tuần: tạo tay, tính từ thứ Hai, sửa và xóa không đụng ngân sách tháng', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    final now = h.b.today;
    final monday = DateTime(now.year, now.month, now.day - now.weekday + 1);
    J spend(String id, DateTime day, int amount) =>
        {'id':id,'type':'expense','amount':amount,'category':'Ăn trưa','date':iso(day)};
    h.b.data['budgets'] = [{'category':'Ăn uống','limit':3000000}];
    h.b.data.remove('periodBudgets');
    h.b.data['transactions'] = [
      spend('before', monday.subtract(const Duration(days:1)), 700000),
      spend('today', now, 900000),
    ];
    h.create('budgets');
    await t.pumpAndSettle();
    await t.tap(find.text('Mỗi tháng'));
    await t.pumpAndSettle();
    await t.tap(find.text('Mỗi tuần').last);
    await t.pumpAndSettle();
    await t.enterText(find.byType(TextFormField).first,'Ăn uống');
    await t.enterText(find.byType(TextFormField).last,'1400000');
    await t.tap(find.text('Lưu'));
    await t.pumpAndSettle();
    expect(h.b.items('periodBudgets'), [{'category':'Ăn uống','limit':1400000,'period':'week'}]);
    expect(h.b.items('budgets').single['limit'], 3000000);
    h.module('budgets');
    await t.pumpAndSettle();
    expect(find.text('Còn ${money(500000)}'), findsOneWidget);
    expect(find.text('Tuần này ${money(900000)} / ${money(1400000)}'), findsOneWidget);
    h.close();
    await t.pumpAndSettle();
    h.managePeriodBudget(h.b.items('periodBudgets').single);
    await t.pumpAndSettle();
    await t.tap(find.text('Xóa hạn mức'));
    await t.pumpAndSettle();
    await t.tap(find.text('Xác nhận xóa'));
    await t.pumpAndSettle();
    expect(h.b.data['periodBudgets'], isEmpty);
    expect(h.b.items('budgets'), hasLength(1));
  });
  testWidgets('Ngân sách con giữ trần chung sau chi và hoàn tiền ở nhóm anh em', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['budgets'] = [
      {'category':'Ăn uống','limit':1000000},
      {'category':'Cà phê','limit':500000},
    ];
    final today = iso(h.b.today);
    h.month = [
      Event(today, 'Bữa trưa', -1050000, true, 'transactions',
        {'type':'expense','amount':1050000,'category':'Ăn trưa'}),
      Event(today, 'Hoàn', 100000, true, 'transactions',
        {'type':'income','refundOf':'lunch','amount':100000,'category':'Ăn trưa'}),
    ];
    h.module('budgets');
    await t.pumpAndSettle();
    expect(find.text('Còn ${money(50000)}'), findsNWidgets(2));
    expect(find.text('Riêng nhóm còn ${money(500000)} · Giới hạn bởi Ăn uống'), findsOneWidget);
  });
  test('Ngân sách phân cấp không đoán nơi uống khi thiếu thông tin', () {
    expect(inCategory('Nhà ở', 'Nhà cửa'), isTrue);
    expect(inCategory('Thuê nhà', 'Nhà cửa > Thuê nhà'), isTrue);
    expect(inCategory('Giải trí', 'Hưởng thụ > Vui chơi giải trí'), isTrue);
    expect(inCategory('Du lịch', 'Hưởng thụ'), isTrue);
    expect(inCategory('Du lịch', 'Giải trí'), isFalse);
    expect(inCategory('Ca cao','Đồ uống'), isTrue);
    expect(inCategory('Ăn ngoài > Ca cao','Ăn uống > Ăn ngoài > Đồ uống'), isTrue);
    expect(inCategory('Ăn ngoài > Ca cao','Ăn ngoài>Cacao'), isTrue);
    expect(inCategory('Ca cao','Ăn ngoài > Đồ uống'), isFalse);
    expect(inCategory('Ăn nhà > Ca cao','Ăn ngoài > Đồ uống'), isFalse);
    expect(inCategory('Cacao','Ăn ngoài'), isFalse);
    expect(inCategory('Ăn ngoài > Ca cao','Đồ uống'), isTrue);
    expect(inCategory('Ăn ngoài > Ca cao','Ăn uống'), isTrue);
    expect(inCategory('Đi chợ','Ăn tại nhà'), isTrue);
    expect(inCategory('Đi chợ','Ăn ngoài'), isFalse);
  });
  test('Chuyển giữa hai ví luôn hiện trên lịch, chỉ phí làm giảm số dư', () {
    final book = Book();
    book.data['cashOpening'] = {'date':'2026-10-01', 'amount':5000000};
    book.data['transfers'] = [
      for (final fee in [0, 3000])
        {'id':'t$fee', 'from':'Bank', 'to':'Tiền mặt', 'date':'2026-10-02', 'amount':2000000, 'fee':fee},
    ];
    final events = book.events(DateTime(2026,10));
    expect(events.map((e) => e.displayAmount), [2000000,2000000]);
    expect(total(events.map((e) => e.spent)), 3000);
    expect(book.cash(DateTime(2026,10,2),events), 4997000);
    book.data['walletOpenings'] = [{'name':'BANK', 'date':'2026-10-02', 'amount':5000000}];
    expect(book.walletBalances(DateTime(2026,10,2),events), {'BANK':997000, 'Tiền mặt':null});
    expect(book.walletBalances(DateTime(2026,10,1),events), isEmpty);
    book.data['preferences'] = {'defaultWallet': 'Bank'};
    expect(book.walletBalances(DateTime(2026,10,1),events), {'Bank':null});
    expect(book.walletBalances(DateTime(2026,10,2),events), {'BANK':997000, 'Tiền mặt':null});
  });

  test('Báo cáo chi cộng phí đáo, lãi và phí vay đúng một lần, bỏ gốc', () {
    final fee = debtPaymentEvent({'kind':'card'}, {'date':'2026-12-21','cardMethod':'rollover','fee':670000});
    final loan = debtPaymentEvent({'kind':'bank'}, {'date':'2026-12-21','principal':1000000,'interest':200000,'fee':10000});
    expect(fee.spendingCategory, 'Ngân hàng > Phí đáo thẻ');
    expect(fee.spent + loan.spent, 880000);
    expect(fee.cashValue + loan.cashValue, -1880000);
  });

  test('Chi thẻ và hoàn về thẻ chỉ ảnh hưởng tiền mặt khi trả nợ', () {
    final b = Book();
    b.data['cashOpening'] = {'date':'2026-12-01', 'amount':5000000};
    b.data['transactions'] = [
      {'cardId':'c','type':'expense','category':'Sách','amount':150000,'date':'2026-12-01'},
      {'cardId':'c','type':'income','category':'Sách','refundOf':'buy','amount':50000,'date':'2026-12-02'},
    ];
    b.data['debts'] = [{'id':'c','kind':'card','balance':0,'name':'VCB'}];
    b.data['payments'] = [{'debtId':'c','principal':100000,'date':'2026-12-03'}];
    final events = b.events(DateTime(2026,12));
    expect(total(events.map((e) => e.spent)), 100000);
    expect(total(events.map((e) => e.ledgerValue)), -100000);
    expect(b.cash(DateTime(2026,12,2), events), 5000000);
    expect(b.cash(DateTime(2026,12,3), events), 4900000);
  });

  test('Chia hóa đơn thẻ: nhận lại tiền không phải thu nhập, chỉ trừ ví khi trả thẻ', () {
    final b = Book();
    b.data['cashOpening'] = {'date':'2026-12-01','amount':1000000};
    b.data['debts'] = [{'id':'c','kind':'card','balance':0,'name':'VCB'}];
    b.data['transactions'] = [{'cardId':'c','type':'expense','category':'Ăn tối','amount':200000,'date':'2026-12-01'}];
    b.data['receivables'] = [{'cardId':'c','borrower':'Lan','amount':200000,'date':'2026-12-01',
      'dueDate':'2026-12-20','receipts':[{'amount':50000,'date':'2026-12-02'}]}];
    b.data['payments'] = [{'debtId':'c','principal':400000,'date':'2026-12-03'}];
    final events = b.events(DateTime(2026,12));
    expect(total(events.where((e) => e.done).map((e) => e.ledgerValue)), -200000);
    expect(b.cash(DateTime(2026,12,1), events), 1000000);
    expect(b.cash(DateTime(2026,12,2), events), 1050000);
    expect(b.cash(DateTime(2026,12,3), events), 650000);
    expect(b.cash(DateTime(2026,12,20), events, forecast:true), 800000);
  });

  test('Hoàn tiền tăng số dư, giảm chi và giữ tên khoản chi', () {
    final book = Book();
    book.data['transactions'] = [
      {'id':'a','type':'expense','category':'Giày','date':'2026-10-01','amount':100000},
      {'id':'r','type':'income','refundOf':'a','category':'Giày','date':'2026-10-02','amount':40000},
    ];
    final events = book.events(DateTime(2026, 10));
    expect(events.singleWhere((e) => e.name == 'Hoàn tiền · Giày').value, 40000);
    expect(total(events.map((e) => spending(e.raw))), 60000);
    expect(total(events.map((e) => e.value)), -60000);
  });

  testWidgets('Vay miễn lãi: giữ phí riêng, không cho sửa vượt dư gốc', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    final b = h.b;
    b.data['debts'] = [
      {'id':'a','name':'An','kind':'personal','createdAt':iso(b.today),'dueDay':0,
       'balance':100000,'original':500000,'interestFree':true,'repaymentType':'flexible'},
    ];
    b.data['payments'] = [
      {'id':'p','debtId':'a','principal':400000,'fee':5000,'date':iso(b.today)},
    ];
    for (final principal in ['600000','500000']) {
      h.showEvent(b.events(b.today).singleWhere((e) => e.kind=='payments'));
      await t.pumpAndSettle();
      expect(find.text('Không tính lãi · 0%/năm'),findsOneWidget);
      await t.tap(find.text('Sửa lần trả'));
      await t.pumpAndSettle();
      expect(find.byType(TextFormField),findsNWidgets(2));
      await t.enterText(find.byType(TextFormField).first,principal);
      await t.ensureVisible(find.text('Lưu'));
      await t.tap(find.text('Lưu'));
      await t.pumpAndSettle();
      expect(b.items('debts').single['balance'],principal=='600000'?100000:0);
      expect(b.items('payments').single['fee'],5000);
    }
  });

  testWidgets('Trả thẻ: sửa gốc, giữ kỳ và ví, xác nhận xóa chỉ hoàn gốc', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    Future<void> tap(String label) async {
      final button = find.text(label).last;
      await t.ensureVisible(button);
      await t.tap(button);
      await t.pumpAndSettle();
    }
    await tap('Khám phá bằng dữ liệu mẫu');
    final h = t.state<Home>(find.byType(Steward));
    final b = h.b;
    final date = iso(b.today);
    b.data['debts'] = [
      for (final id in ['a','b'])
        {'id':id, 'name':'VPBank', 'kind':'card','dueDay':25,'createdAt':'2026-01-01','balance':4000000,'original':5000000,'apr':24},
    ];
    b.data['payments'] = [
      for (final id in ['a','b'])
        {'id':'p$id','debtId':id,'principal':1000000,'interest':50000,'fee':10000,'date':date,
          'period':'2026-02','cardMethod':'minimum','wallet':'VCB','note':'Kỳ cũ'},
      {'id':'fee','debtId':'b','principal':0,'interest':0,'fee':70000,'date':date,
        'period':'2026-03','cardMethod':'rollover'},
    ];
    Event payment(String id) => b.events(b.today).singleWhere((e) => e.raw['id']==id);
    h.showEvent(payment('pb'));
    await t.pumpAndSettle();
    expect(find.text('Trả thẻ · VPBank'), findsOneWidget);
    expect(find.textContaining('Kỳ 02/2026'), findsOneWidget);
    await tap('Sửa lần trả');
    await t.enterText(find.byType(TextFormField).first, '1500000');
    await tap('Lưu');
    expect(b.items('debts').map((x) => x['balance']),[4000000,3500000]);
    expect(payment('pb').value,-1560000);
    expect(payment('pb').ledgerValue,-60000);
    expect(payment('pb').raw,containsPair('period','2026-02'));
    expect(payment('pb').raw,containsPair('wallet','VCB'));
    expect(payment('pb').raw,containsPair('note','Kỳ cũ'));
    for (final choice in ['Hủy','Xóa']) {
      h.showEvent(payment('pb'));
      await t.pumpAndSettle();
      await tap('Xóa lần trả');
      expect(find.textContaining('Dư nợ sau khi xóa: 5.000.000'), findsOneWidget);
      expect(b.items('payments').length,3);
      await tap(choice);
    }
    expect(b.items('debts').map((x) => x['balance']),[4000000,5000000]);
    expect(b.items('payments').map((x) => x['id']),['pa','fee']);
    h.showEvent(payment('fee'));
    await t.pumpAndSettle();
    await tap('Sửa lần trả');
    expect(find.byType(TextFormField),findsOneWidget);
    await t.enterText(find.byType(TextFormField), '85000');
    await tap('Lưu');
    expect(payment('fee').value,-85000);
    expect(b.items('debts').last['balance'],5000000);
  });

  testWidgets('Sửa lần thu đúng khoản, giữ ví và chỉ xóa khi xác nhận', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    Future<void> tap(String label) async {
      final button = find.text(label).last;
      await t.ensureVisible(button);
      await t.tap(button);
      await t.pumpAndSettle();
    }
    await tap('Khám phá bằng dữ liệu mẫu');
    final h = t.state<Home>(find.byType(Steward));
    final today = iso(h.b.today);
    h.b.data['receivables'] = [
      for (final id in ['a','b'])
        {'id':id, 'borrower':'Tú', 'date':today, 'amount':3000000, 'receipts':[
          {'id':'r$id', 'date':today, 'amount':1000000, 'interest':50000, 'wallet':'VCB'},
        ]},
    ];
    Event second() => h.b.events(h.b.today).singleWhere((e) => e.raw['id']=='rb');
    for (final principal in ['4000000', '1500000']) {
      h.showEvent(second());
      await t.pumpAndSettle();
      await tap('Sửa lần thu');
      await t.enterText(find.byType(TextFormField).first, principal);
      await t.enterText(find.byType(TextFormField).last, '25000');
      await tap('Lưu');
      expect(second().value, principal=='4000000' ? 1050000 : 1525000);
    }
    expect(second().raw['wallet'], 'VCB');
    expect(second().ledgerValue, 25000);
    final loans = h.b.items('receivables');
    expect(h.left(loans.first), 2000000);
    expect(h.left(loans.last), 1500000);
    h.loanHistory(loans.last);
    await t.pumpAndSettle();
    await tap('Chuyển thành nợ từ trước');
    await tap('Xác nhận chuyển');
    expect(h.b.items('receivables').last['origin'], 'opening');
    expect(h.b.events(h.b.today).where((e) => e.done && e.kind == 'receivables').single.raw['id'], 'a');
    expect(second().value, 1525000);
    for (final choice in ['Hủy','Xóa']) {
      h.loanHistory(h.b.items('receivables').last);
      await t.pumpAndSettle();
      await tap(h.signed(1525000));
      await tap('Xóa lần thu');
      expect(find.textContaining('Gốc còn phải thu sau khi xóa: 3.000.000'), findsOneWidget);
      expect(find.textContaining('Thu nhập từ lãi giảm 25.000'), findsOneWidget);
      expect(second().value, 1525000);
      await tap(choice);
    }
    expect(h.left(h.b.items('receivables').last), 3000000);
    expect(h.b.events(h.b.today).singleWhere((e) => e.kind=='receipts').raw['id'], 'ra');
  });

  test('Lịch cộng cả lãi thực nhận, chỉ giảm gốc phải thu', () {
    final book = Book();
    book.data['receivables'] = [
      {'id':'a', 'borrower':'Tú', 'amount':3000000, 'date':'2026-10-01',
       'dueDate':'2026-10-30', 'receipts':[
         {'id':'r', 'amount':1000000, 'interest':50000, 'date':'2026-10-10'},
       ]},
    ];
    final events = book.events(DateTime(2026, 10));
    expect(events.singleWhere((e) => e.kind == 'receipts').value, 1050000);
    expect(events.singleWhere((e) => !e.done).value, 2000000);
  });

  test('Dư thẻ và dòng tiền chỉ tính từ ngày phát sinh', () {
    final book = Book();
    const date = '2027-02-15';
    book.data['debts'] = [
      {'id':'c','kind':'card','name':'Visa','balance':140000,'minimum':0,'dueDay':20},
      {'id':'b','name':'Vay','origin':'new_cash','createdAt':date,'cashReceived':500000,'balance':500000,'minimum':0,'dueDay':20},
    ];
    book.data['transactions'] = [
      {'id':'t','cardId':'c','category':'Ăn','type':'expense','amount':40000,'date':date},
      {'refundOf':'t','cardId':'c','category':'Ăn','type':'income','amount':10000,'date':date},
    ];
    book.data['receivables'] = [{'cardId':'c','borrower':'An','date':date,'amount':10000}];
    book.data['transfers'] = [{'date':date,'fee':1000,'amount':50000,'from':'A','to':'B'}];
    final feb = DateTime(2027,2);
    expect(book.paymentsThrough('2027-02-14').balances['c'], 100000);
    expect(book.events(feb, asOf: DateTime(2027,2,14)).where((e) => e.done), isEmpty);
    final actual = book.events(feb, asOf: DateTime.parse(date)).where((e) => e.done);
    expect(total(actual.map((e) => e.cashValue)), 499000);
    expect(total(actual.map((e) => e.spent)), 31000);
    expect(book.paymentsThrough(date).balances['c'], 140000);
  });

  test('Trả một phần, kỳ cuối tháng 2 và ngừng sau kỳ cuối', () {
    final book = Book();
    final loan = <String, dynamic>{
      'id': 'loan', 'name': 'Shinhan', 'original': 3000000, 'balance': 800000,
      'minimum': 2000000, 'dueDay': 31, 'createdAt': '2026-10-10',
      'fixedPlan': {'months': 2, 'lastPayment': 1500000, 'firstDueDate': '2027-01-31'},
    };
    book.data['debts'] = [loan];
    book.data['payments'] = [
      {'debtId':'loan', 'date':'2027-01-31', 'principal':1800000, 'interest':200000, 'fee':0},
      {'debtId':'loan', 'date':'2027-02-20', 'principal':400000, 'interest':100000, 'fee':0},
    ];
    final feb = DateTime(2027,2);
    final before = book.events(feb, asOf: DateTime(2027,2,19));
    expect(before.singleWhere((e) => !e.done).value, -1500000);
    expect(before.where((e) => e.kind == 'payments'), hasLength(1));
    expect(book.paymentsThrough('2027-02-19').balances['loan'], 1200000);
    expect(loan['balance'], 800000);
    final last = book.events(feb, asOf: DateTime(2027,2,28)).singleWhere((e) => !e.done);
    expect(last.day, '2027-02-28');
    expect(last.value, -1000000);
    expect(book.events(DateTime(2027,3)).where((e) => !e.done), isEmpty);
    loan.remove('fixedPlan');
    loan['original'] = 1000000;
    loan['balance'] = 400000;
    book.data['payments'] = [
      {'debtId':'loan', 'date':'2027-02-10', 'principal':600000, 'interest':0, 'fee':0},
    ];
    expect(book.events(feb, asOf: DateTime(2027,2,28)).singleWhere((e) => !e.done).value, -400000);
    loan['installments'] = [
      {'date':'2027-02-20','principal':500000,'interest':80000,'fee':20000},
      {'date':'2027-03-20','principal':500000,'interest':40000,'fee':0},
    ];
    expect(book.events(feb, asOf: DateTime(2027,2,28)).singleWhere((e) => !e.done).value, -100000);
  });
  testWidgets('Mục tiêu trên màn hẹp: ẩn tiến độ, hủy rồi xác nhận xóa', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 680);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['savingsGoals'] = [
      {'id':'g', 'name':'Du lịch', 'target':10000000, 'saved':2500000, 'dueDate':'2027-03-01'}
    ];
    Future<void> tap(String label) async {
      await t.tap(find.text(label).last);
      await t.pumpAndSettle();
    }
    for (final hidden in [false,true]) {
      h.hide = hidden;
      h.savingsGoals();
      await t.pumpAndSettle();
      expect(find.text('Còn thiếu 7.500.000 ₫'),hidden ? findsNothing : findsOneWidget);
      await tap('Du lịch');
      await tap('Xóa mục tiêu');
      expect(h.b.items('savingsGoals'), hasLength(1));
      await tap(hidden ? 'Xác nhận xóa' : 'Hủy');
      expect(h.b.items('savingsGoals'),hasLength(hidden ? 0 : 1));
    }
    expect(t.takeException(),isNull);
  });

  testWidgets('Ví mặc định: đổi qua chat, giữ bản nháp và số dư', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 680);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['preferences']['defaultWallet'] = 'VCB';
    h.b.data['walletOpenings'] = [{'name':'Tiền mặt','date':'2026-12-01','amount':500000}];
    h.wallets();
    await t.pumpAndSettle();
    expect(find.text('Bỏ mặc định'), findsOneWidget);
    await t.tap(find.text('Đặt mặc định'));
    await t.pumpAndSettle();
    expect(h.message.text, 'Đặt Tiền mặt làm ví mặc định');
    h.wallets();
    await t.pumpAndSettle();
    await t.tap(find.text('Bỏ mặc định'));
    await t.pumpAndSettle();
    expect(h.message.text, 'Đặt Tiền mặt làm ví mặc định');
    expect(h.b.data['preferences']['defaultWallet'], 'VCB');
    expect(h.b.data['walletOpenings'].single['amount'], 500000);
  });
  testWidgets('Nợ: hết kỳ trên sao kê nhưng còn dư gốc', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 680);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['debts'] = [
      {'id': 'loan', 'name': 'Khoản vay', 'kind': 'installment',
       'original': 30000000, 'balance': 1000000, 'minimum': 1200000,
       'dueDay': 1, 'createdAt': '2020-01-01', 'repaymentType': 'installment'},
    ];
    h.b.data['payments'] = [];
    h.b.data['debtReconciliations'] = [
      {'debtId': 'loan', 'asOf': '2022-06-10', 'nextDueDate': '2022-07-01',
       'before': 30000000, 'after': 1000000, 'nextAmount': 1100000, 'paidPeriods': 29, 'totalPeriods': 30},
    ];
    h.module('debts');
    await t.pumpAndSettle();
    expect(find.textContaining('Đã trả 29/30 kỳ'), findsOneWidget);
    expect(find.text('Đã hết kỳ · Cần đối chiếu dư gốc'), findsOneWidget);
    expect(find.textContaining('Không có khoản chờ trả'), findsNothing);
    expect(find.textContaining('Đã trả 96% gốc'), findsNothing);
    await t.tap(find.text('Khoản vay').first);
    await t.pumpAndSettle();
    expect(find.text('Gốc đã ghi trả'), findsOneWidget);
    expect(find.text('Giảm do đối soát'), findsOneWidget);
    expect(t.takeException(), isNull);
  });
  testWidgets('Nợ: ưu tiên lãi cao, không cảnh báo khoản đã trả hết', (
    t,
  ) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 680);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['debts'] = [
      for (final rate in [19.5, 35, 20])
        {
          'name': 'Vay $rate',
          'id': '$rate',
          'kind': 'bank',
          'apr': rate,
          'balance': rate == 35 ? 0 : 500000,
          'original': 1000000,
          'dueDay': 20,
          'createdAt': '2020-01-01',
        },
    ];
    h.b.data['debts'].add({
      'name': 'Shinhan', 'id': 'loan', 'kind': 'bank',
      'original': 50000000, 'balance': 48600000, 'minimum': 2000000,
      'fixedPlan': {'months': 30, 'fees': 0, 'lastPayment': 2000000, 'estimatedAnnualRate': 14.63},
      'dueDay': 25, 'createdAt': '2020-01-01',
    });
    h.b.data['payments'] = [
      {'id':'pay', 'debtId':'loan', 'date':'2020-01-25', 'principal':1400000, 'interest':600000, 'fee':0},
    ];
    h.module('debts');
    await t.pumpAndSettle();
    final badge = find.text('Lãi cao · 20%/năm');
    expect(t.widget<Text>(badge).style!.color, h.red);
    expect(find.textContaining('Lãi cao · '), findsOneWidget);
    expect(find.text('19,5%/năm'), findsOneWidget);
    expect(
      t.getTopLeft(find.text('Vay 20')).dy,
      lessThan(t.getTopLeft(find.text('Vay 19.5')).dy),
    );
    expect(h.b.items('debts').first['apr'], 19.5);
    expect(find.text('≈ 14,63%/năm'), findsOneWidget);
    final loan = <String, dynamic>{
      'original': 3000000, 'balance': 1500000, 'createdAt': '2028-01-31', 'dueDay': 31,
      'installments': [
        {'date': '2028-02-29', 'principal': 1500000, 'interest': 30000, 'fee': 80000},
        {'date': '2028-03-31', 'principal': 1500000, 'interest': 15000, 'fee': 20000},
      ],
    };
    expect(h.apr(loan), 12);
    expect(h.expensive(loan), isFalse);
    expect(h.apr({...loan, 'apr': 18}), 18);
    expect(h.scheduleRate({...loan, 'dueDay': 15}), isNull);
    expect(h.scheduleRate({...loan, 'dueDay': 15,
      'dueDayHistory': [{'fromMonth':'2028-01','day':31},{'fromMonth':'2028-03','day':15}],
      'installments': [
        {'date':'2028-02-29','principal':1500000,'interest':30000,'fee':80000},
        {'date':'2028-03-15','principal':1500000,'interest':15000,'fee':20000},
      ],
    }), 12);
    expect(find.text('Cần đối chiếu lại lãi và phí'), findsOneWidget);
    expect(find.textContaining('Lãi còn phải trả theo kế hoạch'), findsNothing);
    expect(find.text('Đã hết kỳ · Cần đối chiếu dư gốc'), findsOneWidget);
    expect(h.needsReconciliation({...loan, 'installments': [{'date':'2020-01-01'}]}), isTrue);
    Navigator.pop(h.page);
    await t.pumpAndSettle();
    final debt = h.b.items('debts').last;
    debt['fixedPlan'] = {
      'months': 26, 'fees': 0, 'lastPayment': 2000000,
      'firstDueDate': iso(DateTime(h.b.today.year + 1, 1, 25)),
      'priorPaid': {'principal':1400000, 'interest':600000, 'fee':25000},
      'estimatedAnnualRate': 6.08,
    };
    h.b.data['payments'][0]['fee'] = 25000;
    h.module('debts');
    await t.pumpAndSettle();
    expect(find.text('Lãi còn phải trả theo kế hoạch: 3.400.000 ₫'), findsOneWidget);
    Navigator.pop(h.page);
    await t.pumpAndSettle();
    debt['fixedPlan']['periodicFee'] = 5000;
    debt['fixedPlan']['fees'] = 130000;
    h.module('debts');
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Shinhan'));
    await t.pumpAndSettle();
    await t.tap(find.text('Shinhan'));
    await t.pumpAndSettle();
    expect(find.textContaining('Đã trừ phí cố định 5.000 ₫/kỳ'), findsOneWidget);
    expect(find.textContaining('Phí phân bổ'), findsNothing);
    Navigator.pop(h.page);
    await t.pumpAndSettle();
    debt['fixedPlan'].remove('periodicFee');
    debt['apr'] = 12.5;
    debt['fixedPlan']['fees'] = 100000;
    debt['fixedPlan']['estimatedAnnualRate'] = 5.91;
    debt['balance'] = 46700000;
    h.b.data['payments'].add({'id':'scheduled','debtId':'loan','date':'2027-01-25',
      'principal':1900000,'interest':90000,'fee':10000});
    h.module('debts');
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Shinhan'));
    await t.pumpAndSettle();
    await t.tap(find.text('Shinhan'));
    await t.pumpAndSettle();
    expect(find.text('12,5%/năm'), findsOneWidget);
    expect(find.text('Theo lịch trả ≈ 5,91%/năm'), findsOneWidget);
    expect(find.text('3.300.000 ₫'), findsOneWidget);
    expect(find.text('100.000 ₫'), findsOneWidget);
    expect(find.text('52.000.000 ₫'), findsOneWidget);
    expect(find.text('48.600.000 ₫'), findsOneWidget);
    expect(find.textContaining('1 bản ghi ngày tương lai'), findsOneWidget);
    expect(debt['balance'], 46700000);
    expect(t.takeException(), isNull);
  });

  testWidgets('Nợ: phân biệt thiếu lịch và kỳ lãi tháng sau', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 680);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data['debts'] = [
      for (final known in [true, false])
        {
          'name': 'Vay $known', 'id': '$known', 'kind': 'personal',
          'apr': 0, 'balance': 1000000000, 'original': 1000000000,
          'createdAt': '2026-12-18', 'dueDay': 15,
          if (known) ...{
            'minimum': 5000000, 'repaymentType': 'interest_only',
            'interestExpected': 5000000, 'interestDueDay': 15,
          },
        },
    ];
    h.module('debts');
    await t.pumpAndSettle();
    expect(find.text('≈ 6%/năm'), findsOneWidget);
    expect(find.textContaining('Kỳ tới'), findsOneWidget);
    expect(find.text('Chưa rõ lãi suất (%/năm)'), findsOneWidget);
    expect(find.text('Chưa có lịch trả'), findsOneWidget);
    expect(t.takeException(), isNull);
  });

  testWidgets('Thu chi nhóm theo ngày và tính lại tổng khi tìm kiếm', (
    t,
  ) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 852);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    await t.tap(find.text('Thu chi'));
    await t.pumpAndSettle();
    final first = find.byKey(const ValueKey('ledger-2026-12-01'));
    await t.scrollUntilVisible(
      find.byType(TextField),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await t.pumpAndSettle();
    expect(
      find.descendant(of: first, matching: find.text('+11.820.000 ₫')),
      findsOneWidget,
    );
    await t.enterText(find.byType(TextField), 'Lương');
    await t.pumpAndSettle();
    expect(
      find.descendant(of: first, matching: find.text('+12.000.000 ₫')),
      findsNWidgets(2),
    );
    expect(find.text('2 giao dịch · 2 ngày'), findsOneWidget);
    await t.ensureVisible(find.text('Đã xong').first);
    await t.pumpAndSettle();
    await t.tap(find.text('Đã xong').first);
    await t.pumpAndSettle();
    expect(find.text('1 giao dịch · 1 ngày'), findsOneWidget);
  });
  test('Đổi số dư giữa tháng không xóa khoản còn phải trả', () {
    final b = Book()..sample();
    b.data['cashOpening'] = {'date': '2026-12-16', 'amount': 8540000};
    final events = [
      Event('2026-12-04', 'Chưa trả', -2210450, false, 'debts', {}),
      Event('2026-12-05', 'Đã trả', -8000000, true, 'payments', {}),
      Event('2026-12-16', 'Đã chi', -40000, true, 'transactions', {}),
      Event('2026-12-19', 'Sắp tới', -16666000, false, 'cashPlans', {}),
    ];
    expect(b.cash(DateTime(2026, 12, 16), events), 8500000);
    expect(b.cash(DateTime(2026, 12, 31), events, forecast: true), -10376450);
  });

  testWidgets('Mốc đối soát không tăng tiền phải chi, mở đúng sao kê', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    final b = h.b;
    h.update(() {
      b.data = {
        'cashOpening': {'date':'2026-12-01','amount':10000000},
        'debts': [
          {'id':'c','name':'VCB','kind':'card','balance':5000000,'original':5000000,'dueDay':25,'createdAt':'2026-10-01',
            'cardStatements':[{'period':'2026-12','dueDate':'2026-12-25','statementBalance':5000000,
              'minimumDue':500000,'method':'rollover','rolloverFee':80000}]},
        ],
        'receivables':[
          {'id':'l','borrower':'Lan','amount':300000,'date':'2026-12-03','dueDate':'2026-12-27',
           'receipts':[{'id':'paid','date':'2026-12-10','amount':100000,'interest':10000}]},
        ],
        'rollovers': [
          for (final month in ['2026-12','2027-01'])
            {'id':'r$month','funding':'own','debtId':'c','kind':'card','status':'planned','amount':5000000,'fee':80000,'dueDate':'$month-25'},
        ],
        'payments':[{'id':'p','date':'2026-12-10','debtId':'c','cardMethod':'rollover','period':'2026-12','fee':30000}],
        'phuongGroups':[{'id':'g','name':'Mai','role':'member','status':'active','startDate':'2026-12-31','cycle':'monthly','rounds':3,
          'shareCount':2,'contribution':100000,'payoutPlans':[{'round':2,'shareIndex':1,'expectedWithheld':200000,'expectedIncrement':50000}]}],
        'cashPlans':[
          {'id':'o','title':'Tiền cũ','direction':'out','dueDate':'2026-11-29','amount':100000,'status':'planned'},
          {'id':'i','title':'Chưa thu','direction':'in','dueDate':'2026-12-02','amount':900000,'status':'planned'},
        ],
      };
    });
    await t.pumpAndSettle();
    final loan = b.items('receivables').single;
    loan['receipts'].add({'id':'later','date':'2026-12-26','amount':200000,'interest':25000});
    b.data['payments'].add({'id':'p2','date':'2026-12-24','debtId':'c','cardMethod':'rollover',
      'period':'2026-12','fee':50000});
    final dec = b.events(b.today);
    expect(h.left(loan),200000);
    expect(dec.singleWhere((e) => !e.done && e.kind=='receivables').value,200000);
    expect(dec.singleWhere((e) => !e.done && e.kind=='debts' && !e.marker).value,-50000);
    expect(dec.singleWhere((e) => e.marker).reference, 500000);
    expect(b.cash(b.today,dec),9780000);
    expect(b.cash(DateTime(2026,12,31),dec,forecast:true),9630000);
    final jan = b.events(DateTime(2027,1));
    expect(jan.singleWhere((e) => e.kind=='rollovers').reference,5000000);
    expect(jan.singleWhere((e) => e.kind=='phuongGroups').reference,0);
    final feb = b.events(DateTime(2027,2));
    expect(feb.singleWhere((e) => e.day=='2027-02-28').value,-250000);
    h.showEvent(dec.singleWhere((e) => e.marker));
    await t.pumpAndSettle();
    expect(find.text('Sao kê 12/2026'),findsOneWidget);
    expect(t.takeException(),isNull);
  });

  testWidgets('Phường nhiều suất: trả trước, ngày tương lai, lịch sử và xác nhận xóa', (t) async {
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    final b = h.b;
    final g = <String,dynamic>{'id':'g','name':'Mai','status':'active','startDate':'2026-12-10',
      'cycle':'daily','rounds':3,'contribution':100000,'shareCount':2,
      'payoutPlans':[{'round':1,'shareIndex':1,'expectedNet':900000,'expectedIncrement':50000,'coversRound':true}]};
    b.data = {'phuongGroups':[g], 'phuongEntries':[
      {'id':'one','groupId':'g','kind':'payout','round':1,'shareIndex':1,'amount':900000,
       'date':'2026-12-10','postPayoutIncrement':50000,'coversRound':true},
      {'id':'two','groupId':'g','kind':'contribution','round':2,'amount':70000,'date':'2026-12-09'},
      {'id':'three','groupId':'g','kind':'contribution','round':2,'amount':180000,'date':'2026-12-11'},
    ]};
    final early = b.events(b.today, asOf: DateTime(2026,12,9));
    expect(early.where((e)=>!e.done).map((e)=>e.value), [900000,-180000,-250000]);
    expect(early.where((e)=>e.done).single.value,-70000);
    expect(b.events(b.today).where((e)=>!e.done).single.value,-250000);
    h.phuongHistory(g);
    await t.pumpAndSettle();
    expect(find.text('200.000 ₫ / kỳ'),findsOneWidget);
    await t.tap(find.text('Góp Mai · Kỳ 2').first);
    await t.pumpAndSettle();
    await t.tap(find.text('Xóa giao dịch'));
    await t.pumpAndSettle();
    expect(b.items('phuongEntries'),hasLength(3));
    await t.tap(find.text('Xóa'));
    await t.pumpAndSettle();
    expect(b.items('phuongEntries'),hasLength(2));
    expect(b.events(b.today).where((e)=>!e.done).map((e)=>e.value),[-180000,-250000]);
    h.phuongEntry(g, 'payout');
    await t.pumpAndSettle();
    final fields = find.byType(TextFormField);
    for (final (i, value) in ['3','700000','2','250000','0'].indexed) {
      await t.enterText(fields.at(i), value);
    }
    await t.ensureVisible(find.text('Lưu'));
    await t.tap(find.text('Lưu'));
    await t.pumpAndSettle();
    expect(b.items('phuongEntries').last['shareIndex'], 2);
    expect(b.events(b.today).where((e)=>!e.done).single.value, -180000);
    expect(t.takeException(),isNull);
  });

  test('Phường đổi mức từ kỳ 3, ghi bổ sung lần lĩnh không tăng hai lần', () {
    final b = Book();
    b.data['phuongGroups'] = [{
      'id':'g','name':'Mai','status':'active','startDate':'2026-10-22',
      'monthlyDays':[2,12,22], 'rounds':12, 'contribution':1000000,
      'rates':[{'round':3,'amount':1100000}],
    }];
    List<int> dues() => b.events(DateTime(2026,11), asOf: DateTime(2026,12,29))
        .where((e) => e.kind=='phuongGroups').map((e)=>e.value).toList();
    expect(dues(), [-1000000,-1100000,-1100000]);
    b.data['phuongEntries'] = [
      {'groupId':'g','round':2,'kind':'payout','date':'2026-11-02','amount':9000000,'postPayoutIncrement':100000},
      {'groupId':'g','round':3,'kind':'contribution','date':'2026-11-12','amount':400000},
    ];
    expect(dues(), [-1000000,-700000,-1100000]);
  });

  test('totals', () {
    final b = Book()..sample();
    final data = b.events(b.today);
    expect(b.cash(b.today, data), 20075000);
    expect(b.cash(DateTime(2026, 12, 31), data, forecast: true), 28765000);
    expect(short(-3085000), '−3,085tr');
  });
  testWidgets('Lịch thấp: hiện cả thu và chi trong ngày, chạm được cuối tháng', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 580);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    await t.tap(find.text('Lịch tài chính'));
    await t.pumpAndSettle();
    expect(find.byKey(const ValueKey('day-2026-12-31')).hitTestable(), findsOneWidget);
    final cell = find.byKey(const ValueKey('day-2026-12-12'));
    for (final amount in ['−85k', '+3tr']) {
      expect(find.descendant(of: cell, matching: find.text(amount)), findsOneWidget);
    }
    await t.tap(find.byKey(const ValueKey('day-2026-12-12')));
    await t.pumpAndSettle();
    expect(find.text('+3tr'), findsOneWidget);
    expect(t.takeException(), isNull);
  });

  for (final width in [320, 393, 430, 1024]) {
    testWidgets('calendar $width', (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = Size(width.toDouble(), 852);
      await t.pumpWidget(const Steward());
      await t.pumpAndSettle();
      await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
      await t.pumpAndSettle();
      await t.tap(find.text('Lịch tài chính'));
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
      expect(find.text('Điện nước'), findsNothing);
      expect(find.text('+3tr'), findsOneWidget);
      BoxDecoration decoration(String date) =>
          t
                  .widget<AnimatedContainer>(find.byKey(ValueKey('day-$date')))
                  .decoration!
              as BoxDecoration;
      expect(decoration('2026-12-11').color, isNotNull);
      expect(decoration('2026-12-12').border, isNotNull);
      expect(decoration('2026-12-13').color, isNull);
      await t.tap(find.byKey(const ValueKey('day-2026-12-11')));
      await t.pumpAndSettle();
      expect(decoration('2026-12-12').border, isNotNull);
      expect(decoration('2026-12-11').color, const Color(0xff2055ce));
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      await t.tap(find.text('+3tr'));
      await t.pumpAndSettle();
      expect(find.text('Ăn trưa'), findsOneWidget);
      expect(find.text('−3,085tr'), findsNothing);
      expect(find.textContaining('Cần trả · 3.000.000'), findsOneWidget);
      expect(find.textContaining('Chờ thu · 3.000.000'), findsOneWidget);
      await t.ensureVisible(find.text('Đáo thẻ'));
      await t.pumpAndSettle();
      await t.tap(find.text('Đáo thẻ'));
      await t.pumpAndSettle();
      await t.tap(find.text('Xác nhận đã trả'));
      await t.pumpAndSettle();
      expect(find.text('17.575.000 ₫'), findsWidgets);
      await t.binding.handlePopRoute();
      await t.pumpAndSettle();
      await t.tap(find.text('Thu chi'));
      await t.pumpAndSettle();
      await t.tap(find.text('Khoản nợ'));
      await t.pumpAndSettle();
      await t.tap(find.text('Thêm mới'));
      await t.pumpAndSettle();
      expect(find.text('Tên khoản nợ'), findsOneWidget);
      expect(t.takeException(), isNull);
    });
  }
}
