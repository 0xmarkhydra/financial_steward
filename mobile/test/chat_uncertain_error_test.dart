import 'dart:async';
import 'dart:convert';

import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

void main() {
  testWidgets('lỗi phản hồi không rõ giữ tin và cảnh báo kiểm tra sổ', (t) async {
    SharedPreferences.setMockInitialValues({});
    var calls = 0;
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: NoDevice(),
      client: MockClient((request) async {
        if (request.method == 'POST' && request.url.path.endsWith('/ai/chats')) return http.Response('{}', 200);
        calls++;
        throw TimeoutException('response lost');
      }),
    );
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'session';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      home.message.text = 'Ghi tiền ăn 100 nghìn';
    });
    home.ask(home.message.text);
    await t.pumpAndSettle();
    expect(calls, 1);
    expect(home.message.text, 'Ghi tiền ăn 100 nghìn');
    expect(home.chat.last, contains('kiểm tra lịch sử'));
    expect(home.chat.last, contains('sổ'));
    expect(home.chat.last, contains('trước khi'));
  });

  testWidgets('stream bị ngắt sau khi gọi công cụ cảnh báo kiểm tra sổ', (t) async {
    SharedPreferences.setMockInitialValues({});
    final chunks = StreamController<List<int>>();
    var calls = 0;
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: NoDevice(),
      client: MockClient.streaming((request, __) async {
        if (request.url.path.endsWith('/ai/chats')) return http.StreamedResponse(Stream.value(utf8.encode('{}')), 200);
        calls++;
        return http.StreamedResponse(chunks.stream, 200,
            headers: {'content-type': 'application/x-ndjson'});
      }),
    );
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final home = t.state<AIChatHome>(find.byType(AIChatApp));
    home.update(() {
      home.active = true;
      home.tab = 2;
      book.token = 'session';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      home.message.text = 'Ghi tiền ăn 100 nghìn';
    });
    home.ask(home.message.text);
    await t.pump();
    chunks.add(utf8.encode('{"tool":"record_expense"}\n{"delta":"Đang ghi"}\n'));
    await t.pump();
    chunks.addError(StateError('connection lost'));
    unawaited(chunks.close());
    await t.pumpAndSettle();
    expect(calls, 1);
    expect(home.message.text, 'Ghi tiền ăn 100 nghìn');
    expect(home.chat.last, contains('kiểm tra lịch sử'));
    expect(home.chat.last, contains('sổ'));
    expect(home.chat.last, contains('trước khi'));
  });
}
