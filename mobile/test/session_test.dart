import 'dart:convert';
import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

void main() {
  const api = 'https://api.example.test';
  test('AI context errors are recognized without displaying upstream text', () async {
    for (final stream in [false, true]) {
      final client = MockClient((_) async => stream
          ? http.Response('{"tool":"list_financial_records"}\n{"error":"context_length_exceeded"}\n', 200,
              headers: {'content-type': 'application/x-ndjson'})
          : http.Response('{"code":"context_length_exceeded","error":"private secret"}', 422));
      final book = Book(client: client, web: true, apiUrl: api);
      await expectLater(
        book.api('ai/chat', method: 'POST', onDelta: (_) {}),
        throwsA(isA<SessionApiError>()
          .having((e) => e.status, 'status', 422)
          .having((e) => e.message, 'message', 'context_length_exceeded')),
      );
    }
  });
  test('web login and fresh app restore without a Dart bearer token', () async {
    var cookie = false;
    final client = MockClient((req) async {
      expect(req.headers['X-Steward-Web'], '1');
      expect(req.headers.containsKey('Authorization'), false);
      final path = req.url.path;
      if (path.endsWith('/login')) {
        cookie = true;
        return http.Response(
          jsonEncode({
            'user': {'email': 'test@example.invalid'},
          }),
          200,
        );
      }
      if (!cookie) return http.Response('{}', 401);
      if (path.endsWith('/logout')) {
        cookie = false;
        return http.Response('{}', 200);
      }
      if (path.endsWith('/me')) {
        return http.Response(
          jsonEncode({
            'user': {'email': 'test@example.invalid'},
          }),
          200,
        );
      }
      return http.Response(
        jsonEncode({
          'data': {'transactions': []},
          'revision': 7,
        }),
        200,
      );
    });
    final first = Book(client: client, web: true, apiUrl: api);
    expect(await first.restoreSession(), false);
    await first.signIn('test@example.invalid', 'secret', false);
    expect(first.demo, false);
    expect(first.token, isEmpty);
    final reopened = Book(client: client, web: true, apiUrl: api);
    expect(await reopened.restoreSession(), true);
    expect(reopened.email, 'test@example.invalid');
    expect(reopened.revision, 7);
    await reopened.api('auth/logout', method: 'POST');
    expect(
      await Book(client: client, web: true, apiUrl: api).restoreSession(),
      false,
    );
  });
  test(
    'temporary server outage is not treated as expired credentials',
    () async {
      final book = Book(
        client: MockClient((_) async => http.Response('{}', 503)),
        web: true,
        apiUrl: api,
      );
      await expectLater(
        book.restoreSession(),
        throwsA(isA<SessionApiError>().having((e) => e.status, 'status', 503)),
      );
    },
  );
}
