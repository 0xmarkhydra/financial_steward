import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'dart:async';
import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';

class FailingDevice extends DeviceSession {
  String? saved;
  bool failClear = false, failReminderClear = false;
  final reminders = <String, String>{};
  Completer<void>? reminderClearStarted, allowReminderClear;

  @override
  bool get supported => true;

  @override
  Future<String?> read(String url) async => saved;

  @override
  Future<bool> authenticate() async => true;

  @override
  Future<void> clear(String url) async {
    if (failClear) throw StateError('secure storage unavailable');
    saved = null;
  }

  @override
  Future<void> clearReminder(String url, String userId) async {
    if (failReminderClear) throw StateError('secure storage unavailable');
    reminderClearStarted?.complete();
    if (allowReminderClear != null) await allowReminderClear!.future;
    reminders.remove('$url:$userId');
  }
}

class TestSteward extends Steward {
  const TestSteward(this.book, {super.key});
  final Book book;

  @override
  State<Steward> createState() => TestHome();
}

class TestHome extends Home {
  @override
  Book get b => (widget as TestSteward).book;
}
class PhotoTestBook extends Book {
  PhotoTestBook({required super.apiUrl, required super.deviceSession, required super.client}): super(web:false);
  @override
  bool get supportsChatPhotos => true;
}

void main() {
  setUp(() {
    FlutterSecureStorage.setMockInitialValues({});
    const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async => call.method == 'pendingDeletes' ? <String>[] : null);
  });
  tearDown(() {
    const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null);
  });
  testWidgets('Apple: chỉ dùng phản hồi đúng lần đăng nhập trên iPhone', (t) async {
    await t.pumpWidget(const MaterialApp(home: SizedBox()));
    final context = t.element(find.byType(SizedBox).last);
    const channel = MethodChannel('com.aboutyou.dart_packages.sign_in_with_apple');
    final messenger = TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger;
    addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
    for (final wrong in ['state', 'nonce', 'format', '']) {
      messenger.setMockMethodCallHandler(channel, (call) async {
        final request = (call.arguments as List).single as Map;
        expect(request['state'], isNot(request['nonce']));
        final data = base64UrlEncode(utf8.encode(jsonEncode({'nonce': wrong == 'nonce' ? 'old' : request['nonce']})));
        return {'type': 'appleid', 'authorizationCode': 'test',
          'identityToken': wrong == 'format' ? 'a.!.b' : 'a.$data.b',
          'state': wrong == 'state' ? 'old' : request['state']};
      });
      final proof = socialProof(context, 'apple');
      if (wrong.isEmpty) {
        expect((await proof)?['provider'], 'apple');
      } else {
        await expectLater(proof, throwsA('Phiên xác thực Apple không khớp.'));
      }
    }
  }, variant: TargetPlatformVariant.only(TargetPlatform.iOS));

  testWidgets('Phiên web: hủy giữ đăng nhập, xác nhận chỉ thu hồi phiên khác', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(320, 650);
    addTearDown(t.view.resetDevicePixelRatio);
    addTearDown(t.view.resetPhysicalSize);
    var revoked = false;
    final book = Book(web: false, apiUrl: 'https://api.example.test',
      deviceSession: FailingDevice(), client: MockClient((r) async {
        if (r.method == 'DELETE') {
          expect(r.url.path, '/api/v1/auth/devices/browser');
          revoked = true;
          return http.Response('{"ok":true}', 200);
        }
        if (!r.url.path.endsWith('/auth/devices')) return http.Response('{}', 401);
        expect(r.url.queryParameters['all'], '1');
        const date = '2026-12-19T04:10:00Z';
        return http.Response(jsonEncode({'devices': [
          {'current': true,'device':'Android','createdAt':date,'id':'here'},
          if (!revoked) {'current':false,'device':'Web','createdAt':date,'expiresAt':'2027-01-18T04:10:00Z','id':'browser'},
        ]}), 200);
      }));
    await t.pumpWidget(TestSteward(book));
    await t.pumpAndSettle();
    final home = t.state<TestHome>(find.byType(TestSteward));
    home.update(() {
      book.token = 'test';
      book.userId = 'account';
      home.day = book.today;
      home.active = true;
    });
    await t.pumpAndSettle();
    await t.tap(find.text('Trợ lý'));
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Cài đặt'));
    await t.pumpAndSettle();
    final sessions = find.text('Thiết bị đăng nhập');
    await t.ensureVisible(sessions);
    await t.tap(sessions);
    await t.pumpAndSettle();
    expect(home.error, isEmpty);
    expect(find.text('Android · Phiên này'), findsOneWidget);
    expect(find.textContaining('Hết hạn:'), findsOneWidget);
    for (final answer in ['Hủy', 'Đăng xuất']) {
      expect(revoked, isFalse);
      await t.tap(find.byTooltip('Đăng xuất thiết bị'));
      await t.pumpAndSettle();
      await t.tap(find.text(answer).last);
      await t.pumpAndSettle();
    }
    expect(revoked, isTrue);
    expect(find.text('Web'), findsNothing);
    expect(find.text('Android · Phiên này'), findsOneWidget);
  });

  testWidgets('Quên mật khẩu: nhập mã, sửa lỗi, trở về đăng nhập', (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 620);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);
    final bodies = <Map>[];
    final book = Book(web: false, apiUrl: 'https://api.example.test',
      deviceSession: FailingDevice(), client: MockClient((request) async {
        if (request.url.path.endsWith('/auth/email-status')) {
          return http.Response('{"emailEnabled":true}', 200);
        }
        expect(request.url.path, '/api/v1/auth/reset-password');
        expect(request.headers.containsKey('Authorization'), isFalse);
        bodies.add(jsonDecode(request.body));
        if (bodies.length == 1) return http.Response('{"accepted":true}', 202);
        if (bodies.length == 2) return http.Response.bytes(utf8.encode('{"error":"Mã đã hết hạn."}'), 400);
        return http.Response('{"ok":true}', 200);
      }));
    await tester.pumpWidget(TestSteward(book));
    await tester.pumpAndSettle();
    Future<void> tap(String label) async {
      await tester.ensureVisible(find.text(label));
      await tester.pumpAndSettle();
      await tester.tap(find.text(label));
      await tester.pumpAndSettle();
    }
    await tap('Quên mật khẩu?');
    final fields = find.descendant(of: find.byType(BottomSheet), matching: find.byType(TextFormField));
    await tester.enterText(fields.first, 'test@example.invalid');
    await tap('Gửi mã');
    await tester.enterText(fields.at(0), 'expired');
    await tester.enterText(fields.at(1), 'new-password-123');
    await tester.enterText(fields.at(2), 'new-password-123');
    await tap('Đặt lại mật khẩu');
    expect(find.text('Mã đã hết hạn.'), findsOneWidget);
    await tester.enterText(fields.at(0), ' valid ');
    await tap('Đặt lại mật khẩu');
    await tap('Xong');
    expect(bodies.first, {'email':'test@example.invalid'});
    expect(bodies.last, {'email':'test@example.invalid','code':'valid','newPassword':'new-password-123'});
    expect(find.text('Đăng nhập'), findsOneWidget);
    expect(book.token, isEmpty);
  });

  Future<(TestHome, FailingDevice, List<String>)> signedIn(
    WidgetTester tester, {
    required int status,
    bool? deleted,
    bool photoStore = false,
    bool timeout = false,
  }) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1024, 900);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);
    final device = FailingDevice();
    final requests = <String>[];
    final client = MockClient((request) async {
        requests.add('${request.method} ${request.url.path}');
        if (timeout && request.method == 'DELETE' && request.url.path.endsWith('/account')) throw TimeoutException('test timeout');
        if (request.url.path.endsWith('/me')) {
          return http.Response('{"emailEnabled":true}', status);
        }
        if (request.url.path.endsWith('/auth/verify-email')) {
          expect(request.headers['Authorization'], 'Bearer test-session');
          if (request.body == '{}') return http.Response('{"accepted":true}', 202);
          expect(jsonDecode(request.body), {'code':'sample'});
          return http.Response('{"ok":true}', 200);
        }
        if (request.url.path.endsWith('/auth/password')) {
          expect(jsonDecode(request.body), {'password': ' old password ', 'newPassword': ' new password '});
          return http.Response('{"changed":true}', status);
        }
        return http.Response(
          request.method == 'DELETE' && status == 200
              ? jsonEncode({'deleted': deleted ?? true})
              : '{}', status);
      });
    final book = photoStore ? PhotoTestBook(
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: client,
    ) : Book(web:false,apiUrl:'https://api.example.test',deviceSession:device,client:client);
    await tester.pumpWidget(TestSteward(book));
    await tester.pumpAndSettle();
    final home = tester.state<TestHome>(find.byType(TestSteward));
    home.update(() {
      book.token = 'test-session';
      if (photoStore) book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      book.email = 'test@example.invalid';
      book.data['transactions'] = [
        {
          'id': 'test-transaction',
          'date': iso(book.today),
          'type': 'expense',
          'category': 'Confidential test item',
          'amount': 1234,
        },
      ];
      home.message.text = 'Confidential chat draft';
      home.chat.add('Confidential chat history');
      home.day = book.today;
      home.active = true;
    });
    device.failClear = true;
    await tester.pumpAndSettle();
    return (home, device, requests);
  }

  Future<void> settings(WidgetTester tester) async {
    await tester.tap(find.text('Trợ lý'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Cài đặt'));
    await tester.pumpAndSettle();
  }

  for (final scenario in ['400','403','409','timeout']) {
    testWidgets('xóa tài khoản $scenario giữ dữ liệu nếu chưa xác nhận', (tester) async {
      const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
      final calls = <String>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
        calls.add(call.method);
        if (call.method == 'pendingDeletes') return <String>[];
        return null;
      });
      addTearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      final (home, _, _) = await signedIn(tester,status: scenario == 'timeout' ? 200 : int.parse(scenario),photoStore:true,timeout:scenario=='timeout');
      await settings(tester);
      await tester.ensureVisible(find.text('Xóa tài khoản'));
      await tester.tap(find.text('Xóa tài khoản'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextFormField),'test-password');
      await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
      await tester.pumpAndSettle();
      expect(calls,contains('prepareDeleteAccount'));
      expect(calls.contains('cancelDeleteAccount'),scenario == '400' || scenario == '403');
      expect(calls,isNot(contains('commitDeleteAccount')));
      expect(home.active,isTrue);
      if (scenario == 'timeout' || scenario == '409') expect(home.error, contains('Chưa rõ tài khoản'));
    });
  }

  testWidgets('Xác minh email theo phiên hiện tại', (tester) async {
    final (home, _, requests) = await signedIn(tester, status: 200);
    await settings(tester);
    final entry = find.text('Xác minh email');
    await tester.ensureVisible(entry);
    await tester.pumpAndSettle();
    await tester.tap(entry);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Gửi mã'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('emailCode')), 'sample');
    await tester.tap(find.text('Xác minh'));
    await tester.pumpAndSettle();
    expect(find.text('Đã xác minh test@example.invalid.'), findsOneWidget);
    expect(requests.where((r) => r == 'POST /api/v1/auth/verify-email'), hasLength(2));
    expect(home.active, isTrue);
  });

  for (final status in [200, 403]) {
    testWidgets('Đổi mật khẩu giữ khoảng trắng, chỉ thoát khi thành công $status', (tester) async {
      final (home, device, requests) = await signedIn(tester, status: status);
      device.failClear = false;
      await settings(tester);
      await tester.ensureVisible(find.text('Đổi mật khẩu'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Đổi mật khẩu'));
      await tester.pumpAndSettle();
      final fields = find.byType(TextFormField);
      final inputs = find.descendant(of: fields, matching: find.byType(EditableText));
      expect(inputs, findsNWidgets(3));
      expect(tester.widgetList<EditableText>(inputs).every((x) => x.obscureText), isTrue);
      await tester.enterText(fields.at(0), ' old password ');
      await tester.enterText(fields.at(1), ' new password ');
      await tester.enterText(fields.at(2), 'wrong');
      await tester.tap(find.text('Đổi và đăng xuất'));
      await tester.pumpAndSettle();
      expect(find.text('Hai mật khẩu mới chưa khớp.'), findsOneWidget);
      await tester.enterText(fields.at(2), ' new password ');
      await tester.tap(find.text('Đổi và đăng xuất'));
      await tester.pumpAndSettle();
      expect(requests.where((r) => r == 'POST /api/v1/auth/password'), hasLength(1));
      expect(home.active, status != 200);
      expect(home.b.token.isEmpty, status == 200);
    });
  }

  for (final operation in ['Xóa tài khoản', 'Đăng xuất']) {
    testWidgets('$operation dọn dữ liệu khi xóa phiên trên thiết bị lỗi', (
      tester,
    ) async {
      final (home, _, requests) = await signedIn(tester, status: 200);
      await settings(tester);
      await tester.ensureVisible(find.text(operation));
      await tester.pumpAndSettle();
      await tester.tap(find.text(operation));
      await tester.pumpAndSettle();
      if (operation == 'Xóa tài khoản') {
        await tester.enterText(find.byType(TextFormField), 'test-password');
        await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
        await tester.pumpAndSettle();
      }

      expect(home.active, isFalse);
      expect(home.b.token, isEmpty);
      expect(home.b.data.toString(), isNot(contains('Confidential test item')));
      expect(home.message.text, isEmpty);
      expect(home.chat, isEmpty);
      expect(find.text('Đăng nhập'), findsOneWidget);
      expect(home.error.toLowerCase(), contains('phiên'));
      expect(home.error.toLowerCase(), contains('thiết bị'));
      expect(find.text(home.error), findsOneWidget);
      expect(
        requests,
        contains(
          operation == 'Xóa tài khoản'
              ? 'DELETE /api/v1/account'
              : 'POST /api/v1/auth/logout',
        ),
      );
    });
  }

  testWidgets('phiên 401 dọn dữ liệu dù không xóa được phiên thiết bị', (
    tester,
  ) async {
    final (home, _, requests) = await signedIn(tester, status: 401);
    Object? thrown;
    try {
      await home.run(home.b.reload);
    } catch (error) {
      thrown = error;
    }
    await tester.pumpAndSettle();
    expect(home.active, isFalse);
    expect(home.b.token, isEmpty);
    expect(home.b.data.toString(), isNot(contains('Confidential test item')));
    expect(home.message.text, isEmpty);
    expect(home.chat, isEmpty);
    expect(find.text('Đăng nhập'), findsOneWidget);
    expect(home.error.toLowerCase(), contains('thiết bị'));
    expect(find.text(home.error), findsOneWidget);
    expect(thrown, isNull);
    expect(requests, contains('GET /api/v1/state'));
  });

  testWidgets('401 của phiên cũ không đăng xuất phiên mới', (tester) async {
    final response = Completer<http.Response>();
    final sent = Completer<void>();
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: FailingDevice(),
      client: MockClient((_) {
        sent.complete();
        return response.future;
      }),
    );
    await tester.pumpWidget(TestSteward(book));
    await tester.pumpAndSettle();
    final home = tester.state<TestHome>(find.byType(TestSteward));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    final request = home.run(book.reload);
    await sent.future;
    home.update(() {
      book.sample();
      book.token = 'token-b';
      book.userId = 'user-b';
      book.data['private'] = 'Dữ liệu B';
      home.active = true;
    });
    response.complete(http.Response('{}', 401));
    await request;
    await tester.pumpAndSettle();
    expect(home.active, isTrue);
    expect(book.token, 'token-b');
    expect(book.data['private'], 'Dữ liệu B');
    expect(home.error, isEmpty);
  });

  testWidgets('Quay lại nhanh giữ phiên, đủ 5 phút không thao tác thì khóa', (tester) async {
    final (home, _, _) = await signedIn(tester, status: 200);
    home.b.lockEnabled = true;
    home.trackActivity();
    home.didChangeAppLifecycleState(AppLifecycleState.paused);
    expect(home.obscured, true);
    home.didChangeAppLifecycleState(AppLifecycleState.resumed);
    expect(home.deviceLocked, false);
    await tester.pump(const Duration(minutes: 5));
    expect(home.deviceLocked, true);
  });

  testWidgets('Face ID trả kết quả trước resumed vẫn mở khóa và giữ phiên', (tester) async {
    final (home, _, _) = await signedIn(tester, status: 200);
    home.b.lockEnabled = true;
    home.didChangeAppLifecycleState(AppLifecycleState.paused);
    expect(home.deviceLocked, isTrue);
    home.didChangeAppLifecycleState(AppLifecycleState.resumed);
    home.didChangeAppLifecycleState(AppLifecycleState.inactive);
    await tester.pump();
    expect(home.obscured, isTrue);
    home.didChangeAppLifecycleState(AppLifecycleState.resumed);
    expect(home.deviceLocked, isFalse);
    expect(home.obscured, isFalse);
    expect(home.b.token, 'test-session');
  });

  testWidgets('đăng xuất từ màn khóa vẫn dọn dữ liệu khi Keychain lỗi', (
    tester,
  ) async {
    final (home, _, requests) = await signedIn(tester, status: 200);
    home.update(() => home.deviceLocked = true);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Đăng xuất'));
    await tester.pumpAndSettle();
    expect(home.active, isFalse);
    expect(home.b.token, isEmpty);
    expect(home.message.text, isEmpty);
    expect(home.b.data.toString(), isNot(contains('Confidential test item')));
    expect(home.error.toLowerCase(), contains('thiết bị'));
    expect(find.text(home.error), findsOneWidget);
    expect(requests, contains('POST /api/v1/auth/logout'));
  });

  for (final operation in ['Xóa tài khoản', 'Đăng xuất']) {
    testWidgets('$operation lỗi server không báo đã thoát', (tester) async {
      final (home, _, requests) = await signedIn(tester, status: 500);
      await settings(tester);
      await tester.ensureVisible(find.text(operation));
      await tester.pumpAndSettle();
      await tester.tap(find.text(operation));
      await tester.pumpAndSettle();
      if (operation == 'Xóa tài khoản') {
        await tester.enterText(find.byType(TextFormField), 'test-password');
        await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
        await tester.pumpAndSettle();
      }
      expect(home.active, isTrue);
      expect(home.b.data.toString(), contains('Confidential test item'));
      expect(home.message.text, 'Confidential chat draft');
      expect(home.error, isNotEmpty);
      expect(find.text(home.error), findsOneWidget);
      expect(
        requests,
        contains(
          operation == 'Xóa tài khoản'
              ? 'DELETE /api/v1/account'
              : 'POST /api/v1/auth/logout',
        ),
      );
    });
  }

  test('khôi phục phiên 401 dọn dữ liệu dù xóa phiên thiết bị lỗi', () async {
    final device =
        FailingDevice()
          ..saved = 'test-session'
          ..failClear = true;
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient((_) async => http.Response(jsonEncode({}), 401)),
    );
    book.sample();
    book.data['private'] = 'Confidential test item';
    Object? thrown;
    try {
      await book.restoreSession();
    } catch (error) {
      thrown = error;
    }
    expect(book.token, isEmpty);
    expect(book.data.toString(), isNot(contains('Confidential test item')));
    expect(thrown, isNotNull);
    book.dispose();
  });

  testWidgets('quên phiên sau lỗi khôi phục vẫn dọn RAM nếu Keychain lỗi', (
    tester,
  ) async {
    final device =
        FailingDevice()
          ..saved = 'test-session'
          ..failClear = true;
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient((_) async => http.Response('{}', 500)),
    );
    await tester.pumpWidget(TestSteward(book));
    await tester.pumpAndSettle();
    final home = tester.state<TestHome>(find.byType(TestSteward));
    expect(home.restoreFailed, isTrue);
    expect(book.token, 'test-session');
    await tester.tap(find.text('Quên phiên trên thiết bị và đăng nhập lại'));
    await tester.pumpAndSettle();
    expect(home.restoreFailed, isFalse);
    expect(book.token, isEmpty);
    expect(find.text('Đăng nhập'), findsOneWidget);
    expect(home.error.toLowerCase(), contains('thiết bị'));
  });

  testWidgets('đổi tài khoản khi đang xác nhận không gửi yêu cầu xóa', (tester) async {
    final (home, _, requests) = await signedIn(tester, status: 200);
    home.b.userId = 'user-a';
    await settings(tester);
    await tester.ensureVisible(find.text('Xóa tài khoản'));
    await tester.tap(find.text('Xóa tài khoản'));
    await tester.pumpAndSettle();
    expect(find.textContaining('test@example.invalid'), findsWidgets);
    home.b.userId = 'user-b';
    await tester.enterText(find.byType(TextFormField), 'test-password');
    await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
    await tester.pumpAndSettle();
    expect(requests, isNot(contains('DELETE /api/v1/account')));
    expect(home.b.userId, 'user-b');
    expect(home.error, contains('Phiên đã thay đổi'));
  });

  testWidgets('không thoát khi server chưa xác nhận xóa tài khoản', (
    tester,
  ) async {
    final (home, device, _) = await signedIn(
      tester,
      status: 200,
      deleted: false,
    );
    device.failClear = false;
    await settings(tester);
    await tester.ensureVisible(find.text('Xóa tài khoản'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Xóa tài khoản'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'test-password');
    await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
    await tester.pumpAndSettle();
    expect(home.active, isTrue);
    expect(home.b.token, 'test-session');
    expect(home.error.toLowerCase(), contains('xác nhận'));
  });

  testWidgets('xóa tài khoản chỉ xóa nháp lời nhắc của tài khoản đó', (
    tester,
  ) async {
    final (home, device, _) = await signedIn(tester, status: 200);
    const url = 'https://api.example.test';
    device.failClear = false;
    home.b.userId = 'user-a';
    device.reminders['$url:user-a'] = 'nháp A';
    device.reminders['$url:user-b'] = 'nháp B';
    SharedPreferences.setMockInitialValues({
      for (final user in ['user-a', 'user-b']) ...{
        'cu.aiSharing.v1.$url.$user': true,
        'cu.checkIn.$user': false,
        'cu.checkIn.$user.slot': 'today',
        'cu.checkIn.$user.last': 123,
        'cu.checkIn.$user.savings': 'yesterday',
      },
      'owlSounds': true,
    });
    final prefs = await SharedPreferences.getInstance();
    final keep = prefs.getKeys().where((k) => !k.contains('user-a')).toSet();
    await settings(tester);
    await tester.ensureVisible(find.text('Xóa tài khoản'));
    await tester.tap(find.text('Xóa tài khoản'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'test-password');
    await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
    await tester.pumpAndSettle();
    expect(prefs.getKeys(), keep);
    expect(home.active, isFalse);
    expect(device.reminders['$url:user-a'], isNull);
    expect(device.reminders['$url:user-b'], 'nháp B');
  });

  testWidgets('xóa tài khoản vẫn thoát và cảnh báo nếu không xóa được nháp', (
    tester,
  ) async {
    final (home, device, _) = await signedIn(tester, status: 200);
    device.failClear = false;
    device.failReminderClear = true;
    home.b.userId = 'user-a';
    await settings(tester);
    await tester.ensureVisible(find.text('Xóa tài khoản'));
    await tester.tap(find.text('Xóa tài khoản'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'test-password');
    await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
    await tester.pumpAndSettle();
    expect(home.active, isFalse);
    expect(home.b.token, isEmpty);
    expect(home.error.toLowerCase(), contains('lời nhắc'));
    expect(home.error.toLowerCase(), contains('thiết bị'));
  });

  testWidgets('xóa tài khoản cảnh báo cả nháp và phiên còn trên thiết bị', (
    tester,
  ) async {
    final (home, device, _) = await signedIn(tester, status: 200);
    const url = 'https://api.example.test';
    device.failClear = true;
    device.failReminderClear = true;
    device.saved = 'saved-token';
    device.reminders['$url:user-a'] = 'nháp A';
    home.b.userId = 'user-a';
    await settings(tester);
    await tester.ensureVisible(find.text('Xóa tài khoản'));
    await tester.tap(find.text('Xóa tài khoản'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'test-password');
    await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
    await tester.pumpAndSettle();
    expect(home.active, isFalse);
    expect(home.b.token, isEmpty);
    expect(device.saved, 'saved-token');
    expect(device.reminders['$url:user-a'], 'nháp A');
    expect(home.error.toLowerCase(), contains('lời nhắc'));
    expect(home.error.toLowerCase(), contains('phiên'));
    expect(home.error.toLowerCase(), contains('thiết bị'));
    expect(find.text(home.error), findsOneWidget);
  });

  testWidgets('xóa tài khoản cũ không đăng xuất tài khoản mới', (tester) async {
    final (home, device, _) = await signedIn(tester, status: 200);
    const url = 'https://api.example.test';
    device.failClear = false;
    device.reminderClearStarted = Completer<void>();
    device.allowReminderClear = Completer<void>();
    device.reminders['$url:user-a'] = 'nháp A';
    device.reminders['$url:user-b'] = 'nháp B';
    home.b.userId = 'user-a';
    await settings(tester);
    await tester.ensureVisible(find.text('Xóa tài khoản'));
    await tester.tap(find.text('Xóa tài khoản'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'test-password');
    await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
    await tester.pump();
    await device.reminderClearStarted!.future;
    home.update(() {
      home.b.sample();
      home.b.token = 'token-b';
      home.b.userId = 'user-b';
      home.active = true;
    });
    device.allowReminderClear!.complete();
    await tester.pumpAndSettle();
    expect(home.active, isTrue);
    expect(home.b.token, 'token-b');
    expect(home.b.userId, 'user-b');
    expect(device.reminders['$url:user-a'], isNull);
    expect(device.reminders['$url:user-b'], 'nháp B');
  });

  testWidgets('đổi phiên khi bind không gửi yêu cầu xóa bằng phiên mới', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final bind = Completer<bool>();
      var bindStarted = false;
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
        if (call.method == 'bind') {
          bindStarted = true;
          return bind.future;
        }
        return true;
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final (home, device, requests) = await signedIn(tester, status: 200);
      device.failClear = false;
      home.b.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      await settings(tester);
      await tester.ensureVisible(find.text('Xóa tài khoản'));
      await tester.tap(find.text('Xóa tài khoản'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextFormField), 'test-password');
      await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
      await tester.pump();
      expect(bindStarted, isTrue);
      expect(requests, isEmpty);
      home.update(() {
        home.b.sample();
        home.b.token = 'token-b';
        home.b.userId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
        home.active = true;
      });
      bind.complete(true);
      await tester.pumpAndSettle();
      expect(requests, isEmpty);
      expect(home.b.token, 'token-b');
      expect(home.active, isTrue);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('xóa phiên cũ không hủy lịch của phiên mới cùng tài khoản', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      const owner = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      final calls = <MethodCall>[];
      String? bound;
      var scheduled = false;
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
        calls.add(call);
        final session = call.arguments['session'] as String;
        if (call.method == 'bind') {
          bound = session;
          return true;
        }
        if (call.method == 'clear') {
          if (bound != session) return false;
          scheduled = false;
          return true;
        }
        throw PlatformException(code: 'unexpected');
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final (home, device, _) = await signedIn(tester, status: 200);
      device.failClear = false;
      device.reminderClearStarted = Completer<void>();
      device.allowReminderClear = Completer<void>();
      home.b.userId = owner;
      await settings(tester);
      await tester.ensureVisible(find.text('Xóa tài khoản'));
      await tester.tap(find.text('Xóa tài khoản'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextFormField), 'test-password');
      await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
      await tester.pump();
      await device.reminderClearStarted!.future;
      expect(calls.where((call) => call.method == 'bind'), hasLength(1));
      final oldLease = calls.first.arguments['session'];
      home.update(() {
        home.b.sample();
        home.b.token = 'token-b';
        home.b.userId = owner;
        home.active = true;
      });
      final newLease = home.b.notificationLease;
      await home.b.bindNotifications(owner, home.b.sessionGeneration, newLease);
      scheduled = true;
      device.allowReminderClear!.complete();
      await tester.pumpAndSettle();
      final clear = calls.singleWhere((call) => call.method == 'clear');
      expect(clear.arguments['session'], oldLease);
      expect(oldLease, isNot(newLease));
      expect(calls.where((call) => call.method == 'bind'), hasLength(2));
      expect(scheduled, isTrue);
      expect(home.active, isTrue);
      expect(home.b.token, 'token-b');
      expect(home.error.toLowerCase(), contains('thông báo'));
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('bind lỗi vẫn xóa tài khoản và cảnh báo không dọn được lịch', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final calls = <String>[];
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
        calls.add(call.method);
        return false;
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final (home, device, requests) = await signedIn(tester, status: 200);
      device.failClear = false;
      home.b.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      device.failReminderClear = true;
      final key = home.receiptKey(home.b.userId);
      FlutterSecureStorage.setMockInitialValues({key: 'queue', 'other': 'keep'});
      await settings(tester);
      await tester.ensureVisible(find.text('Xóa tài khoản'));
      await tester.tap(find.text('Xóa tài khoản'));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextFormField), 'test-password');
      await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
      await tester.pumpAndSettle();
      expect(requests, contains('DELETE /api/v1/account'));
      expect(await const FlutterSecureStorage().read(key: key), isNull);
      expect(await const FlutterSecureStorage().read(key: 'other'), 'keep');
      expect(calls, ['bind', 'clear']);
      expect(home.active, isFalse);
      expect(home.error.toLowerCase(), contains('thông báo'));
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  for (final operation in ['Đăng xuất', 'Xóa tài khoản']) {
    testWidgets('$operation hủy lịch thông báo của tài khoản', (tester) async {
      debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
      try {
        const channel = MethodChannel('cloud.financialsteward.app/notifications');
        final calls = <MethodCall>[];
        tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
          call,
        ) async {
          calls.add(call);
          return true;
        });
        addTearDown(() => tester.binding.defaultBinaryMessenger
            .setMockMethodCallHandler(channel, null));
        final (home, device, _) = await signedIn(tester, status: 200);
        device.failClear = false;
        home.b.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        await settings(tester);
        await tester.ensureVisible(find.text(operation));
        await tester.tap(find.text(operation));
        await tester.pumpAndSettle();
        if (operation == 'Xóa tài khoản') {
          await tester.enterText(find.byType(TextFormField), 'test-password');
          await tester.tap(find.text('Xóa tài khoản và dữ liệu'));
          await tester.pumpAndSettle();
        }
        expect(home.active, isFalse);
        final clear = calls.singleWhere((call) => call.method == 'clear');
        expect(clear.arguments['owner'], 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
        expect(clear.arguments['session'], matches(RegExp(
          r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
        )));
      } finally {
        debugDefaultTargetPlatformOverride = null;
      }
    });
  }
}
