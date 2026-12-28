import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:app/book.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Nhắc thẻ: không cộng trùng tối thiểu, không trừ phí đáo hay tiền trả sau hôm nay', () {
    final b = Book();
    addTearDown(b.dispose);
    final statement = <String,dynamic>{'period':'2026-12','dueDate':'2026-12-25',
      'statementBalance':5000000,'minimumDue':500000,'method':'minimum'};
    final card = <String,dynamic>{'id':'bank','name':'Thẻ','kind':'card','balance':4800000,
      'createdAt':'2026-12-01','cardStatements':[statement]};
    b.data['debts'] = [card];
    b.data['payments'] = [
      {'debtId':'bank','date':'2026-12-20','cardMethod':'rollover','fee':80000},
      {'debtId':'bank','date':'2026-12-22','cardMethod':'minimum','principal':200000},
      {'debtId':'bank','date':'2026-12-25','cardMethod':'minimum','principal':300000},
    ];
    final due = b.debtWindow(DateTime.utc(2026,12,23)).single;
    expect(due.value, -300000);
    expect(due.statementRemaining, 4800000);
    expect(b.debtWindow(DateTime.utc(2026,12,25)), isEmpty);
    expect(cardStatementDue(card, statement, b.items('payments')), (minimum:0,remaining:4500000));
    final morning = DateTime.utc(2026,12,25,9);
    expect(b.statementRisks(DateTime.utc(2026,12,24)), isEmpty);
    expect(b.statementRisks(morning).single.remaining, 4500000);
    expect(b.checkIn(morning), contains(money(4500000)));
    expect(b.checkIn(morning), contains('có thể phát sinh lãi'));
    expect(b.statementRisks(DateTime.utc(2026,12,26)), isEmpty);
    statement['method'] = 'rollover';
    expect(b.statementRisks(morning), isEmpty);
    statement['method'] = 'minimum';
    b.data['payments'].add({'debtId':'bank','date':'2026-12-25','cardMethod':'minimum','principal':4500000});
    expect(b.statementRisks(morning), isEmpty);
  });
  test('Đối chiếu mức thử trong ngày, tiền hoàn không tăng mức chi', () {
    final b = Book();
    addTearDown(b.dispose);
    final now = DateTime.utc(2026,12,21,19);
    final refund = <String,dynamic>{'type':'income','date':iso(now),'category':'Ăn sáng','refundOf':'old','amount':110000};
    b.data['transactions'] = [
      {'type':'expense','date':iso(now),'category':'Ăn trưa','amount':110000},
      {'type':'expense','date':'2026-12-20','category':'Ăn sáng','amount':200000,'id':'old'},
      refund,
    ];
    expect(b.checkIn(now), contains('nhận hoàn ${money(110000)}'));
    refund['amount'] = 200000;
    expect(b.checkIn(now, trial: 100000), contains('còn ${money(100000)}'));
    refund['amount'] = 10000;
    expect(b.checkIn(now, trial: 100000), contains('đã chạm mức'));
    expect(b.checkIn(now, trial: 0), contains('đã vượt ${money(100000)}'));
    expect(b.checkIn(now.add(const Duration(days: 1))), contains('chưa có khoản chi'));
  });

  test('Mức cuối ngày chỉ dùng số liệu đúng ngày, đúng phiên bản sổ', () async {
    final now = DateTime.utc(2026,12,21,19);
    var offline = false;
    final result = <String,dynamic>{'date':iso(now),'revision':7,'limit':0};
    final b = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice(),
      client:MockClient((r) async {
        if (offline) throw http.ClientException('offline');
        expect(r.url.queryParameters, {'view':'daily-check-in','owner':'trial'});
        return http.Response.bytes(utf8.encode(jsonEncode(result)),200);
      }));
    addTearDown(b.dispose);
    b.token = 'test';
    b.userId = 'trial';
    b.revision = 7;
    b.data = {'cashOpening':{'date':iso(now),'amount':1000000},'transactions':[
      {'type':'expense','date':iso(now),'category':'Ăn trưa','amount':120000},
    ]};
    final limit = await b.dailyCheckIn(now);
    expect(limit?.limit,0);
    result['reason'] = 'Số dư còn thiếu 200.000 ₫.';
    final daily = await b.dailyCheckIn(now);
    expect(b.checkIn(now,trial:150000,dailyLimit:daily?.limit,dailyReason:daily?.reason), contains('thiếu 200.000 ₫'));
    expect(b.checkIn(now,trial:150000,dailyLimit:limit?.limit),contains('Nên hoãn'));
    expect(b.checkIn(now,trial:150000,dailyLimit:50000),contains('chưa trừ hóa đơn chưa ghi: còn ${money(30000)}'));
    expect(b.checkIn(now,trial:150000,dailyLimit:10000),contains(money(10000)));
    expect(b.checkIn(now,trial:100000,dailyLimit:10000),contains('đã vượt'));
    expect(await b.dailyCheckIn(now.add(const Duration(days:1))),isNull);
    result['revision'] = 8;
    expect(await b.dailyCheckIn(now),isNull);
    offline = true;
    final offlineLimit = await b.dailyCheckIn(now);
    expect(offlineLimit,isNull);
    expect(b.checkIn(now,trial:150000,dailyLimit:offlineLimit?.limit),isNot(contains(money(30000))));
  });

  testWidgets('Nhắc cuối ngày dùng mức thử mới nhất trong chat hôm nay', (t) async {
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    final now = DateTime.utc(2026,12,21,19);
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'trial';
      book.data = {'transactions': [
        {'type':'expense','date':iso(now),'category':'Ăn trưa','amount':120000},
      ]};
      h.aiGeneration = book.sessionGeneration;
      for (final target in [200000, 150000]) {
        h.linkReport({'report': {
          'version':1,'date':iso(now),'currency':'VND','type':'spendable',
          'title':target == 200000 ? 'Còn lại theo mức dự tính hôm nay' : 'Có thể chi linh hoạt thêm hôm nay',
          'rows':[{'label':'Mức bạn chọn','amount':target}],
        }});
        h.chat.add('Kết quả');
      }
    });
    await h.offerCheckIn(at: now);
    expect(h.checkInPrompt, contains('còn ${money(30000)}'));
    await h.offerCheckIn(at: now.add(const Duration(days: 1)));
    expect(h.checkInPrompt, contains('chưa có khoản chi'));
    expect(h.checkInPrompt, isNot(contains('tính thử')));
    await t.pumpAndSettle();
  });
  test('Mở tối giao thừa vẫn nhắc hóa đơn, góp phường đúng kỳ, không cộng dự thu', () {
    final b = Book();
    addTearDown(b.dispose);
    final bill = <String,dynamic>{
      'id':'fe','title':'FE Credit','amount':1900000,'dueDate':'2027-01-02',
      'direction':'out','status':'planned',
    };
    b.data['cashPlans'] = [
      bill,
      {...bill,'id':'income','direction':'in'},
      {...bill,'id':'cancelled','status':'cancelled'},
    ];
    b.data['phuongGroups'] = [{
      'id':'g','name':'Nhóm A','status':'active','cycle':'monthly',
      'startDate':'2027-01-01','rounds':2,'contribution':1000000,
    }];
    b.data['phuongEntries'] = [
      for (final date in ['2026-12-31','2027-01-01'])
        {'groupId':'g','date':date,'kind':'contribution','amount':500000,'round':1},
    ];
    final now = DateTime.utc(2026,12,31,20);
    final dues = b.debtWindow(now);
    expect(dues.map((e) => e.name), ['Nhóm A · Kỳ 1','FE Credit']);
    expect(b.checkIn(now), contains('Nhóm A đến hạn ngày mai · ${money(500000)}'));
    expect(b.checkIn(DateTime.utc(2027,1,1,20)), contains('FE Credit đến hạn ngày mai'));
    expect(b.debtWindow(DateTime.utc(2027,1,3)).single.name, 'FE Credit');
    bill['title'] = 'FE Credit (ngày và mức trả tạm tính)';
    expect(b.checkIn(DateTime.utc(2027,1,3,9)), contains('dự kiến trả ngày 02/01/2027'));
    bill['status'] = 'completed';
    expect(b.debtWindow(DateTime.utc(2027,1,3)), isEmpty);
  });
  test('Qua năm: đối chiếu kỳ cũ theo ngày trả thực tế, tối đa 7 ngày', () {
    final b = Book();
    addTearDown(b.dispose);
    b.data['debts'] = [{
      'id':'bank','name':'Bank','balance':9000000,'minimum':2000000,
      'createdAt':'2026-12-01','dueDay':31,'repaymentType':'installment',
    }];
    final payment = <String,dynamic>{'debtId':'bank','period':'2026-12',
      'date':'2027-01-02','principal':500000};
    b.data['payments'] = [payment];
    expect(b.checkIn(DateTime.utc(2027,1,1,9)), contains('31/12/2026 · ${money(2000000)}'));
    expect(b.checkIn(DateTime.utc(2027,1,7,9)), contains('31/12/2026 · ${money(1500000)}'));
    expect(b.debtWindow(DateTime.utc(2027,1,8)), isEmpty);
    payment['principal'] = 2000000;
    expect(b.debtWindow(DateTime.utc(2027,1,2)), isEmpty);
  });
  testWidgets('Mở lại app không nhắc trùng ngân sách, vẫn báo khoản vượt mới', (t) async {
    SharedPreferences.setMockInitialValues({'cu.checkIn.user.week':'2026-12-21'});
    FlutterSecureStorage.setMockInitialValues({});
    final morning = DateTime.utc(2026,12,21,9);
    final afternoon = morning.add(const Duration(hours:5));
    final rows = <J>[
      {'type':'expense','date':'2026-12-20','category':'Ăn sáng','amount':120000},
    ];
    Future<AIChatHome> open() async {
      final book = Book(web:false, apiUrl:'https://api.example.test', deviceSession:NoDevice());
      await t.pumpWidget(AIChatApp(book));
      await t.pumpAndSettle();
      final h = t.state<AIChatHome>(find.byType(AIChatApp));
      h.update(() {
        h.active = true;
        h.tab = 2;
        book.token = 'test';
        book.userId = 'user';
        book.data = {
          'cashOpening':{'date':iso(morning),'amount':500000},
          'transactions':rows,
          'budgets':[{'category':'Ăn uống','limit':100000}, {'category':'Nhà cửa','limit':500000}],
        };
      });
      return h;
    }
    final first = await open();
    await first.offerCheckIn(at:morning);
    expect(first.checkInPrompt,contains('Ăn uống đã vượt'));
    await t.pumpWidget(const SizedBox.shrink());
    final second = await open();
    await second.offerCheckIn(at:afternoon);
    expect(second.checkInPrompt,isNull);
    rows.add({'type':'expense','date':iso(morning),'category':'Thuê nhà','amount':510000});
    await second.offerCheckIn(at:afternoon);
    expect(second.checkInPrompt,contains('Nhà cửa đã vượt'));
    await t.pumpAndSettle();
  });
  test('Dự báo mục con không vượt trần chung dù đã nhắc nhóm cha', () {
    final b = Book();
    addTearDown(b.dispose);
    final now = DateTime.utc(2028, 2, 10, 13);
    b.data['budgets'] = [
      {'category': 'Ăn uống > Cafe', 'limit': 500000},
      {'category': 'Ăn uống', 'limit': 1000000},
    ];
    final rows = <J>[
      for (final day in ['01', '02', '03'])
        {'type': 'expense', 'date': '2028-02-$day', 'category': 'Cafe', 'amount': 100000},
      {'type': 'expense', 'date': '2028-02-10', 'category': 'Ăn trưa', 'amount': 700000},
    ];
    b.data['transactions'] = rows;
    final first = b.checkIn(now)!;
    expect(first, contains('Ăn uống đã dùng'));
    expect(b.checkIn(now, shownBudget: b.noticeId(first)), isNull);
    rows.add({'type': 'income', 'date': '2028-02-10', 'category': 'Ăn trưa',
      'amount': 50000, 'refundOf': 'meal'});
    final parent = b.checkIn(now)!;
    final child = b.checkIn(now, shownBudget: b.noticeId(parent));
    expect(child, contains('Ăn uống > Cafe còn ${money(50000)}'));
  });
  test('Dự báo trưa theo chi ròng, không ngoại suy hóa đơn đơn lẻ', () {
    final b = Book();
    addTearDown(b.dispose);
    b.data['budgets'] = [
      {'category':'Nhà cửa','limit':5000000},
      {'category':'Ăn uống','limit':2500000},
    ];
    final rows = <J>[
      {'type':'expense','date':'2028-02-01','amount':3000000,'category':'Thuê nhà'},
      for (final day in ['01','02','07','20'])
        {'type':'expense','date':'2028-02-$day','amount':400000,'category':'Ăn sáng'},
      {'type':'income','date':'2028-02-07','amount':200000,'category':'Ăn sáng','refundOf':'abc'},
    ];
    b.data['transactions'] = rows;
    String? at(int day, int hour) => b.checkIn(DateTime.utc(2028,2,day,hour));
    expect(at(6,13), isNot(contains('vượt')));
    expect(at(10,9), isNot(contains('vượt')));
    final prompt = at(10,13);
    expect(prompt, contains('Ăn uống'));
    expect(prompt, contains(money(400000)));
    expect(prompt, contains(money(1500000)));
    expect(at(10,19), isNot(contains('vượt')));
    rows[3]['date'] = '2028-02-02';
    expect(at(10,13), isNot(contains('vượt')));
    rows.add({'type':'expense','date':'2028-02-09','amount':2200000,'category':'Ăn trưa'});
    expect(at(10,13), contains(money(700000)));
    final afternoon = DateTime.utc(2028,2,10,13);
    final shown = b.noticeId(at(10,13)!);
    rows.add({'type':'expense','date':'2028-02-10','amount':50000,'category':'Ăn sáng'});
    expect(b.checkIn(afternoon, shownBudget:shown),contains(money(750000)));
    b.data['cashPlans'] = [
      {'title':'Tiền nhà','amount':5000000,'dueDate':'2028-02-10','direction':'out','status':'planned'},
    ];
    expect(b.checkIn(afternoon, shownBudget:shown),contains('Tiền nhà'));
  });
  test('Giao thừa: nhắc đúng phần còn thiếu của kỳ tháng 1, không nhắc khi đã đủ', () {
    final b = Book();
    addTearDown(b.dispose);
    b.data['debts'] = [{
      'id':'bank','name':'Shinhan','balance':50000000,'minimum':2000000,
      'createdAt':'2026-12-12','dueDay':1,'repaymentType':'installment',
      'fixedPlan':{'firstDueDate':'2027-01-01','months':30,'lastPayment':2000000}
    }];
    final payment = <String,dynamic>{'debtId':'bank','period':'2027-01',
      'date':'2026-12-30','principal':500000,'interest':200000};
    b.data['payments'] = [payment];
    final now = DateTime.utc(2026,12,31,8);
    expect(b.checkIn(now), contains('Shinhan đến hạn ngày mai · ${money(1300000)}'));
    payment['principal'] = 1800000;
    expect(b.checkIn(now), isNot(contains('Shinhan')));
  });
  testWidgets('Tách số đến hạn khỏi số cần bù để trả đủ sao kê', (t) async {
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'card';
      book.data = {
        'cashOpening': {'date':'2026-12-23','amount':4000000},
        'preferences': {'reserve':500000},
        'debts': [
          {'id':'bank','name':'Visa','kind':'card','balance':4800000,
            'createdAt':'2026-12-01','cardStatements':[
              {'period':'2026-12','dueDate':'2026-12-25',
               'statementBalance':5000000,'minimumDue':500000,'method':'minimum'},
            ]},
        ],
        'payments': [
          {'debtId':'bank','date':'2026-12-22','cardMethod':'minimum','principal':200000},
        ],
      };
    });
    await t.pumpAndSettle();
    await h.offerCheckIn(at: DateTime.utc(2026,12,23,19));
    await t.pumpAndSettle();
    expect(find.textContaining('cần bù 1.300.000'), findsOneWidget);
    expect(find.textContaining('Còn 3.200.000'), findsNothing);
    h.update(() => h.reportCards[0]!['cash'] = 6000000);
    await t.pumpAndSettle();
    expect(find.textContaining('còn 700.000'), findsOneWidget);
    book.data['debts'].add({'id':'second','name':'Thẻ phụ','kind':'card','balance':900000,
      'createdAt':'2026-12-01','cardStatements':[
        {'period':'2026-12','dueDate':'2026-12-25',
         'statementBalance':1000000,'minimumDue':100000,'method':'minimum'},
      ]});
    book.data['payments'].add({'debtId':'second','date':'2026-12-22','cardMethod':'minimum','principal':100000});
    h.update(() => h.refreshDebtPrompt(h.reportCards[0]!));
    await t.pumpAndSettle();
    expect(find.textContaining('còn 900.000'), findsOneWidget);
    expect(find.textContaining('cần bù 2.200.000'), findsOneWidget);
    expect(book.items('payments'), hasLength(2));
  });

  testWidgets('Đồng bộ trả một phần rồi trả đủ không chuyển câu trả lời sang nợ khác', (t) async {
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({});
    var paid = 500000;
    var offline = true;
    late final Book book;
    book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        expect(r.url.path, endsWith('/state'));
        if (offline) return http.Response('{}', 503);
        return http.Response(jsonEncode({'revision':book.revision + 1,'data':{
          ...book.data, 'payments':[{'debtId':'d21','period':'2026-12','date':'2026-12-20','principal':paid}],
        }}), 200, headers: {'content-type':'application/json; charset=utf-8'});
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'user';
      book.data = {'debts': [
        for (final day in [20, 21])
          {'id':'d$day','name':'Bank $day','balance':9000000,'minimum':1500000,
            'createdAt':'2026-12-10','dueDay':day,'repaymentType':'installment'},
      ]};
    });
    await t.pumpAndSettle();
    await h.offerCheckIn(at: DateTime.utc(2026,12,20,19));
    await t.pumpAndSettle();
    await t.tap(find.text('Bank 21'));
    await t.pumpAndSettle();
    await h.resumeCheckIn();
    await t.pumpAndSettle();
    expect(find.text('Đồng bộ lại'), findsOneWidget);
    expect(find.text('Chưa trả'), findsNothing);
    expect(find.text('Bank 21'), findsNothing);
    h.message.text = 'Đã trả';
    h.submitText(h.message.text);
    await t.pumpAndSettle();
    expect(h.message.text, 'Đã trả');
    expect(h.chat, hasLength(1));
    offline = false;
    await t.tap(find.text('Đồng bộ lại'));
    await t.pumpAndSettle();
    expect(h.checkInPrompt, contains('Bank 21 đến hạn ngày mai · ${money(1000000)}'));
    expect(find.text('2.500.000 ₫'), findsOneWidget);
    paid = 1500000;
    await h.resumeCheckIn();
    await t.pumpAndSettle();
    expect(h.checkInPrompt, isNull);
    expect(find.text('Chưa trả'), findsNothing);
    expect(find.textContaining('Cú đã bỏ nhắc'), findsOneWidget);
  });
  testWidgets('Mở chat buổi tối: ưu tiên nợ hôm nay, gom kỳ qua năm và báo thiếu', (t) async {
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({});
    final sent = <J>[], notes = <J>[];
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        if (r.url.path.endsWith('/ai/chat')) sent.add(jsonDecode(utf8.decode(r.bodyBytes)));
        if (r.method == 'POST' && r.url.path.endsWith('/ai/chats')) {
          notes.add(jsonDecode(utf8.decode(r.bodyBytes)));
          return http.Response('{"conversationId":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}', 200);
        }
        return http.Response('{"proposal":{"message":"OK"}}', 200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'user';
      book.data = {
        'cashOpening': {'date':'2026-12-30','amount': 5000000},
        'preferences': {'reserve': 1000000},
        'savingsGoals': [{'name':'Xe','saved':1500000,'target':3000000}],
        'debts': [
          for (final day in [2,30,3,29])
            {'id':'d$day','name':'Bank $day','apr':day == 2 ? 24 : 0,'balance':9000000,'minimum':1500000,
              'createdAt':'2026-12-10','dueDay':day,'repaymentType':'installment'},
        ],
      };
    });
    await t.pumpAndSettle();
    final evening = DateTime.utc(2026,12,30,19);
    await h.offerCheckIn(at: evening);
    await t.pumpAndSettle();
    expect(h.checkInPrompt, contains('Bank 30 đến hạn hôm nay'));
    expect(find.text('Bank 2'), findsOneWidget);
    expect(find.text('Bank 3'), findsNothing);
    expect(find.textContaining('cần bù 2.000.000'), findsOneWidget);
    h.update(() => h.reportCards[0]!['cash'] = 2000000);
    await t.pumpAndSettle();
    expect(find.textContaining('Thiếu 2.500.000'), findsOneWidget);
    expect(find.textContaining('Đã qua hạn · 29/12'), findsOneWidget);
    expect(find.textContaining('Bạn đã trả Bank 30'), findsOneWidget);
    expect(find.textContaining('24%/năm'), findsOneWidget);
    expect(find.text('Ưu tiên 7 ngày'), findsNothing);
    expect(find.text('Chưa trả'), findsOneWidget);
    await t.ensureVisible(find.text('Bank 2'));
    await t.tap(find.text('Bank 2'));
    await t.pumpAndSettle();
    expect(h.checkInPrompt, contains('Bank 2 đến hạn sau 3 ngày'));
    expect(h.chat.single, h.checkInPrompt);
    expect(find.textContaining('Bạn đã trả Bank 2 ngày 2/1'), findsOneWidget);
    expect(find.textContaining('Bạn đã trả Bank 30'), findsNothing);
    await t.ensureVisible(find.text('Chọn tất cả'));
    await t.tap(find.text('Chọn tất cả'));
    await t.pumpAndSettle();
    expect(find.text('Bỏ chọn tất cả'), findsOneWidget);
    expect(find.text('Đã trả'), findsNothing);
    expect(h.answerUnpaid('Chưa trả'), isFalse);
    await t.ensureVisible(find.text('Bỏ chọn tất cả'));
    await t.tap(find.text('Bỏ chọn tất cả'));
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Bank 2'));
    await t.tap(find.text('Bank 2'));
    await t.pumpAndSettle();
    expect(book.items('payments'), isEmpty);
    await h.offerCheckIn(at: evening);
    expect(h.chat, hasLength(1));
    expect(sent, isEmpty);
    final selected = h.checkInPrompt;
    h.message.text = 'Chưa trả';
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    // Answered on the device, then Cú moves on to the next bill by itself.
    expect(sent, isEmpty);
    expect(h.chat.take(2), [selected, 'Bạn · Chưa trả']);
    expect(h.chat[2], contains('Cú nhớ là Bank 2 chưa trả'));
    expect(h.checkInPrompt, isNot(selected));
    expect(h.chat.last, h.checkInPrompt);
    expect(book.items('payments'), isEmpty);
    // Every line shown is stored in the same conversation, in order.
    final lines = [for (final n in notes) for (final l in n['lines']) (l['role'] == 'user' ? 'Bạn · ' : '') + l['content']];
    expect(lines.skip(lines.length - 3), h.chat.skip(1));
    expect(lines, contains(selected));
    expect(notes.first['conversationId'], '');
    expect(notes.last['conversationId'], 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
    expect(h.conversationId, 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
    h.update(() => h.hide = true);
    await t.pumpAndSettle();
    expect(find.text('Bank 2'), findsNothing);
  });
  testWidgets('Mục tiêu: không chen vào nháp, không lặp khi đổi khung giờ', (t) async {
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({});
    var requests = 0;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        expect(r.url.queryParameters['owner'], 'user');
        requests++;
        return http.Response(jsonEncode({'revision': 3, 'notice': {
          'type':'savings','title':'Bike','date':'2026-12-31','status':'Today','detail':'Ready?'
        }}), 200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'user';
      book.data = {};
      book.revision = 3;
      book.data['savingsGoals'] = [{'name':'Bike','target':100000,'dueDate':'2027-01-01'}];
    });
    await t.pumpAndSettle();
    final noon = DateTime.utc(2026,12,31,12);
    h.message.text = 'draft';
    await h.offerCheckIn(at: noon);
    expect(requests, 0);
    h.message.clear();
    h.chat.add('Khoản này chi cho việc gì?');
    h.reportCards[h.chat.length - 1] = {'type':'photo_draft','amount':85000};
    await h.offerCheckIn(at: noon);
    h.reportCards.clear();
    h.pendingExpenses = (known: [], missing: {'category':'Ăn uống'}, inferred:false);
    await h.offerCheckIn(at: noon);
    h.pendingExpenses = null;
    h.queuedMessages.add('Ăn tối');
    await h.offerCheckIn(at: noon);
    expect(requests, 0);
    expect(h.chat.last, 'Khoản này chi cho việc gì?');
    h.queuedMessages.clear();
    await Future.wait([h.offerCheckIn(at: noon), h.offerCheckIn(at: noon)]);
    await t.pumpAndSettle();
    expect(find.text('Xem mục tiêu'), findsOneWidget);
    expect(h.checkInPrompt, contains('Bike'));
    await h.offerCheckIn(at: noon.add(const Duration(hours: 7)));
    expect(requests, 1);
    expect(book.revision, 3);
  });
  testWidgets('Cảnh báo tuần bỏ qua sổ cũ, chỉ nhắc một lần trong ngày', (t) async {
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({});
    t.view.physicalSize = const Size(320, 680);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    const prompt = 'Trong 7 ngày tới, có thể thiếu tiền thanh toán từ 21/12. Ngày đầu cần bù 2.000.000 ₫. Không cộng hai mức. Cần bù tối đa 5.000.000 ₫ ngày 22/12 nếu chi trước thu cùng ngày. Bạn muốn xem những khoản cần ưu tiên không?';
    const detail = 'Cần bù 2.000.000 ₫ từ 21/12. Không cộng hai mức. Cần bù tối đa 5.000.000 ₫ ngày 22/12. Tính chi trước thu cùng ngày. Nếu chưa đủ tiền, hãy trao đổi dời hạn trước kỳ trả.';
    final sent = <J>[];
    var requests = 0;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        if (r.url.path.endsWith('/ai/chat')) {
          sent.add(jsonDecode(utf8.decode(r.bodyBytes)) as J);
          return http.Response(jsonEncode({
            'proposal': {'message': detail, 'title':'', 'dueAt':'', 'timeZone':''},
            'report': {
              'version':1, 'type':'deadlines', 'currency':'VND', 'date':'2026-12-21',
              'title':'Cần trả trong 7 ngày tới', 'status':'Theo hạn trả', 'amount':10000000,
              'detail':detail, 'rows':[
                {'label':'Tiền thuê','amount':7000000,'detail':'2026-12-21 · Đã lên lịch'},
                {'label':'Học phí','amount':3000000,'detail':'2026-12-22 · Đã lên lịch'},
              ],
            },
          }), 200, headers: {'content-type':'application/json; charset=utf-8'});
        }
        expect(r.url.queryParameters['view'], 'week-check-in');
        expect(r.url.queryParameters['owner'], 'user');
        return http.Response(jsonEncode({'revision': ++requests, 'date':'2026-12-21','prompt':prompt}), 200, headers: {'content-type':'application/json; charset=utf-8'});
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'user';
      book.data = {};
      book.revision = 2;
      book.data['cashOpening'] = {'date':'2026-12-21','amount':100000};
    });
    await t.pumpAndSettle();
    final morning = DateTime.utc(2026,12,21,9);
    expect(await book.weekCheckIn(morning), isNull);
    await h.offerCheckIn(at: morning);
    expect(h.checkInPrompt, prompt);
    expect(requests, 2);
    expect(h.chat.where((m) => m == prompt), hasLength(1));
    await t.pumpAndSettle();
    expect(find.text(prompt), findsOneWidget);
    h.update(() => h.hide = true);
    await t.pumpAndSettle();
    expect(find.text(prompt), findsNothing);
    expect(find.text('Cảnh báo thanh toán · ••••'), findsOneWidget);
    h.update(() => h.hide = false);
    await t.pumpAndSettle();
    await t.enterText(find.byKey(const ValueKey('assistant-input')), 'Có');
    await t.pump();
    await t.tap(find.byTooltip('Gửi tin nhắn'));
    await t.pumpAndSettle();
    expect(sent.single['checkIn'], prompt);
    expect(h.checkInPrompt, isNull);
    expect(find.text('Cần trả trong 7 ngày tới'), findsOneWidget);
    expect(find.text(detail), findsOneWidget);
    await h.offerCheckIn(at: morning.add(const Duration(hours: 5)));
    expect(requests, 2);
    h.update(() => h.hide = true);
    await t.pumpAndSettle();
    expect(find.text(detail), findsNothing);
    expect(find.text('Đang ẩn chi tiết tài chính'), findsOneWidget);
  });
  test('Cú ưu tiên hạn gần, cảnh báo ngân sách và chỉ cộng chi hôm nay', () {
    final b = Book()..sample();
    addTearDown(b.dispose);
    b.data['cashPlans'] = [
      {'title':'Tiền nhà','amount':5000000,'dueDate':'2026-12-13','direction':'out','status':'planned'},
    ];
    b.data['transactions'] = [
      {'type':'expense','date':'2026-12-11','amount':2400000,'category':'Ăn uống'},
      {'type':'expense','date':'2026-12-12','amount':40000,'category':'Ăn uống'},
      {'type':'income','date':'2026-12-12','amount':500000,'category':'Lương'},
    ];
    String? at(int h) => b.checkIn(DateTime(2026,12,12,h), skipDebts: h > 8);
    expect(at(7), isNull);
    expect(at(8), contains('Tiền nhà'));
    expect(at(13), contains(money(2440000)));
    expect(at(20), contains(money(40000)));
    expect(at(22), isNull);
  });
}
