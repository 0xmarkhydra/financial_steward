import 'dart:async';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class DelayedDevice extends DeviceSession {
  String? saved;
  final started = Completer<void>(), release = Completer<void>();

  @override
  bool get supported => true;
  @override
  Future<String?> read(String url) async => saved;
  @override
  Future<bool> available() async => true;
  @override
  Future<bool> authenticate() async => true;
  @override
  Future<void> write(String url, String token) async => saved = token;
  @override
  Future<void> clear(String url) async {
    if (!started.isCompleted) started.complete();
    await release.future;
    saved = null;
  }
}

class RaceApp extends Steward {
  const RaceApp(this.book, {super.key});
  final Book book;
  @override
  State<Steward> createState() => RaceHome();
}

class RaceHome extends Home {
  @override
  Book get b => (widget as RaceApp).book;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const channel = MethodChannel('cloud.financialsteward.app/chat_photos');
  setUp(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async => call.method == 'pendingDeletes' ? <String>[] : null));
  tearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
  test('ghi phiên mới chờ xóa cũ để không mất token', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    final device = DelayedDevice()..saved = 'token-a';
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient((_) async => http.Response('{}', 200)),
    );
    book.sample();
    book.token = 'token-a';
    final cleanup = book.clearDeviceSession();
    await device.started.future;
    book.sample();
    book.token = 'token-b';
    final remember = book.enableRememberedSession();
    await Future<void>.delayed(Duration.zero);
    device.release.complete();
    await cleanup;
    expect(await remember, isTrue);
    expect(device.saved, 'token-b');
    book.dispose();
  });

  testWidgets('xóa phiên cũ đang chờ không xóa phiên mới đã ghi nhớ', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    try {
    final device = DelayedDevice();
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient((_) async => http.Response('{}', 200)),
    );
    await tester.pumpWidget(RaceApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<RaceHome>(find.byType(RaceApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      home.active = true;
    });
    device.saved = 'token-a';
    final cleanup = home.clearAndExit();
    await device.started.future;
    home.update(() {
      book.sample();
      book.token = 'token-b';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      book.data['private'] = 'Dữ liệu B';
      home.active = true;
    });
    final remember = book.enableRememberedSession();
    await tester.pump();
    device.release.complete();
    await cleanup;
    expect(await remember, isTrue);
    expect(home.active, isTrue);
    expect(book.token, 'token-b');
    expect(book.data['private'], 'Dữ liệu B');
    expect(device.saved, 'token-b');
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('khôi phục 401 cũ không ẩn phiên mới', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    try {
      final device = DelayedDevice()..saved = 'token-a';
      final sent = Completer<void>(), response = Completer<http.Response>();
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: device,
        client: MockClient((_) {
          sent.complete();
          return response.future;
        }),
      );
      await tester.pumpWidget(RaceApp(book));
      await tester.pump();
      await sent.future;
      final home = tester.state<RaceHome>(find.byType(RaceApp));
      home.update(() {
        book.sample();
        book.token = 'token-b';
        book.userId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
        book.data['private'] = 'Dữ liệu B';
        home.active = true;
      });
      device.saved = 'token-b';
      response.complete(http.Response('{}', 401));
      await tester.pumpAndSettle();
      expect(home.active, isTrue);
      expect(book.token, 'token-b');
      expect(book.data['private'], 'Dữ liệu B');
      expect(device.saved, 'token-b');
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('401 cũ không hiện lỗi lên phiên mới khi cleanup đang chờ', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    try {
      final device = DelayedDevice();
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: device,
        client: MockClient((_) async => http.Response('{}', 401)),
      );
      await tester.pumpWidget(RaceApp(book));
      await tester.pumpAndSettle();
      final home = tester.state<RaceHome>(find.byType(RaceApp));
      home.update(() {
        book.token = 'token-a';
        book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        home.active = true;
      });
      device.saved = 'token-a';
      final operation = home.run(book.reload);
      await device.started.future;
      home.update(() {
        book.sample();
        book.token = 'token-b';
        book.userId = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
        book.data['private'] = 'Dữ liệu B';
        home.active = true;
      });
      final remember = book.enableRememberedSession();
      device.release.complete();
      await operation;
      expect(await remember, isTrue);
      await tester.pumpAndSettle();
      expect(home.active, isTrue);
      expect(home.error, isEmpty);
      expect(book.token, 'token-b');
      expect(device.saved, 'token-b');
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });
}
