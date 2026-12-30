import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class ReviewApp extends Steward {
  const ReviewApp(this.book, {super.key});
  final Book book;
  @override
  State<Steward> createState() => ReviewHome();
}

class ReviewHome extends Home {
  @override
  Book get b => (widget as ReviewApp).book;
  @override
  Future<String?> aiSharing({bool settings = false}) => Future.value('Test AI');
}

class NoDevice extends DeviceSession {
  @override
  bool get supported => false;
}

void main() {
  testWidgets('một tin nhiều việc: xác nhận xong Cú tự làm tiếp, mỗi khoản vẫn cần bấm', (t) async {
    FlutterSecureStorage.setMockInitialValues({});
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 852);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    J row(String category, int amount, {String type = 'income'}) =>
        {'type': type, 'category': category, 'amount': amount, 'date': '2026-12-27'};
    final steps = [row('Lương', 5000000), row('Ăn uống', 35000, type: 'expense'), row('Thưởng', 200000)];
    final saved = <J>[], sent = <String>[];
    http.Response reply(Object body) => http.Response(jsonEncode(body), 200,
        headers: {'content-type': 'application/json; charset=utf-8'});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
        client: MockClient((request) async {
      final path = request.url.path;
      if (path.endsWith('/state')) {
        return reply({'revision': 2, 'data': {'transactions': [
          for (final (i, row) in saved.indexed) {'id': '$i', ...row},
        ]}});
      }
      final body = jsonDecode(utf8.decode(request.bodyBytes));
      if (path.endsWith('/confirm')) {
        saved.add(body['action']['arguments']);
        return reply({'saved': true, 'transactionIds': ['${saved.length - 1}']});
      }
      final step = steps[sent.length];
      sent.add(body['messages'].last['content']);
      return reply({
        if (sent.length < steps.length) 'next': 'Ghi tiếp phần còn lại',
        'proposal': {'message': 'Check', 'title': '', 'dueAt': '', 'timeZone': '',
          'action': {'name': 'record_transaction', 'arguments': step, 'signature': 'test'}},
      });
    }));
    await t.pumpWidget(ReviewApp(book));
    await t.pumpAndSettle();
    final home = t.state<ReviewHome>(find.byType(ReviewApp));
    home.update(() {
      home.active = true;
      book.token = 'test-session';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    Future<void> say(String text) async {
      await t.enterText(find.byKey(const ValueKey('assistant-input')), text);
      await t.pump();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
    }

    await say('ghi lương, ăn uống và thưởng giúp mình');
    expect(saved, isEmpty);
    await say('ừ');
    expect(sent, ['ghi lương, ăn uống và thưởng giúp mình', 'Ghi tiếp phần còn lại']);
    expect(saved, [steps[0]], reason: 'Khoản tự làm tiếp không được tự ghi');
    expect(home.decision, isNotNull);
    await say('ừ');
    expect(saved, steps.take(2));
    expect(sent, hasLength(3));
    await say('thôi');
    expect(saved, steps.take(2));
    expect(sent, hasLength(3), reason: 'Từ chối thì dừng, không tự gửi thêm');
  });
}
