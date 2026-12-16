import 'dart:async';

import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

void main() {
  for (final path in ['ai/reminder-proposal', 'reminders']) {
    testWidgets('$path vẫn kết thúc khi máy chủ không phản hồi', (tester) async {
      final response = Completer<http.Response>();
      final book = Book(web: false, apiUrl: 'https://api.example.test', client: MockClient((_) => response.future));
      Object? outcome;
      book.api(path).then<void>((value) { outcome = value; }, onError: (Object error) { outcome = error; });
      await tester.pump(Duration(seconds: path == 'reminders' ? 16 : 31));
      expect(outcome, isA<TimeoutException>());
      response.complete(http.Response('{}', 200));
      await tester.pump();
    });
  }
  testWidgets('phản hồi AI sau 16 giây vẫn được nhận', (tester) async {
    final response = Completer<http.Response>();
    final book = Book(web: false, apiUrl: 'https://api.example.test', client: MockClient((_) => response.future));
    Object? outcome;
    book.api('ai/reminder-proposal', method: 'POST').then<void>(
      (value) { outcome = value; },
      onError: (Object error) { outcome = error; },
    );
    await tester.pump(const Duration(seconds: 16));
    response.complete(http.Response('{"ok":true}', 200));
    await tester.pump();
    expect(outcome, {'ok': true});
  });
}
