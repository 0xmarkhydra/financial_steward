import 'dart:async';
import 'dart:convert';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class ReminderTestDevice extends DeviceSession {
  String? pending;
  @override
  bool get supported => true;

  @override
  Future<String?> read(String url) async => null;

  @override
  Future<String?> readReminder(String url, String userId) async => pending;

  @override
  Future<void> writeReminder(String url, String userId, String value) async {
    pending = value;
  }

  @override
  Future<void> clearReminder(String url, String userId) async {
    pending = null;
  }
}

class ReminderTestApp extends Steward {
  const ReminderTestApp(this.book, {super.key});
  final Book book;

  @override
  State<Steward> createState() => ReminderTestHome();
}

class ReminderTestHome extends Home {
  @override
  Book get b => (widget as ReminderTestApp).book;
}

void main() {
  test('Phản hồi lưu đến muộn không ghi đè lịch mới từ MCP', () async {
    final sent = Completer<void>();
    final saved = Completer<http.Response>();
    final book = Book(web: false, apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(), client: MockClient((request) async {
        if (request.method == 'PUT') {
          sent.complete();
          return saved.future;
        }
        return http.Response('{"revision":7,"data":{"debts":[{"id":"loan","dueDay":1}]}}', 200);
      }));
    addTearDown(book.dispose);
    book.token = 'test';
    book.userId = 'owner';
    book.revision = 5;
    final pending = book.edit((copy) => copy['debts'] = [{'id':'loan','dueDay':21}]);
    await sent.future;
    await book.reload(minimumRevision: 7);
    saved.complete(http.Response('{"revision":6}', 200));
    await pending;
    expect(book.revision, 7);
    expect(book.items('debts').single['dueDay'], 1);
  });
  setUp(() => SharedPreferences.setMockInitialValues({}));
  test('Lịch ngày 31 giữ mốc sau tháng thiếu ngày và qua năm mới', () {
    final start = DateTime.utc(2023, 1, 31, 8, 15);
    expect(nextMonthlyReminder(start, DateTime.utc(2022)), start);
    expect(nextMonthlyReminder(start, start), DateTime.utc(2023, 2, 28, 8, 15));
    expect(nextMonthlyReminder(start, DateTime.utc(2024, 2, 29, 8)), DateTime.utc(2024, 2, 29, 8, 15));
    expect(nextMonthlyReminder(start, DateTime.utc(2024, 2, 29, 9)), DateTime.utc(2024, 3, 31, 8, 15));
    expect(nextMonthlyReminder(start, DateTime.utc(2024, 12, 31, 9)), DateTime.utc(2025, 1, 31, 8, 15));
  });
  test('Web: mất phản hồi vẫn gửi lại cùng mã, không dùng bộ nhớ thiết bị', () async {
    final writes = <J>[];
    final book = Book(web: true, apiUrl: 'https://api.example.test', client: MockClient((req) async {
      if (req.url.path.endsWith('/login')) return http.Response('{"user":{"id":"one","email":"test@example.invalid"}}',200);
      expect(req.headers['X-Steward-Owner'], 'one');
      if (req.url.path.endsWith('/state')) return http.Response('{"data":{},"revision":0}',200);
      writes.add(jsonDecode(req.body) as J);
      if (writes.length == 1) throw http.ClientException('offline');
      return http.Response(jsonEncode({'reminder': {...writes.last, 'id':'cccccccc-cccc-4ccc-8ccc-cccccccccccc','revision':1}}),200,headers:{'content-type':'application/json; charset=utf-8'});
    }));
    await book.signIn('test@example.invalid','test',false);
    await expectLater(book.createReminder('Tiền điện',DateTime.utc(2099,1,31),monthly:true),throwsA(isA<http.ClientException>()));
    expect((await book.pendingReminder())?['monthly'],true);
    await book.retryReminder();
    expect(writes.last,writes.first);
    expect(await book.pendingReminder(),isNull);
  });
  Future<List<Map<String, dynamic>>> openDstReminder(WidgetTester tester, String dueAt) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final writes = <Map<String, dynamic>>[];
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(),
      client: MockClient((request) async {
        if (request.method == 'GET') {
          return http.Response('{"reminders":[],"nextCursor":null}', 200);
        }
        final payload = jsonDecode(request.body) as Map<String, dynamic>;
        writes.add(payload);
        return http.Response(jsonEncode({'reminder': {
          'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
          ...payload,
          'revision': 2,
        }}), 200);
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.reminderForm({
      'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
      'title': 'Đóng tiền điện',
      'dueAt': dueAt,
      'timeZone': 'Asia/Ho_Chi_Minh',
      'revision': 1,
    });
    await tester.pumpAndSettle();
    return writes;
  }

  testWidgets('chọn giờ Việt Nam không bị đổi theo giờ mùa hè của máy', (tester) async {
    final writes = await openDstReminder(tester, '2099-03-08T01:30:00+07:00');
    await tester.tap(find.text('Giờ (Việt Nam)'));
    await tester.pumpAndSettle();
    await tester.tap(find.byIcon(Icons.keyboard_outlined));
    await tester.pumpAndSettle();
    final fields = find.descendant(
      of: find.byType(TimePickerDialog),
      matching: find.byType(TextField),
    );
    expect(fields, findsNWidgets(2));
    await tester.enterText(fields.first, '02');
    await tester.enterText(fields.last, '30');
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
    final time = tester.widget<ListTile>(find.ancestor(
      of: find.text('Giờ (Việt Nam)'),
      matching: find.byType(ListTile),
    ));
    expect((time.trailing! as Text).data, '02:30');
    await tester.tap(find.text('Tiếp tục'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Xác nhận lưu'));
    await tester.pumpAndSettle();
    expect(writes.single['dueAt'], '2099-03-08T02:30:00+07:00');
  });

  testWidgets('đổi ngày không làm đổi giờ Việt Nam tại ngày chuyển giờ', (tester) async {
    await openDstReminder(tester, '2099-03-07T02:30:00+07:00');
    await tester.tap(find.text('Ngày'));
    await tester.pumpAndSettle();
    await tester.tap(find.descendant(
      of: find.byType(DatePickerDialog),
      matching: find.text('8'),
    ));
    await tester.pumpAndSettle();
    await tester.tap(find.text('OK'));
    await tester.pumpAndSettle();
    expect(find.text('8/3/2099'), findsOneWidget);
    final time = tester.widget<ListTile>(find.ancestor(
      of: find.text('Giờ (Việt Nam)'),
      matching: find.byType(ListTile),
    ));
    expect((time.trailing! as Text).data, '02:30');
  });

  testWidgets('xem lời nhắc cá nhân và cảnh báo chưa có thông báo', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(),
      client: MockClient((request) async {
        expect(request.method, 'GET');
        expect(request.url.path, '/api/v1/reminders');
        return http.Response(
          jsonEncode({
            'reminders': [
              {
                'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
                'title': 'Đóng tiền điện',
                'dueAt': '2099-01-02T09:30:00+07:00',
                'timeZone': 'Asia/Ho_Chi_Minh',
                'revision': 1,
              },
            ],
            'nextCursor': null,
          }),
          200,
          headers: {'content-type': 'application/json; charset=utf-8'},
        );
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.settings();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhắc hạn'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Lời nhắc cá nhân'));
    await tester.pumpAndSettle();
    expect(home.error, isEmpty);
    expect(find.text('Đóng tiền điện'), findsOneWidget);
    expect(find.text('02/01/2099 09:30 (giờ Việt Nam)'), findsOneWidget);
    expect(find.textContaining('chưa có thông báo'), findsOneWidget);
  });

  for (final monthly in [false, true]) testWidgets('tạo lời nhắc monthly=$monthly chỉ gửi sau khi người dùng xác nhận', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final created = <Map<String, dynamic>>[];
    final book = Book(
      web: monthly,
      apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(),
      client: MockClient((request) async {
        if (request.method == 'GET') {
          return http.Response('{"reminders":[],"nextCursor":null}', 200);
        }
        final payload = jsonDecode(request.body) as Map<String, dynamic>;
        created.add(payload);
        return http.Response(
          jsonEncode({
            'reminder': {
              'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
              if (monthly) 'monthly': payload['monthly'],
              'title': payload['title'],
              'dueAt': payload['dueAt'],
              'timeZone': payload['timeZone'],
              'revision': 1,
            },
          }),
          201,
          headers: {'content-type': 'application/json; charset=utf-8'},
        );
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.settings();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhắc hạn'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Lời nhắc cá nhân'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Thêm lời nhắc'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'Nhắc đóng tiền điện');
    if (monthly) {
      await tester.tap(find.text('Lặp hằng tháng'));
      await tester.pumpAndSettle();
    }
    await tester.tap(find.text('Tiếp tục'));
    await tester.pumpAndSettle();
    expect(created, isEmpty);
    expect(find.text('Nhắc đóng tiền điện'), findsWidgets);
    await tester.tap(find.text('Xác nhận lưu'));
    await tester.pumpAndSettle();
    expect(created, hasLength(1));
    expect(created.single['monthly'], monthly ? true : null);
    expect(created.single['title'], 'Nhắc đóng tiền điện');
    expect(created.single['timeZone'], 'Asia/Ho_Chi_Minh');
    expect(home.error, isEmpty);
  });

  for (final monthly in [false, true]) testWidgets('sửa và xóa monthly=$monthly dùng phiên bản hiện tại và yêu cầu xác nhận', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    Map<String, dynamic>? item = {
      'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
      'title': 'Đóng tiền điện',
      'dueAt': monthly ? '2020-01-31T09:30:00+07:00' : '2099-01-02T09:30:00+07:00',
      if (monthly) 'monthly': true,
      'timeZone': 'Asia/Ho_Chi_Minh',
      'revision': 1,
    };
    final writes = <(String, Map<String, dynamic>)>[];
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(),
      client: MockClient((request) async {
        if (request.method == 'GET') {
          return http.Response(
            jsonEncode({
              'reminders': [if (item != null) item],
              'nextCursor': null,
            }),
            200,
            headers: {'content-type': 'application/json; charset=utf-8'},
          );
        }
        final payload = jsonDecode(request.body) as Map<String, dynamic>;
        writes.add((request.method, payload));
        if (request.method == 'PUT') {
          item = {'id': item!['id'], ...payload, if (monthly) 'monthly': true, 'revision': 2};
          return http.Response(
            jsonEncode({'reminder': item}),
            200,
            headers: {'content-type': 'application/json; charset=utf-8'},
          );
        }
        item = null;
        return http.Response('{"deleted":true}', 200);
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.settings();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhắc hạn'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Lời nhắc cá nhân'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Đóng tiền điện'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Sửa lời nhắc'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'Đóng tiền nước');
    await tester.tap(find.text('Tiếp tục'));
    await tester.pumpAndSettle();
    if (monthly) {
      expect(find.text('Sửa cả chuỗi lời nhắc?'), findsOneWidget);
      expect(find.textContaining('Kỳ tới:'), findsWidgets);
    }
    expect(writes, isEmpty);
    await tester.tap(find.text('Xác nhận lưu'));
    await tester.pumpAndSettle();
    expect(writes.single.$1, 'PUT');
    expect(writes.single.$2['revision'], 1);
    expect(writes.single.$2['title'], 'Đóng tiền nước');
    await tester.tap(find.text('Đóng tiền nước'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Xóa lời nhắc'));
    await tester.pumpAndSettle();
    if (monthly) expect(find.text('Xóa cả chuỗi lời nhắc?'), findsOneWidget);
    expect(writes, hasLength(1));
    await tester.tap(find.text('Xác nhận xóa'));
    await tester.pumpAndSettle();
    expect(writes, hasLength(2));
    expect(writes.last.$1, 'DELETE');
    expect(writes.last.$2['revision'], 2);
    expect(home.error, isEmpty);
  });

  testWidgets('không gửi lời nhắc có thời gian đã qua', (tester) async {
    var writes = 0;
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(),
      client: MockClient((request) async {
        if (request.method != 'GET') writes++;
        return http.Response('{}', 200);
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.reminderForm({
      'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
      'title': 'Đóng tiền điện',
      'dueAt': '2020-01-02T09:30:00+07:00',
      'timeZone': 'Asia/Ho_Chi_Minh',
      'revision': 1,
    });
    await tester.pumpAndSettle();
    await tester.tap(find.text('Tiếp tục'));
    await tester.pumpAndSettle();
    expect(find.textContaining('thời gian trong tương lai'), findsOneWidget);
    expect(find.text('Xác nhận lưu'), findsNothing);
    expect(writes, 0);
  });

  testWidgets('mất phản hồi có thể xác nhận lại bằng đúng yêu cầu cũ', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final sent = <Map<String, dynamic>>[];
    final device = ReminderTestDevice();
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient((request) async {
        if (request.method == 'GET') {
          return http.Response('{"reminders":[],"nextCursor":null}', 200);
        }
        final payload = jsonDecode(request.body) as Map<String, dynamic>;
        sent.add(payload);
        if (sent.length == 1) throw http.ClientException('mất phản hồi');
        return http.Response(
          jsonEncode({
            'reminder': {
              'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
              'title': payload['title'],
              'dueAt': payload['dueAt'],
              'timeZone': payload['timeZone'],
              'revision': 1,
            },
          }),
          200,
          headers: {'content-type': 'application/json; charset=utf-8'},
        );
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.settings();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhắc hạn'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Lời nhắc cá nhân'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Thêm lời nhắc'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextFormField), 'Nhắc đóng tiền điện');
    await tester.tap(find.text('Tiếp tục'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Xác nhận lưu'));
    await tester.pumpAndSettle();
    expect(sent, hasLength(1));
    expect(device.pending, isNotNull);
    home.settings();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhắc hạn'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Lời nhắc cá nhân'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Kiểm tra lời nhắc chưa xác nhận'));
    await tester.pumpAndSettle();
    expect(sent, hasLength(1));
    await tester.tap(find.text('Xác nhận lại'));
    await tester.pumpAndSettle();
    expect(sent, hasLength(2));
    expect(sent[1], sent[0]);
    expect(device.pending, isNull);
    expect(home.error, isEmpty);
  });

  testWidgets('xem trang tiếp theo khi danh sách có con trỏ', (tester) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const cursor = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
    final requested = <String?>[];
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(),
      client: MockClient((request) async {
        final next = request.url.queryParameters['cursor'];
        requested.add(next);
        return http.Response(
          jsonEncode({
            'reminders': [
              {
                'id':
                    next == null
                        ? cursor
                        : 'dddddddd-dddd-4ddd-8ddd-dddddddddddd',
                'title': next == null ? 'Trang đầu' : 'Trang sau',
                'dueAt': '2099-01-02T09:30:00+07:00',
                'timeZone': 'Asia/Ho_Chi_Minh',
                'revision': 1,
              },
            ],
            'nextCursor': next == null ? cursor : null,
          }),
          200,
          headers: {'content-type': 'application/json; charset=utf-8'},
        );
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.settings();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhắc hạn'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Lời nhắc cá nhân'));
    await tester.pumpAndSettle();
    expect(find.text('Trang đầu'), findsOneWidget);
    await tester.tap(find.text('Trang tiếp'));
    await tester.pumpAndSettle();
    expect(find.text('Trang sau'), findsOneWidget);
    expect(requested, [null, cursor]);
  });

  testWidgets('bỏ yêu cầu chờ chỉ sau cảnh báo và xác nhận', (tester) async {
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final device =
        ReminderTestDevice()
          ..pending = jsonEncode({
            'requestKey': 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
            'title': 'Nhắc riêng',
            'dueAt': '2099-01-02T09:30:00+07:00',
            'timeZone': 'Asia/Ho_Chi_Minh',
          });
    var writes = 0;
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: device,
      client: MockClient((request) async {
        if (request.method != 'GET') writes++;
        return http.Response('{"reminders":[],"nextCursor":null}', 200);
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.token = 'token-a';
      book.userId = 'user-a';
      home.active = true;
    });
    home.settings();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Nhắc hạn'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Lời nhắc cá nhân'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Kiểm tra lời nhắc chưa xác nhận'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Bỏ yêu cầu chờ'));
    await tester.pumpAndSettle();
    expect(find.textContaining('có thể đã được lưu'), findsOneWidget);
    expect(device.pending, isNotNull);
    await tester.tap(find.text('Xác nhận bỏ'));
    await tester.pumpAndSettle();
    expect(device.pending, isNull);
    expect(writes, 0);
    expect(find.text('Thêm lời nhắc'), findsOneWidget);
  });

  testWidgets('Android 34 không có kênh đặt lịch vẫn kiểm tra phiên đăng nhập', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    const channel = MethodChannel('cloud.financialsteward.app/notifications');
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (_) async {
      throw MissingPluginException();
    });
    addTearDown(() => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
    await Book.detectNotifications();
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: ReminderTestDevice());
    expect(book.supportsNotifications, isFalse);
    expect(book.supportsPhotoScan, isFalse);
    expect(book.canRestore, isTrue);
    expect(await book.restoreSession(), isFalse);
    debugDefaultTargetPlatformOverride = null;
  });

  for (final platform in [TargetPlatform.iOS, TargetPlatform.android]) {
  testWidgets('chỉ xin quyền và lập lịch $platform sau khi người dùng bật', (
    tester,
  ) async {
    debugDefaultTargetPlatformOverride = platform;
    addTearDown(() async {
      debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
      await Book.detectNotifications();
      debugDefaultTargetPlatformOverride = null;
    });
    tester.view.physicalSize = const Size(430, 932);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const channel = MethodChannel('cloud.financialsteward.app/notifications');
    final calls = <MethodCall>[];
    var enabled = false;
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
      call,
    ) async {
      if (call.method == 'supported') return true;
      calls.add(call);
      if (call.method == 'bind') return true;
      if (call.method == 'status') {
        return {
          'permission': enabled ? 'authorized' : 'notDetermined',
          'enabled': enabled,
        };
      }
      if (call.method == 'enable') {
        enabled = true;
        return {'permission': 'authorized', 'enabled': true};
      }
      if (call.method == 'replace') return true;
      throw PlatformException(code: 'unexpected');
    });
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        channel,
        null,
      ),
    );
    await Book.detectNotifications();
    final book = Book(
      web: false,
      apiUrl: 'https://api.example.test',
      deviceSession: ReminderTestDevice(),
      client: MockClient((request) async {
        if (request.url.path.endsWith('/notification-snapshot')) {
          return http.Response(jsonEncode({
            'reminders': [
              {
                'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
                'dueAt': '2099-01-02T02:30:00Z',
                'revision': 1,
              },
            ],
            'total': 1,
          }), 200);
        }
        return http.Response('{"reminders":[],"nextCursor":null}', 200);
      }),
    );
    await tester.pumpWidget(ReminderTestApp(book));
    await tester.pumpAndSettle();
    final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
    home.update(() {
      book.data = {};
      book.token = 'token-a';
      book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
      home.active = true;
    });
    expect(book.supportsPhotoScan, platform == TargetPlatform.iOS);
    home.personalReminders();
    await tester.pumpAndSettle();
    expect(calls.where((call) => call.method == 'enable'), isEmpty);
    await tester.tap(find.text('Bật thông báo ${book.notificationDevice}'));
    await tester.pumpAndSettle();
    final scheduled = calls.singleWhere((call) => call.method == 'replace');
    expect(scheduled.arguments['owner'], 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa');
    expect(scheduled.arguments['session'], isA<String>());
    final scheduledRows = scheduled.arguments['reminders'] as List;
    expect(scheduledRows.skip(1).length, inInclusiveRange(6, 7));
    for (final row in scheduledRows.skip(1)) {
      expect(row['id'], startsWith('c0ffee00-'));
      expect(DateTime.fromMillisecondsSinceEpoch(row['dueAtMs'], isUtc:true).hour, 13);
    }
    expect(scheduledRows.take(1), [
        {
          'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
          'dueAtMs': DateTime.utc(2099, 1, 2, 2, 30).millisecondsSinceEpoch,
        },
    ]);
    final vn = DateTime.now().toUtc().add(const Duration(hours: 7));
    final due = vn.add(const Duration(days: 2));
    book.data['debts'] = [{
      'id':'test', 'name':'Bank', 'balance':5000000, 'minimum':1000000,
      'createdAt':iso(vn), 'dueDay':due.day, 'repaymentType':'installment',
    }];
    await book.syncNotifications();
    final updated = calls.lastWhere((call) => call.method == 'replace').arguments['reminders'] as List;
    final morning = DateTime.utc(vn.year, vn.month, vn.day + 1, 2);
    expect(updated.where((r) => r['dueAtMs'] == morning.millisecondsSinceEpoch), hasLength(1));
    expect(find.textContaining('chỉ cập nhật khi mở ứng dụng'), findsOneWidget);
    debugDefaultTargetPlatformOverride = null;
  });
  }

  testWidgets('quyền bị từ chối không mời xin lại bằng nút bật', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final calls = <MethodCall>[];
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
        call,
      ) async {
        calls.add(call);
        if (call.method == 'bind') return true;
        return {'permission': 'denied', 'enabled': false};
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: ReminderTestDevice(),
        client: MockClient((_) async =>
            http.Response('{"reminders":[],"nextCursor":null}', 200)),
      );
      await tester.pumpWidget(ReminderTestApp(book));
      await tester.pumpAndSettle();
      final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
      home.update(() {
        book.token = 'token-a';
        book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        home.active = true;
      });
      home.personalReminders();
      await tester.pumpAndSettle();
      expect(find.textContaining('Cài đặt iPhone'), findsOneWidget);
      expect(find.text('Bật thông báo iPhone'), findsNothing);
      expect(calls.where((call) => call.method != 'status' && call.method != 'bind'), isEmpty);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('mở lại ứng dụng đồng bộ lịch đã bật', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final calls = <MethodCall>[];
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
        call,
      ) async {
        calls.add(call);
        if (call.method == 'bind') return true;
        if (call.method == 'status') {
          return {'permission': 'authorized', 'enabled': true};
        }
        if (call.method == 'replace') return true;
        throw PlatformException(code: 'unexpected');
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final requests = <String>[];
      var remoteRevision = 0;
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: ReminderTestDevice(),
        client: MockClient((request) async {
          // Cú's own messages are only fetched during the day.
          if (request.url.path.endsWith('/ai/chats/latest')) return http.Response('{"messages":[]}', 200);
          requests.add(request.url.path);
          if (request.url.path.endsWith('/state')) {
            return http.Response('{"revision":7,"data":{"debts":[{"id":"loan","name":"Loan","dueDay":1,"balance":1000,"minimum":100,"createdAt":"2025-01-01"}]}}', 200);
          }
          return http.Response('{"reminders":[],"total":0,"bookRevision":$remoteRevision}', 200);
        }),
      );
      await tester.pumpWidget(ReminderTestApp(book));
      await tester.pumpAndSettle();
      final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
      home.update(() {
        book.token = 'token-a';
        book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        home.active = true;
      });
      home.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await tester.pumpAndSettle();
      expect(home.error, isEmpty);
      expect(requests, ['/api/v1/reminders/notification-snapshot']);
      expect(calls.where((call) => call.method == 'replace'), hasLength(1));
      remoteRevision = 7;
      home.didChangeAppLifecycleState(AppLifecycleState.resumed);
      await tester.pumpAndSettle();
      expect(book.revision, 7);
      expect(book.items('debts').single['dueDay'], 1);
      expect(calls.where((call) => call.method == 'replace'), hasLength(2));
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('vẫn tắt được thông báo khi máy chủ đồng bộ lỗi', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      var enabled = true;
      final calls = <String>[];
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
        call,
      ) async {
        calls.add(call.method);
        if (call.method == 'bind') return true;
        if (call.method == 'status') {
          return {'permission': 'authorized', 'enabled': enabled};
        }
        if (call.method == 'disable') {
          enabled = false;
          return true;
        }
        throw PlatformException(code: 'unexpected');
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: ReminderTestDevice(),
        client: MockClient((request) async =>
            request.url.path.endsWith('/notification-snapshot')
                ? http.Response('{"error":"offline"}', 500)
                : http.Response('{"reminders":[],"nextCursor":null}', 200)),
      );
      await tester.pumpWidget(ReminderTestApp(book));
      await tester.pumpAndSettle();
      final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
      home.update(() {
        book.token = 'token-a';
        book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        home.active = true;
      });
      home.personalReminders();
      await tester.pumpAndSettle();
      expect(find.textContaining('Chưa thể đồng bộ thông báo'), findsOneWidget);
      await tester.tap(find.text('Tắt thông báo iPhone'));
      await tester.pumpAndSettle();
      expect(calls, contains('disable'));
      expect(enabled, isFalse);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('tắt thông báo từ cài đặt khi hoàn toàn mất mạng', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      tester.view.physicalSize = const Size(430, 932);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      var enabled = true;
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
        call,
      ) async {
        if (call.method == 'bind') return true;
        if (call.method == 'status') {
          return {'permission': 'authorized', 'enabled': enabled};
        }
        if (call.method == 'disable') {
          enabled = false;
          return true;
        }
        throw PlatformException(code: 'unexpected');
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      var requests = 0;
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: ReminderTestDevice(),
        client: MockClient((_) async {
          requests++;
          throw http.ClientException('offline');
        }),
      );
      await tester.pumpWidget(ReminderTestApp(book));
      await tester.pumpAndSettle();
      final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
      home.update(() {
        book.token = 'token-a';
        book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        home.active = true;
      });
      home.settings();
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Thông báo iPhone'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Thông báo iPhone'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Tắt thông báo iPhone'));
      await tester.pumpAndSettle();
      expect(enabled, isFalse);
      expect(requests, 0);
      expect(find.text('Bật thông báo iPhone'), findsOneWidget);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('bật thông báo offline cảnh báo chưa đồng bộ', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      var enabled = false;
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
        call,
      ) async {
        if (call.method == 'bind') return true;
        if (call.method == 'status') {
          return {'permission': 'authorized', 'enabled': enabled};
        }
        if (call.method == 'enable') {
          enabled = true;
          return {'permission': 'authorized', 'enabled': true};
        }
        throw PlatformException(code: 'unexpected');
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: ReminderTestDevice(),
        client: MockClient((_) async => throw http.ClientException('offline')),
      );
      await tester.pumpWidget(ReminderTestApp(book));
      await tester.pumpAndSettle();
      final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
      home.update(() {
        book.token = 'token-a';
        book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        home.active = true;
      });
      home.settings();
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Thông báo iPhone'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Thông báo iPhone'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Bật thông báo iPhone'));
      await tester.pumpAndSettle();
      expect(enabled, isTrue);
      expect(find.textContaining('Chưa thể đồng bộ thông báo'), findsOneWidget);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('cài đặt hướng dẫn khi iPhone từ chối quyền thông báo', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
        call,
      ) async {
        if (call.method == 'bind') return true;
        if (call.method == 'status') {
          return {'permission': 'denied', 'enabled': false};
        }
        throw PlatformException(code: 'unexpected');
      });
      addTearDown(() => tester.binding.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null));
      final book = Book(
        web: false,
        apiUrl: 'https://api.example.test',
        deviceSession: ReminderTestDevice(),
        client: MockClient((_) async => throw http.ClientException('offline')),
      );
      await tester.pumpWidget(ReminderTestApp(book));
      await tester.pumpAndSettle();
      final home = tester.state<ReminderTestHome>(find.byType(ReminderTestApp));
      home.update(() {
        book.token = 'token-a';
        book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        home.active = true;
      });
      home.settings();
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Thông báo iPhone'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Thông báo iPhone'));
      await tester.pumpAndSettle();
      expect(find.textContaining('Cài đặt iPhone'), findsOneWidget);
      expect(find.text('Bật thông báo iPhone'), findsNothing);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });
}
