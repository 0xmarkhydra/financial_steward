import 'dart:convert';
import 'package:app/book.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

void main() {
  testWidgets('Chỉ chuyển câu hỏi số dư cho lượt trả lời ngay sau đó', (t) async {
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
    expect(requests, hasLength(2));
    expect(requests.first['checkIn'],contains('tổng số dư'));
    expect(requests.last.containsKey('checkIn'),isFalse);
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

  testWidgets('Chat changes only the last receipt and restores its ID', (
    t,
  ) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 812);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    var revision = 0;
    final words = <String>[];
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
          expect(revision, 0);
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
                  'date': '2026-12-18',
                  'amount': 60000,
                },
                'signature': 'test',
              },
            },
          });
        }
        if (req.url.path.endsWith('/receipt-turn')) {
          expect(body['conversationId'], 'thread');
          expect(body['transactionId'], 'tea');
          expect(body['revision'], revision);
          words.add(body['text']);
        } else {
          expect(req.url.path, endsWith('/confirm'));
          expect(revision, 0);
        }
        revision++;
        return response({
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
      if (i == 2) {
        expect(revision, 2);
        expect(find.textContaining('Trà sữa · 50.000 ₫'), findsOneWidget);
        await t.tap(find.text('Hủy'));
        await t.pumpAndSettle();
        expect(revision, 2);
        h.ask(inputs[i]);
        await t.pumpAndSettle();
        await t.tap(find.text('Xác nhận xóa'));
        await t.pumpAndSettle();
      }
      expect(revision, i + 1, reason: h.chat.last);
      expect(h.receiptCards[h.chat.length - 1]?['status'], rows[i]);
      expect(find.textContaining('${rows[i]} ·'), findsOneWidget);
      expect(find.text('Xác nhận xóa'), findsNothing);
      if (i == 0) {
        expect(find.textContaining('Ăn uống vượt'), findsOneWidget);
      }
      expect(t.takeException(), isNull);
    }
    expect(words, inputs.skip(1).toList());
    expect(book.items('transactions').last['amount'], 50000);
    book.revision++;
    h.ask('xóa khoản vừa rồi');
    await t.pumpAndSettle();
    expect(words.length, 3);
    expect(h.chat.last, contains('khoản nào'));
  });
}
