import 'dart:async';
import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class PendingDevice extends DeviceSession {
  String? draft;

  @override
  bool get supported => true;

  @override
  Future<String?> read(String url) async => null;

  @override
  Future<String?> readReminder(String url, String userId) async => draft;

  @override
  Future<void> clearReminder(String url, String userId) async => draft = null;
}

class PendingApp extends Steward {
  const PendingApp(this.book, {super.key});
  final Book book;

  @override
  State<Steward> createState() => PendingHome();
}

class PendingHome extends Home {
  @override
  Book get b => (widget as PendingApp).book;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const photoChannel = MethodChannel('cloud.financialsteward.app/chat_photos');
  setUp(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, (call) async => call.method == 'pendingDeletes' ? <String>[] : null));
  tearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, null));
  const pending = {
    'requestKey': 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',
    'title': 'Nhắc tiền điện',
    'dueAt': '2020-01-02T09:30:00+07:00',
    'timeZone': 'Asia/Ho_Chi_Minh',
  };

  String accepted() => jsonEncode({
    'reminder': {
      'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
      'title': 'Nhắc tiền điện',
      'dueAt': '2020-01-02T09:30:00+07:00',
      'timeZone': 'Asia/Ho_Chi_Minh',
      'revision': 1,
    },
  });

  Future<(PendingHome, PendingDevice)> openPending(
    WidgetTester tester,
    Future<http.Response> Function(http.Request) handler,
  ) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final device = PendingDevice()..draft = jsonEncode(pending);
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient(handler),
    );
    await tester.pumpWidget(PendingApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<PendingHome>(find.byType(PendingApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      home.active = true;
    });
    home.confirmPendingReminder(Map<String, dynamic>.from(pending));
    await tester.pumpAndSettle();
    return (home, device);
  }

  testWidgets('ACK lời nhắc quá hạn cảnh báo không đặt thông báo', (tester) async {
    final requests = <Map<String, dynamic>>[];
    final (_, device) = await openPending(tester, (request) async {
      if (request.method == 'POST') {
        requests.add(jsonDecode(request.body) as Map<String, dynamic>);
        return http.Response(accepted(), 200, headers: {'content-type': 'application/json; charset=utf-8'});
      }
      return http.Response('{"reminders":[],"nextCursor":null}', 200);
    });
    await tester.tap(find.text('Xác nhận lại'));
    await tester.pumpAndSettle();
    expect(requests, [pending]);
    expect(device.draft, isNull);
    expect(find.textContaining('đã được lưu'), findsOneWidget);
    expect(find.textContaining('không đặt thông báo'), findsOneWidget);
    expect(find.textContaining('sửa giờ'), findsOneWidget);
    await tester.tap(find.text('Đã hiểu'));
    await tester.pumpAndSettle();
    expect(find.text('Lời nhắc cá nhân'), findsOneWidget);
  });

  testWidgets('mất ACK giữ nháp, không báo đã lưu', (tester) async {
    final (_, device) = await openPending(tester, (request) async {
      if (request.method == 'POST') throw http.ClientException('mất phản hồi');
      return http.Response('{"reminders":[],"nextCursor":null}', 200);
    });
    await tester.tap(find.text('Xác nhận lại'));
    await tester.pumpAndSettle();
    expect(device.draft, isNotNull);
    expect(find.textContaining('đã được lưu'), findsNothing);
  });

  testWidgets('ACK cũ không cảnh báo hay đổi phiên mới', (tester) async {
    final sent = Completer<void>();
    final response = Completer<http.Response>();
    final (home, device) = await openPending(tester, (request) {
      sent.complete();
      return response.future;
    });
    await tester.tap(find.text('Xác nhận lại'));
    await tester.pump();
    await sent.future;
    home.update(() {
      home.b.sample();
      home.b.token = 'token-b';
      home.b.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      home.b.data['private'] = 'Dữ liệu mới';
      home.active = true;
    });
    response.complete(http.Response(accepted(), 200, headers: {'content-type': 'application/json; charset=utf-8'}));
    await tester.pumpAndSettle();
    expect(home.b.token, 'token-b');
    expect(home.b.data['private'], 'Dữ liệu mới');
    expect(home.error, isEmpty);
    expect(device.draft, isNotNull);
    expect(find.textContaining('đã được lưu'), findsNothing);
  });
}
