import 'dart:async';
import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class WaitApp extends Steward {
  const WaitApp(this.book, {super.key});
  final Book book;
  @override
  State<Steward> createState() => WaitHome();
}

class WaitHome extends Home {
  @override
  Book get b => (widget as WaitApp).book;
}

class NoDevice extends DeviceSession {
  @override
  bool get supported => false;
}

void main() {
  late Completer<http.Response> slow;
  http.Response reply(Object body) => http.Response(jsonEncode(body), 200,
      headers: {'content-type': 'application/json; charset=utf-8'});

  Future<WaitHome> open(WidgetTester t) async {
    slow = Completer();
    FlutterSecureStorage.setMockInitialValues({});
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
        client: MockClient((_) => slow.future));
    await t.pumpWidget(WaitApp(book));
    await t.pumpAndSettle();
    final home = t.state<WaitHome>(find.byType(WaitApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'test';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
    });
    await t.pumpAndSettle();
    return home;
  }

  testWidgets('đang tải vẫn chuyển màn hình được, không thanh loading, không xô lệch', (t) async {
    final home = await open(t);
    final before = t.getTopLeft(find.byTooltip('Lịch sử trò chuyện'));
    final wait = home.load(home.b.reload);
    await t.pump(const Duration(milliseconds: 100));
    expect(find.byType(LinearProgressIndicator), findsNothing);
    expect(t.getTopLeft(find.byTooltip('Lịch sử trò chuyện')), before);
    await t.tap(find.text('Lịch tài chính'));
    await t.pump(const Duration(seconds: 1));
    expect(home.tab, 0);
    expect(find.text('Đang tải…'), findsOneWidget);
    slow.complete(reply({'revision': 1, 'data': {}}));
    await wait;
    await t.pumpAndSettle();
    expect(find.text('Đang tải…'), findsNothing);
  });

  testWidgets('đã sang màn hình khác thì lịch sử không tự bật lên', (t) async {
    final home = await open(t);
    home.history();
    await t.pump();
    home.go(0);
    slow.complete(reply({'chats': []}));
    // Photo clean-up reads the real disk first.
    for (var i = 0; i < 40 && home.loading; i++) {
      await t.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 25)));
      await t.pump();
    }
    await t.pumpAndSettle();
    expect(find.text('Chưa có cuộc trò chuyện nào.'), findsNothing);
    expect(home.loading, isFalse);
  });

  testWidgets('đang lưu vẫn dùng được app; lần lưu thứ hai bị chặn và có lời báo', (t) async {
    final home = await open(t);
    var saves = 0;
    final hold = Completer<void>();
    final first = home.run(() async { saves++; await hold.future; });
    await t.pump();
    await home.run(() async => saves++);
    await t.pump(const Duration(milliseconds: 500));
    expect(saves, 1);
    expect(find.textContaining('Cú đang lưu việc trước'), findsOneWidget);
    home.go(0);
    await t.pump();
    expect(home.tab, 0);
    hold.complete();
    await first;
    await t.pumpAndSettle();
    await home.run(() async => saves++);
    expect(saves, 2);
  });

  testWidgets('nhắn trước khi chat cũ tải xong thì không bị ghi đè', (t) async {
    final home = await open(t);
    final wait = home.openLatest();
    home.update(() => home.chat.add('Bạn · trà sữa 50k'));
    slow.complete(reply({'conversationId': 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaab',
      'messages': [{'role': 'user', 'content': 'tin cũ'}]}));
    await wait;
    await t.pump();
    expect(home.chat, ['Bạn · trà sữa 50k']);
  });
}
