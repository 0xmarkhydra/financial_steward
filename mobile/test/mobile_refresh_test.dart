import 'dart:convert';
import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter/services.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'native_session_test.dart' show FakeDevice;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const photoChannel = MethodChannel('cloud.financialsteward.app/chat_photos');
  setUp(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, (call) async => call.method == 'pendingDeletes' ? <String>[] : null));
  tearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, null));
  test(
    'Hai lỗi 401 chỉ đổi token một lần, mở lại app gia hạn trước khi tải',
    () async {
      final device = FakeDevice();
      const user = {
        'id': 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
        'email': 'test@example.invalid',
      };
      var count = 0, expired = false, offline = false;
      String? lostKey;
      String access() => 'a' * 42 + '$count';
      String refresh() => 'r' * 42 + '$count';
      Book open() => Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: device,
        client: MockClient((r) async {
          final path = r.url.pathSegments.last;
          if (path == 'login' || path == 'refresh') {
            expect(r.headers['Authorization'], isNull);
            if (path == 'refresh') {
              final args = jsonDecode(r.body);
              expect(args['retryKey'], jsonDecode(device.saved!)['retryKey']);
              expect(args['refreshToken'], refresh());
              if (count == 1 && !offline && lostKey == null) {
                lostKey = args['retryKey'];
                throw http.ClientException('lost rotation response');
              }
              if (count == 1 && !offline) expect(args['retryKey'], lostKey);
              if (offline) return http.Response('{}', 503);
              count++;
              expired = false;
            } else {
              expect(jsonDecode(r.body)['device'], isNotNull);
            }
            return http.Response(
              jsonEncode({
                'user': user,
                'token': access(),
                'refreshToken': refresh(),
                'expiresIn': 900,
              }),
              200,
            );
          }
          if (expired) return http.Response('{}', 401);
          expect(r.headers['Authorization'], 'Bearer ${access()}');
          return http.Response(
            jsonEncode({
              'user': user,
              'data': {'transactions': []},
              'revision': 1,
            }),
            200,
          );
        }),
      );
      final b = open();
      await b.signIn(user['email']!, 'password', false);
      expect(b.remembered, isTrue);
      expect(b.lockEnabled, isFalse);
      expect(device.saved, isNot(contains('password')));
      device.unlocked = false;
      expect(await open().restoreSession(), isTrue);
      expect(await b.setDeviceLock(true), isFalse);
      device.unlocked = true;
      expect(await b.setDeviceLock(true), isTrue);
      final lease = b.notificationLease;
      expired = true;
      await Future.wait([b.api('me'), b.api('state')]);
      expect(count, 1);
      final saved = jsonDecode(device.saved!);
      expect(saved['refreshToken'], refresh());
      expect(saved['locked'], isTrue);
      device.unlocked = false;
      await expectLater(open().restoreSession(), throwsA(isA<String>()));
      expect(await b.setDeviceLock(false), isFalse);
      expect(jsonDecode(device.saved!)['locked'], isTrue);
      device.unlocked = true;
      saved['renewAt'] = '2000-01-01T00:00:00Z';
      device.saved = jsonEncode(saved);
      offline = true;
      await expectLater(
        open().restoreSession(),
        throwsA(isA<SessionApiError>()),
      );
      expect(device.saved, jsonEncode(saved));
      offline = false;
      final restored = open();
      expect(await restored.restoreSession(), true);
      expect(count, 2);
      expect(lostKey, isNotEmpty);
      expect(jsonDecode(device.saved!)['retryKey'], isNot(lostKey));
      expect(restored.notificationLease, lease);
      expect(restored.lockEnabled, isTrue);
      expect(await restored.setDeviceLock(false), isTrue);
      device.unlocked = false;
      final reopened = open();
      expect(await reopened.restoreSession(), isTrue);
      expect(reopened.lockEnabled, isFalse);
      expect(reopened.notificationLease, lease);
      expired = true;
      await reopened.api('me');
      expect(count, 3);
      expect(await open().restoreSession(), isTrue);
      await reopened.clearDeviceSession();
      expect(await open().restoreSession(), isFalse);
    },
  );
}
