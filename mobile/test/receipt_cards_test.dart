import 'dart:async';
import 'dart:convert';
import 'package:app/book.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

void main() {
  testWidgets('Thẻ tham khảo: so các kỳ theo tháng cao nhất, ẩn cả biểu đồ và nút thử', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 812);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'user';
      h.linkReport({'report': {
        'type':'spendable', 'title':'Thu nhập tham khảo', 'version':1, 'currency':'VND',
        'date':'2027-01-02', 'status':'Chỉ tính thử', 'amount':12000000,
        'rows':[
          {'label':'11/2026', 'amount':12000000},
          {'label':'12/2026', 'amount':24000000},
        ],
        'detail':'Mức thấp nhất: 12.000.000 ₫',
      }});
      h.chat.add('Thu nhập tham khảo');
    });
    await t.pumpAndSettle();
    expect(find.text('Tháng 11/2026'), findsOneWidget);
    expect(find.text('Thử 12.000.000 ₫'), findsOneWidget);
    expect(t.widgetList<LinearProgressIndicator>(find.byType(LinearProgressIndicator))
        .map((bar) => bar.value), [.5, 1]);
    h.update(() {
      h.reportCards[0]!['title'] = 'Sinh hoạt thiết yếu tham khảo';
      h.reportCards[0]!['amount'] = 18000000;
    });
    await t.pumpAndSettle();
    expect(find.text('Thử 18.000.000 ₫'), findsOneWidget);
    h.update(() => h.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('000 ₫'), findsNothing);
    expect(find.textContaining('11/2026'), findsNothing);
    expect(find.byType(LinearProgressIndicator), findsNothing);
    expect(find.text('Đang ẩn chi tiết tài chính'), findsOneWidget);
    expect(t.takeException(), isNull);
  });

  testWidgets('Số dư: gửi cả câu hỏi và câu trả lời theo đúng lịch sử AI', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    final requests = <Map>[];
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        requests.add(jsonDecode(utf8.decode(r.bodyBytes)));
        return http.Response(jsonEncode({'proposal': {'title':'','message':'OK','dueAt':'','timeZone':''}}),200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {h.active=true; h.tab=2; book.token='test'; book.userId='user'; book.data.remove('cashOpening');});
    await t.pumpAndSettle();
    for (final text in ['Số dư hiện tại?', '500k', 'Tiền ăn tháng này']) {
      h.ask(text);
      await t.pumpAndSettle();
    }
    expect(requests, hasLength(3));
    expect(requests.first['messages'].single['content'],'Số dư hiện tại?');
    expect(requests[1]['messages'].last['content'],'500k');
    expect(requests.every((r) => r['agent'] == true && !r.containsKey('checkIn')),isTrue);
  });
  testWidgets('Tài sản ròng âm: ẩn số tiền và màu cảnh báo trên màn hẹp', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 812);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final book = Book(web:false, apiUrl:'https://api.example.test',deviceSession:NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      book.token='test';
      book.userId='test-user';
      h.linkReport({'report':{'type':'net_worth','version':1,'title':'Tài sản ròng',
        'currency':'VND','amount':-1000000,'date':'2026-12-19','status':'Theo sổ',
        'rows':[{'label':'Tiền hiện có','amount':4000000},{'label':'Gốc còn phải thu','amount':2000000},
          {'label':'Dư nợ vay','amount':0},{'label':'Dư nợ thẻ','amount':-7000000}],
        'detail':'Chưa tính tài sản khác.'}});
      h.chat.add('Tài sản ròng -1 triệu');
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    expect(t.widget<Text>(find.text('−1.000.000 ₫')).style?.color, h.red);
    expect(find.text('−7.000.000 ₫'), findsOneWidget);
    expect(find.text('Chưa tính tài sản khác.'), findsOneWidget);
    h.update(() => h.hide = true);
    await t.pumpAndSettle();
    expect(find.textContaining('000 ₫'), findsNothing);
    expect(find.textContaining('−1.000.000'), findsNothing);
    expect(find.text('Đang ẩn chi tiết tài chính'), findsOneWidget);
    expect(t.takeException(),isNull);
  });

  testWidgets('Chuyển nội bộ không hiện như thu nhập và bấm được đúng khoản', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 812);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    final book = Book(web:false, apiUrl:'https://api.example.test',deviceSession:NoDevice());
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      book.token='test';
      book.userId='test-user';
      book.data['transfers']=[
        {'id':'a','from':'Bank','to':'Ví','amount':2000000,'fee':3000,'date':'2026-12-16'},
      ];
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    h.update(() {
      h.linkTransactions({'card':{'type':'transfer','id':'a','version':1,'title':'Bank → Ví',
        'currency':'VND','amount':2000000,'date':'2026-12-16','status':'Đã ghi chuyển nội bộ'}});
      h.chat.add('Đã ghi');
    });
    await t.pumpAndSettle();
    expect(find.text('Phí 3.000 ₫'), findsOneWidget);
    await t.tap(find.text('Bank → Ví'));
    await t.pumpAndSettle();
    expect(find.textContaining('−2.003.000 ₫'),findsOneWidget);
    expect(find.text('Sửa chuyển nội bộ'),findsOneWidget);
    expect(t.takeException(),isNull);
  });

  test('không ghi lại sau khi khóa máy, đổi tài khoản hoặc có xung đột sổ', () async {
    var calls = 0;
    late Book book;
    book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((req) async {
        calls++;
        if (calls == 1) return http.Response('{}',409);
        if (calls == 3) book.userId = 'other';
        return http.Response('{}',503);
      }));
    book.userId = 'owner';
    book.token = 'session';
    for (final unlocked in [true, false, true]) {
      await expectLater(book.chatWrite('ai/confirm', {'confirmed':true}, () => unlocked), throwsA(anything));
    }
    expect(calls, 3);
    book.dispose();
  });

  test('phản hồi tải sổ đến muộn không ghi đè phiên bản mới hơn', () async {
    final first = Completer<http.Response>();
    var calls = 0;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((_) async => ++calls == 1 ? first.future :
          http.Response('{"data":{"transactions":[{"id":"new"}]},"revision":2}', 200)));
    final slow = book.reload();
    await book.reload();
    first.complete(http.Response('{"data":{},"revision":1}', 200));
    await slow;
    expect(book.revision,2);
    expect(book.items('transactions').single['id'],'new');
    book.dispose();
  });

  testWidgets('Chat changes only the last receipt and restores its ID', (
    t,
  ) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 812);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    var revision = 0;
    final requests = <J>[];
    final receipts = <String,http.Response>{};
    final attempts = <String>[];
    final rows = ['Đã ghi', 'Đã sửa', 'Đã xóa', 'Đã khôi phục'];
    const row = {
      'id': 'tea',
      'category': 'Trà sữa',
      'date': '2026-12-18',
      'type': 'expense',
    };
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: NoDevice(),
      client: MockClient((req) async {
        if (req.method == 'POST' && req.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
        http.Response response(J payload) => http.Response(
          jsonEncode(payload),
          200,
          headers: {'content-type': 'application/json; charset=utf-8'},
        );
        if (req.url.path.endsWith('/state')) {
          return response({
            'revision': revision,
            'data': {
              'transactions': [
                {...row, 'id': 'unrelated', 'amount': 60000},
                if (revision != 3)
                  {...row, 'amount': revision == 1 ? 60000 : 50000},
              ],
            },
          });
        }
        final body = jsonDecode(utf8.decode(req.bodyBytes));
        if (req.url.path.endsWith('/chat')) {
          requests.add(body);
          if (revision > 0) {
            final edit = revision == 1;
            return response({'conversationId':'thread','proposal':{
              'message':'Xem trước','title':'','dueAt':'','timeZone':'',
              if (revision <= 3) 'action':{
                'name': edit ? 'correct_transaction' : revision == 2 ? 'void_financial_record' : 'restore_transaction',
                'preview':['Trà sữa · 50.000 ₫'],
                'arguments':{if(edit) 'amount':50000,'requestKey':'key-$revision'},
                'signature':'signed-$revision',
              },
            }});
          }
          return response({
            'conversationId': 'thread',
            'proposal': {
              'message': 'Kiểm tra',
              'title': '',
              'dueAt': '',
              'timeZone': '',
              'action': {
                'name': 'record_transaction',
                'arguments': {
                  'type': 'expense',
                  'category': 'Trà sữa',
                  'requestKey': 'tea-0001',
                  'date': '2026-12-18',
                  'amount': 60000,
                },
                'signature': 'test',
              },
            },
          });
        }
        final key = '${req.url.path}:${utf8.decode(req.bodyBytes)}';
        attempts.add(key);
        if (receipts[key] case final receipt?) return receipt;
        if (!req.url.path.endsWith('/confirm') || body['confirmed'] != true) {
          return http.Response('{}',400);
        }
        revision++;
        receipts[key] = response({
          'revision': revision,
          'saved': true,
          if (revision != 3) 'transactionIds': ['tea'],
          'card': {
            'version': 1,
            'type': 'transaction',
            'currency': 'VND',
            'title': 'Trà sữa',
            'status': rows[revision - 1],
            if (revision == 1)
              'rows': [
                {'label': 'Hôm nay · Ăn uống vượt', 'amount': 10000},
              ],
            'id': 'tea',
            'date': '2026-12-18',
            'revision': revision,
            'amount': revision == 1 ? -60000 : -50000,
          },
        });
        throw http.ClientException('response lost after commit');
      }),
    );
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      book.token = 'test';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    const inputs = [
      '60k trà sữa',
      'đổi thành 50.000 ₫',
      'xóa khoản vừa rồi',
      'hoàn tác',
    ];
    for (var i = 0; i < inputs.length; i++) {
      await t.enterText(
        find.byKey(const ValueKey('assistant-input')),
        inputs[i],
      );
      await t.pump();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      if (i == 1 || i == 3) {
        expect(revision, i);
        h.sendFromComposer('ừ');
        await t.pumpAndSettle();
      }
      if (i == 2) {
        expect(revision, 2);
        expect(h.decisionQuestion, contains('Trà sữa · 50.000 ₫'));
        h.sendFromComposer('không');
        await t.pumpAndSettle();
        expect(revision, 2);
        h.ask(inputs[i]);
        await t.pumpAndSettle();
        h.sendFromComposer('lưu đi');
        await t.pumpAndSettle();
        expect(revision, 2, reason: '“lưu đi” không được coi là đồng ý xóa');
        if (h.decision == null) h.ask(inputs[i]);
        await t.pumpAndSettle();
        h.sendFromComposer('ừ xóa đi');
        await t.pumpAndSettle();
      }
      await t.pump(const Duration(milliseconds:400));
      await t.pumpAndSettle();
      expect(attempts, hasLength((i+1)*2));
      expect(attempts.last, attempts[attempts.length-2]);
      expect(revision, i + 1, reason: h.chat.last);
      expect(h.receiptCards[h.chat.length - 1]?['status'], rows[i]);
      expect(find.textContaining('${rows[i]} ·'), findsOneWidget);
      expect(find.text('Xác nhận xóa'), findsNothing);
      if (i == 0) {
        expect(find.textContaining('Ăn uống vượt'), findsOneWidget);
      }
      expect(t.takeException(), isNull);
    }
    expect(requests.map((r) => r['messages'].last['content']), [inputs[0],inputs[1],inputs[2],inputs[2],'lưu đi',inputs[3]]);
    expect(requests.map((r) => r['lastReceiptId']), [null,'tea','tea',null,null,'tea']);
    expect(book.items('transactions').last['amount'], 50000);
    book.revision++;
    h.ask('xóa khoản vừa rồi');
    await t.pumpAndSettle();
    expect(requests.last.containsKey('lastReceiptId'),isFalse);
    expect(revision, 4);
  });
}
