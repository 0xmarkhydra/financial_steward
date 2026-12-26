import 'dart:async';
import 'dart:convert';
import 'package:app/book.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

const ownerA = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
const channel = MethodChannel('cloud.financialsteward.app/notifications');

class MemoryDevice extends DeviceSession {
  String? saved;

  @override
  bool get supported => true;

  @override
  Future<String?> read(String url) async => saved;

  @override
  Future<void> write(String url, String token) async => saved = token;

  @override
  Future<void> clear(String url) async => saved = null;

  @override
  Future<bool> available() async => true;

  @override
  Future<bool> authenticate() async => true;
}

class MemoryNotifications {
  final leases = <String, String>{};
  final pending = <String, String>{ownerA: 'old-notification'};
  bool failClear = false;

  Future<Object?> handle(MethodCall call) async {
    final arguments = Map<String, dynamic>.from(call.arguments as Map);
    final owner = arguments['owner'] as String;
    final session = arguments['session'] as String;
    if (call.method == 'bind') {
      leases[owner] = session;
      return true;
    }
    if (leases[owner] != session) {
      if (call.method == 'clear' || call.method == 'disable') return false;
      throw PlatformException(code: 'stale-session');
    }
    if (call.method == 'status') {
      return {'permission': 'authorized', 'enabled': true};
    }
    if (call.method == 'clear' || call.method == 'disable') {
      if (failClear) throw PlatformException(code: 'cleanup-failed');
      if (leases[owner] == session) pending.remove(owner);
      return true;
    }
    if (call.method == 'replace') {
      pending[owner] = 'replacement';
      return true;
    }
    throw PlatformException(code: 'unexpected-method');
  }
}

class ExpirySteward extends Steward {
  const ExpirySteward(this.book, {super.key});
  final Book book;

  @override
  State<Steward> createState() => ExpiryHome();
}

class ExpiryHome extends Home {
  @override
  Book get b => (widget as ExpirySteward).book;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const photoChannel = MethodChannel('cloud.financialsteward.app/chat_photos');
  setUp(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, (call) async => call.method == 'pendingDeletes' ? <String>[] : null));
  tearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, null));
  testWidgets('Chuyển nguồn nhắc: giữ lịch đến khi có bằng chứng, xử lý mất phản hồi và đổi phiên', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      SharedPreferences.setMockInitialValues({});
      var mode = 'timeout';
      var local = true, server = false, confirmations = 0;
      late Book book;
      book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: MemoryDevice(),
        client: MockClient((request) async {
          if (request.url.path.endsWith('notification-snapshot')) {
            return http.Response('{"total":0,"reminders":[]}', 200);
          }
          expect(request.url.path, '/api/v1/push/remote');
          if (request.method == 'DELETE') {
            if (mode == 'offline') throw http.ClientException('offline');
            server = false;
          } else if (request.method == 'POST') {
            final data = jsonDecode(request.body);
            if (!data.containsKey('proof')) {
              if (data['renew'] == true) {
                expect(local, false);
                if (mode == 'current') return http.Response('{"enabled":true}', 200);
              } else {
                expect(local, isTrue);
              }
              return http.Response('{"pending":true}', 202);
            }
            expect(data['localDisabled'], true);
            expect(local, false);
            confirmations++;
            if (data['renew'] == true) {
              server = true;
              return http.Response('{"enabled":true}', 200);
            }
            server = mode != 'rejected';
            throw http.ClientException('lost response');
          }
          return http.Response(jsonEncode({'enabled':server}), 200);
        }));
      book.userId = ownerA;
      book.token = 'fixture';
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
        switch (call.method) {
          case 'status': return {'enabled':local,'permission':'authorized','remoteCapable':true,'remoteOnly':!local};
          case 'remoteToken': return {'token':'device','environment':'sandbox'};
          case 'remoteProof':
            if (mode == 'switch') book.userId = 'other';
            return mode == 'timeout' ? null : 'a' * 43;
          case 'suspendLocal': local = false;
          case 'disable': expect(server, false); local = false;
          case 'enable':
            expect(server, false);
            local = true;
            return {'enabled':true, 'permission':'authorized'};
        }
        return true;
      });
      await expectLater(book.changeRemoteSource(true), throwsA(contains('vẫn được giữ')));
      expect(local, true);
      mode = 'switch';
      await expectLater(book.changeRemoteSource(true), throwsA(contains('Phiên')));
      expect(local, true);
      expect(confirmations, 0);
      book.userId = ownerA;
      mode = 'rejected';
      await expectLater(book.changeRemoteSource(true), throwsA(contains('khôi phục')));
      expect(local, true);
      mode = 'lost';
      await book.changeRemoteSource(true);
      expect(server, true);
      expect(local, false);
      final before = confirmations;
      mode = 'current';
      await book.changeRemoteSource(true, renew: true);
      expect(confirmations, before);
      mode = 'rotated';
      server = false;
      var checks = 0;
      await expectLater(book.changeRemoteSource(true, renew: true,
          inForeground: () => ++checks == 1), throwsA(contains('Giữ Cú mở')));
      expect(confirmations, before);
      await book.changeRemoteSource(true, renew: true);
      expect(confirmations, before + 1);
      expect(server, true);
      expect(local, false);
      mode = 'offline';
      await expectLater(book.changeRemoteSource(false), throwsA(anything));
      expect(local, false);
      mode = 'online';
      await book.changeRemoteSource(false);
      expect(server, false);
      expect(local, true);
      await book.changeRemoteSource(true);
      expect(server, true);
      await book.disableNotifications(remote: true);
      expect(server, false);
      expect(local, false);
      book.dispose();
    } finally {
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, null);
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('phiên iOS cũ hết hạn cảnh báo lịch chưa thể xóa', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      final device = MemoryDevice()..saved = 'expired-legacy-token';
      final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
          client: MockClient((_) async => http.Response('{}', 401)));
      await expectLater(book.restoreSession(), throwsA(isA<String>().having(
          (message) => message, 'cảnh báo', contains('tắt thông báo trong Cài đặt iPhone'))));
      expect(device.saved, 'expired-legacy-token');
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('phiên cũ cần gắn lease trước khi dọn lịch sau khi hết hạn', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
    final device = MemoryDevice()..saved = 'legacy-token';
    final notifications = MemoryNotifications();
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, notifications.handle);
    addTearDown(() => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
    var expired = false;
    Book makeBook() => Book(
      web: false, apiUrl: 'https://api.example.test', deviceSession: device,
      client: MockClient((request) async {
        if (expired) return http.Response('{}', 401);
        if (request.url.path.endsWith('/me')) {
          return http.Response(jsonEncode({'user': {'id': ownerA, 'email': 'a@example.invalid'}}), 200);
        }
        return http.Response(jsonEncode({'data': {}, 'revision': 1}), 200);
      }),
    );
    final restored = makeBook();
    expect(await restored.restoreSession(), true);
    expired = true;
    await expectLater(makeBook().restoreSession(), throwsA(anything));
    expect(notifications.pending, contains(ownerA));
    expect(device.saved, isNotNull);
    expired = false;
    await restored.notificationStatus();
    expired = true;
    expect(await makeBook().restoreSession(), false);
    expect(notifications.pending, isNot(contains(ownerA)));
    expect(device.saved, isNull);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  Future<(ExpiryHome, MemoryDevice, MemoryNotifications)> signedIn(
    WidgetTester tester,
    Future<http.Response> Function(http.Request) response,
  ) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final device = MemoryDevice();
    final notifications = MemoryNotifications();
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      channel,
      notifications.handle,
    );
    addTearDown(() => tester.binding.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, null));
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient(response),
    );
    await tester.pumpWidget(ExpirySteward(book));
    await tester.pumpAndSettle();
    final home = tester.state<ExpiryHome>(find.byType(ExpirySteward));
    home.update(() {
      book.token = 'token-a';
      book.userId = ownerA;
      book.data['private'] = 'Dữ liệu tài chính A';
      home.active = true;
    });
    device.saved = 'token-a';
    return (home, device, notifications);
  }

  testWidgets('401 khi khôi phục xóa lịch của phiên đã lưu', (tester) async {
    try {
    final (home, device, notifications) = await signedIn(
      tester,
      (_) async => http.Response('{}', 401),
    );
    await home.b.notificationStatus();
    expect(await home.b.enableRememberedSession(), true);
    final restored = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient((_) async => http.Response('{}', 401)),
    );
    expect(await restored.restoreSession(), false);
    expect(notifications.pending, isNot(contains(ownerA)));
    expect(device.saved, isNull);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('khôi phục hết hạn giữ phiên lưu khi dọn lịch thất bại', (tester) async {
    try {
      final (home, device, notifications) = await signedIn(tester, (_) async => http.Response('{}', 401));
      await home.b.notificationStatus();
      expect(await home.b.enableRememberedSession(), true);
      notifications.failClear = true;
      final restored = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
          client: MockClient((_) async => http.Response('{}', 401)));
      await expectLater(restored.restoreSession(), throwsA(anything));
      expect(device.saved, isNotNull);
      expect(notifications.pending, contains(ownerA));
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('khôi phục cũ không xóa lịch phiên mới cùng tài khoản', (tester) async {
    try {
      final (home, device, notifications) = await signedIn(tester, (_) async => http.Response('{}', 401));
      await home.b.notificationStatus();
      expect(await home.b.enableRememberedSession(), true);
      notifications.leases[ownerA] = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
      notifications.pending[ownerA] = 'new-notification';
      final restored = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: device,
          client: MockClient((_) async => http.Response('{}', 401)));
      await expectLater(restored.restoreSession(), throwsA(anything));
      expect(notifications.pending[ownerA], 'new-notification');
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('401 khi đồng bộ xóa lịch của phiên hết hạn', (tester) async {
    try {
      final (home, _, notifications) = await signedIn(
        tester,
        (request) async {
          expect(request.url.path, '/api/v1/reminders/notification-snapshot');
          return http.Response('{}', 401);
        },
      );
      await expectLater(home.b.syncNotifications(), throwsA(
        isA<SessionApiError>().having((e) => e.status, 'status', 401),
      ));
      expect(notifications.pending, isNot(contains(ownerA)));
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('503 khi đồng bộ giữ nguyên phiên và lịch', (tester) async {
    try {
      final (home, device, notifications) = await signedIn(
        tester,
        (request) async => http.Response('{}', 503),
      );
      await expectLater(home.b.syncNotifications(), throwsA(
        isA<SessionApiError>().having((e) => e.status, 'status', 503),
      ));
      expect(notifications.pending[ownerA], 'old-notification');
      expect(device.saved, 'token-a');
      expect(home.b.token, 'token-a');
      expect(home.b.data['private'], 'Dữ liệu tài chính A');
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('401 báo lỗi xóa thông báo khi lịch cũ chưa được dọn', (tester) async {
    try {
      final (home, _, notifications) = await signedIn(
        tester,
        (request) async => http.Response('{}', 401),
      );
      notifications.failClear = true;
      await expectLater(home.b.syncNotifications(), throwsA(
        isA<SessionApiError>()
            .having((e) => e.status, 'status', 401)
            .having((e) => e.message.toLowerCase(), 'message', contains('thông báo')),
      ));
      expect(notifications.pending[ownerA], 'old-notification');
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('401 của đồng bộ trước vẫn xóa lịch khi đồng bộ khác đang chờ', (tester) async {
    try {
      final firstSent = Completer<void>(), secondSent = Completer<void>();
      final firstResponse = Completer<http.Response>(), secondResponse = Completer<http.Response>();
      var requests = 0;
      final (home, _, notifications) = await signedIn(tester, (request) {
        requests++;
        if (requests == 1) {
          firstSent.complete();
          return firstResponse.future;
        }
        secondSent.complete();
        return secondResponse.future;
      });
      final first = home.b.syncNotifications();
      await firstSent.future;
      final second = home.b.syncNotifications();
      await secondSent.future;
      final firstFailure = expectLater(first, throwsA(
        isA<SessionApiError>().having((e) => e.status, 'status', 401),
      ));
      firstResponse.complete(http.Response('{}', 401));
      await firstFailure;
      final after401 = notifications.pending[ownerA];
      secondResponse.complete(http.Response(
        '{"reminders":[{"id":"cccccccc-cccc-4ccc-8ccc-cccccccccccc",'
        '"dueAt":"2099-01-02T02:30:00Z","revision":1}],"total":1}',
        200,
      ));
      await second;
      expect(after401, isNull);
      expect(notifications.pending, isNot(contains(ownerA)));
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('401 cũ không xóa lịch hoặc phiên mới cùng tài khoản', (tester) async {
    try {
      final sent = Completer<void>();
      final response = Completer<http.Response>();
      final (home, device, notifications) = await signedIn(tester, (request) {
        sent.complete();
        return response.future;
      });
      final oldRefresh = home.refreshNotifications();
      await sent.future;
      home.update(() {
        home.b.sample();
        home.b.token = 'token-b';
        home.b.userId = ownerA;
        home.b.data['private'] = 'Dữ liệu tài chính B';
        home.active = true;
      });
      device.saved = 'token-b';
      await home.b.notificationStatus();
      notifications.pending[ownerA] = 'new-notification';
      response.complete(http.Response('{}', 401));
      await oldRefresh;
      await tester.pumpAndSettle();
      expect(notifications.pending[ownerA], 'new-notification');
      expect(device.saved, 'token-b');
      expect(home.active, isTrue);
      expect(home.b.token, 'token-b');
      expect(home.b.data['private'], 'Dữ liệu tài chính B');
      expect(home.error, isEmpty);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('401 được báo là hết phiên thay vì lỗi mạng', (tester) async {
    try {
      final (home, device, _) = await signedIn(
        tester,
        (request) async => http.Response('{}', 401),
      );
      await home.refreshNotifications();
      await tester.pumpAndSettle();
      expect(home.error.toLowerCase(), contains('phiên'));
      expect(home.error.toLowerCase(), isNot(contains('mạng')));
      expect(home.active, isFalse);
      expect(home.b.token, isEmpty);
      expect(device.saved, isNull);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });
}
