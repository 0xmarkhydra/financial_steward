import 'dart:convert';
import 'dart:async';
import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class FakeDevice extends DeviceSession {
  String? saved;
  bool unlocked = true;
  @override
  bool get supported => true;
  @override
  Future<bool> available() async => true;
  @override
  Future<bool> authenticate() async => unlocked;
  @override
  Future<String?> read(String url) async => saved;
  @override
  Future<void> write(String url, String token) async => saved = token;
  @override
  Future<void> clear(String url) async => saved = null;
}

void main() {
  test('khôi phục thành công cũ không mở lại sau khi phiên mới thay thế', () async {
    final device = FakeDevice()..saved = 'old-token';
    final sent = Completer<void>(), reply = Completer<http.Response>();
    final old = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((req) async {
          if (req.url.path.endsWith('/me')) {
            return http.Response(jsonEncode({'user': {'id': 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', 'email': 'old@example.invalid'}}), 200);
          }
          sent.complete();
          return reply.future;
        }));
    final newer = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((_) async => http.Response('{}', 200)));
    final restoring = old.restoreSession();
    await sent.future;
    newer.token = 'new-token';
    expect(await newer.enableRememberedSession(), true);
    reply.complete(http.Response(jsonEncode({'data': {'private': 'old'}, 'revision': 1}), 200));
    expect(await restoring, isNull);
    expect(old.token, isEmpty);
    expect(old.data, isNot(contains('private')));
    expect(device.saved, 'new-token');
  });

  test('khôi phục cũ không xóa phiên mới của Book khác', () async {
    final device = FakeDevice()..saved = 'old-token';
    final sent = Completer<void>(), reply = Completer<http.Response>();
    final old = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((_) { sent.complete(); return reply.future; }));
    final newer = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
        client: MockClient((_) async => http.Response('{}', 200)));
    final restoring = old.restoreSession();
    await sent.future;
    newer.token = 'new-token';
    expect(await newer.enableRememberedSession(), true);
    reply.complete(http.Response('{}', 401));
    expect(await restoring, isNull);
    expect(device.saved, 'new-token');
  });

  test(
    'native restore requires device authentication and removes expired token',
    () async {
      final device = FakeDevice();
      var expired = false;
      var requests = 0;
      final client = MockClient((req) async {
        requests++;
        if (req.url.path.endsWith('/login')) {
          return http.Response(
            jsonEncode({
              'token': 'test-token',
              'user': {'email': 'test@example.invalid'},
            }),
            200,
          );
        }
        expect(req.headers['Authorization'], 'Bearer test-token');
        if (expired) return http.Response('{}', 401);
        if (req.url.path.endsWith('/me')) {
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
            'revision': 1,
          }),
          200,
        );
      });
      Book newBook() => Book(
        client: client,
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: device,
      );
      final book = newBook();
      await book.signIn('test@example.invalid', 'test-only', false);
      expect(device.saved, isNull);
      expect(await book.enableRememberedSession(), true);
      expect(device.saved, 'test-token');
      device.unlocked = false;
      final n = requests;
      final locked = newBook();
      await expectLater(locked.restoreSession(), throwsA(isA<String>()));
      expect(requests, n);
      expect(locked.token, isEmpty);
      device.unlocked = true;
      final restored = newBook();
      expect(await restored.restoreSession(), true);
      expect(restored.remembered, true);
      expect(restored.email, 'test@example.invalid');
      expired = true;
      expect(await newBook().restoreSession(), false);
      expect(device.saved, isNull);
    },
  );

  test('web never accesses native persistent storage', () async {
    final device = FakeDevice()..saved = 'native-secret';
    final book = Book(
      web: true,
      deviceSession: device,
      apiUrl: 'https://api.example.test',
      client: MockClient((_) async => http.Response('{}', 401)),
    );
    expect(await book.restoreSession(), false);
    expect(await book.enableRememberedSession(), false);
    expect(device.saved, 'native-secret');
  });
}
