import 'dart:convert';
import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'native_session_test.dart' show FakeDevice;

void main() {
  test(
    'Hai lỗi 401 chỉ đổi token một lần, mở lại app gia hạn trước khi tải',
    () async {
      final device = FakeDevice();
      const user = {
        'id': 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
        'email': 'test@example.invalid',
      };
      var count = 0, expired = false, offline = false;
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
              expect(jsonDecode(r.body)['refreshToken'], refresh());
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
      expect(await b.enableRememberedSession(), isTrue);
      final lease = b.notificationLease;
      expired = true;
      await Future.wait([b.api('me'), b.api('state')]);
      expect(count, 1);
      final saved = jsonDecode(device.saved!);
      expect(saved['refreshToken'], refresh());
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
      expect(restored.notificationLease, lease);
    },
  );
}
