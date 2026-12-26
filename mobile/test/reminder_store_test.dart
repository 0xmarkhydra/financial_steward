import 'dart:async';
import 'dart:convert';

import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class ReminderDevice extends DeviceSession {
  final drafts = <String, String>{};
  bool failWrite = false, failDelete = false;
  Completer<void>? writeStarted, allowWrite;

  @override
  bool get supported => true;

  @override
  Future<void> clear(String url) async {}

  @override
  Future<String?> readReminder(String url, String userId) async =>
      drafts['$url:$userId'];

  @override
  Future<void> writeReminder(String url, String userId, String value) async {
    if (failWrite) throw StateError('storage unavailable');
    writeStarted?.complete();
    if (allowWrite != null) await allowWrite!.future;
    drafts['$url:$userId'] = value;
  }

  @override
  Future<void> clearReminder(String url, String userId) async {
    if (failDelete) throw StateError('storage unavailable');
    drafts.remove('$url:$userId');
  }
}

const apiUrl = 'https://api.example.test';
const userA = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
const userB = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';

Book signedIn(ReminderDevice device, http.Client client, String userId) {
  final book = Book(
    web: false,
    apiUrl: apiUrl,
    deviceSession: device,
    client: client,
  );
  book.sample();
  book.token = 'token-$userId';
  book.userId = userId;
  return book;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const photoChannel = MethodChannel('cloud.financialsteward.app/chat_photos');
  setUp(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, (call) async => call.method == 'pendingDeletes' ? <String>[] : null));
  tearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, null));

  test('snapshot cũ không thay lịch sau khi server đã tạo lời nhắc', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final calls = <MethodCall>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (call) async {
            calls.add(call);
            return true;
          });
      addTearDown(() => TestDefaultBinaryMessengerBinding
          .instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      final device = ReminderDevice()..failDelete = true;
      final started = Completer<void>();
      final snapshot = Completer<http.Response>();
      var reads = 0;
      final book = signedIn(device, MockClient((request) async {
        if (request.method == 'GET') {
          if (++reads == 1) {
            started.complete();
            return snapshot.future;
          }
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
        final payload = jsonDecode(request.body) as Map<String, dynamic>;
        return http.Response(jsonEncode({
          'reminder': {
            'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
            'title': payload['title'],
            'dueAt': payload['dueAt'],
            'timeZone': payload['timeZone'],
            'revision': 1,
          },
        }), 201, headers: {'content-type': 'application/json; charset=utf-8'});
      }), userA);
      final oldSync = book.syncNotifications();
      await started.future;
      await expectLater(
        book.createReminder('Nhắc đóng tiền', DateTime.utc(2099, 1, 2, 9, 30)),
        throwsA(predicate((error) => error.toString().contains('chưa xóa được'))),
      );
      snapshot.complete(http.Response('{"reminders":[],"total":0}', 200));
      await oldSync;
      final replace = calls.singleWhere((call) => call.method == 'replace');
      expect(replace.arguments['reminders'], [
        {
          'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
          'dueAtMs': DateTime.utc(2099, 1, 2, 2, 30).millisecondsSinceEpoch,
        },
      ]);
      book.dispose();
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('tạo lời nhắc trong lúc lập lịch kích hoạt đồng bộ lại', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final started = Completer<void>();
      final release = Completer<bool>();
      final replacements = <dynamic>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (call) async {
            if (call.method == 'bind') return true;
            if (call.method != 'replace') throw PlatformException(code: 'unexpected');
            replacements.add(call.arguments);
            if (replacements.length == 1) {
              started.complete();
              return release.future;
            }
            return true;
          });
      addTearDown(() => TestDefaultBinaryMessengerBinding
          .instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      var reads = 0;
      final book = signedIn(ReminderDevice(), MockClient((request) async {
        if (request.method == 'GET') {
          reads++;
          return http.Response(jsonEncode({
            'reminders': reads == 1 ? [] : [
              {
                'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
                'dueAt': '2099-01-02T02:30:00Z',
                'revision': 1,
              },
            ],
            'total': reads == 1 ? 0 : 1,
          }), 200);
        }
        final payload = jsonDecode(request.body) as Map<String, dynamic>;
        return http.Response(jsonEncode({
          'reminder': {
            'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
            'title': payload['title'],
            'dueAt': payload['dueAt'],
            'timeZone': payload['timeZone'],
            'revision': 1,
          },
        }), 201, headers: {'content-type': 'application/json; charset=utf-8'});
      }), userA);
      final sync = book.syncNotifications();
      await started.future;
      await book.createReminder('Nhắc đóng tiền', DateTime.utc(2099, 1, 2, 9, 30));
      release.complete(true);
      await sync;
      expect(replacements, hasLength(2));
      expect(replacements.last['reminders'], [
        {
          'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
          'dueAtMs': DateTime.utc(2099, 1, 2, 2, 30).millisecondsSinceEpoch,
        },
      ]);
      book.dispose();
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('snapshot sai ngày không thay đổi lịch trên thiết bị', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final calls = <MethodCall>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (call) async {
            calls.add(call);
            return true;
          });
      addTearDown(() => TestDefaultBinaryMessengerBinding
          .instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      final book = signedIn(ReminderDevice(), MockClient((_) async =>
          http.Response(jsonEncode({
            'reminders': [
              {
                'id': 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
                'dueAt': '2099-02-30T02:30:00Z',
                'revision': 1,
              },
            ],
            'total': 1,
          }), 200)), userA);
      await expectLater(book.syncNotifications(), throwsA(anything));
      expect(calls.where((call) => call.method == 'replace'), isEmpty);
      book.dispose();
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('snapshot thiếu bản ghi không xóa lịch trên thiết bị', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final calls = <MethodCall>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (call) async {
            calls.add(call);
            return true;
          });
      addTearDown(() => TestDefaultBinaryMessengerBinding
          .instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      final book = signedIn(ReminderDevice(), MockClient((_) async =>
          http.Response('{"reminders":[],"total":3}', 200)), userA);
      await expectLater(book.syncNotifications(), throwsA(anything));
      expect(calls.where((call) => call.method == 'replace'), isEmpty);
      book.dispose();
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('snapshot phiên cũ không đặt lịch sau khi đổi tài khoản', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final calls = <MethodCall>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (call) async {
            calls.add(call);
            return true;
          });
      addTearDown(() => TestDefaultBinaryMessengerBinding
          .instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      final started = Completer<void>();
      final response = Completer<http.Response>();
      final book = signedIn(ReminderDevice(), MockClient((_) async {
        started.complete();
        return response.future;
      }), userA);
      final sync = book.syncNotifications();
      await started.future;
      await book.sample();
      book.token = 'token-b';
      book.userId = userB;
      response.complete(http.Response('{"reminders":[],"total":0}', 200));
      await sync;
      expect(calls.where((call) => call.method == 'replace'), isEmpty);
      book.dispose();
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('phản hồi bật cũ không xóa thông báo phiên mới cùng tài khoản', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      const channel = MethodChannel('cloud.financialsteward.app/notifications');
      final started = Completer<void>();
      final release = Completer<void>();
      var enabled = false, requests = 0;
      String? activeSession;
      final leases = <String?>[];
      TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, (call) async {
            final args = call.arguments as Map;
            if (call.method == 'bind') {
              activeSession = args['session'] as String;
              return true;
            }
            if (call.method == 'enable') {
              leases.add(args['session'] as String?);
              enabled = true;
              if (++requests == 1) {
                started.complete();
                await release.future;
              }
              return {'permission': 'authorized', 'enabled': true};
            }
            if (call.method == 'clear') {
              if (args['session'] == null || args['session'] == activeSession) {
                enabled = false;
              }
              return true;
            }
            throw PlatformException(code: 'unexpected');
          });
      addTearDown(() => TestDefaultBinaryMessengerBinding
          .instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null));
      final book = signedIn(ReminderDevice(), MockClient((_) async =>
          http.Response('{}', 200)), userA);
      final old = book.notificationStatus(enable: true)
          .then<Object?>((_) => null, onError: (Object error) => error);
      await started.future;
      await book.sample();
      book.token = 'token-new';
      book.userId = userA;
      await book.notificationStatus(enable: true);
      release.complete();
      expect(await old, isNotNull);
      expect(enabled, isTrue);
      expect(leases, hasLength(2));
      expect(leases.first, isNotNull);
      expect(leases.first, isNot(leases.last));
      book.dispose();
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  test('không lưu nháp lời nhắc không hợp lệ và không gửi đi', () async {
    final device = ReminderDevice();
    var sent = 0;
    final book = signedIn(
      device,
      MockClient((_) async {
        sent++;
        return http.Response('{}', 201);
      }),
      userA,
    );
    for (final title in ['', ' ', 'x' * 201, 'nhắc\u0001việc']) {
      await expectLater(
        book.createReminder(title, DateTime.utc(2099, 1, 2, 9, 30)),
        throwsA(anything),
      );
      expect(device.drafts, isEmpty);
      expect(sent, 0);
    }
    for (final year in [0, 10000]) {
      await expectLater(
        book.createReminder('Nhắc việc', DateTime.utc(year, 1, 2)),
        throwsA(anything),
      );
      expect(device.drafts, isEmpty);
      expect(sent, 0);
    }
    book.dispose();
  });

  test('không gửi tạo lời nhắc nếu không lưu được khóa an toàn', () async {
    final device = ReminderDevice()..failWrite = true;
    var sent = 0;
    final book = signedIn(
      device,
      MockClient((_) async {
        sent++;
        return http.Response('{}', 201);
      }),
      userA,
    );
    await expectLater(
      book.createReminder('Nhắc đóng tiền', DateTime.utc(2099, 1, 2, 9, 30)),
      throwsA(anything),
    );
    expect(sent, 0);
    expect(device.drafts, isEmpty);
    book.dispose();
  });

  test('không ghi đè bản nháp khi chưa rõ kết quả tạo', () async {
    final device = ReminderDevice();
    var sent = 0;
    final book = signedIn(
      device,
      MockClient((_) async {
        sent++;
        throw http.ClientException('mất kết nối');
      }),
      userA,
    );
    await expectLater(
      book.createReminder('Nhắc đóng tiền', DateTime.utc(2099, 1, 2, 9, 30)),
      throwsA(anything),
    );
    final pending = device.drafts['$apiUrl:$userA'];
    expect(pending, isNotNull);
    await expectLater(
      book.createReminder('Không được ghi đè', DateTime.utc(2099, 2, 3, 10)),
      throwsA(anything),
    );
    expect(sent, 1);
    expect(device.drafts['$apiUrl:$userA'], pending);
    book.dispose();
  });

  test('mất phản hồi, đăng nhập lại thử đúng khóa và nội dung cũ', () async {
    final device = ReminderDevice();
    final requests = <Map<String, dynamic>>[];
    http.Client client() => MockClient((request) async {
      final payload = jsonDecode(request.body) as Map<String, dynamic>;
      requests.add(payload);
      if (requests.length == 1) throw http.ClientException('mất phản hồi');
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
    });
    final first = signedIn(device, client(), userA);
    await expectLater(
      first.createReminder('Nhắc đóng tiền', DateTime.utc(2099, 1, 2, 9, 30)),
      throwsA(anything),
    );
    await first.sample();
    first.dispose();
    final second = signedIn(device, client(), userA);
    final result = await second.retryReminder();
    expect(result['reminder']['title'], 'Nhắc đóng tiền');
    expect(requests, hasLength(2));
    expect(requests[1], requests[0]);
    expect(requests[0]['title'], 'Nhắc đóng tiền');
    expect(requests[0]['dueAt'], '2099-01-02T09:30:00+07:00');
    expect(requests[0]['timeZone'], 'Asia/Ho_Chi_Minh');
    expect(
      requests[0]['requestKey'],
      matches(
        RegExp(
          r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
        ),
      ),
    );
    expect(device.drafts, isEmpty);
    second.dispose();
  });

  test('đăng nhập dùng id người dùng từ server để cô lập lời nhắc', () async {
    final device = ReminderDevice();
    final book = Book(
      web: false,
      apiUrl: apiUrl,
      deviceSession: device,
      client: MockClient((request) async {
        if (request.url.path.endsWith('/login')) {
          return http.Response(
            jsonEncode({
              'token': 'token-a',
              'user': {'id': userA, 'email': 'test@example.invalid'},
            }),
            200,
          );
        }
        return http.Response(
          jsonEncode({'data': <String, dynamic>{}, 'revision': 1}),
          200,
        );
      }),
    );
    await book.sample();
    await book.signIn('test@example.invalid', 'test', false);
    expect(book.userId, userA);
    await book.sample();
    expect(book.userId, isEmpty);
    book.dispose();
  });

  test(
    'đổi tài khoản khi đang ghi nháp không gửi nhầm bằng phiên mới',
    () async {
      final device =
          ReminderDevice()
            ..writeStarted = Completer<void>()
            ..allowWrite = Completer<void>();
      var sent = 0;
      final book = signedIn(
        device,
        MockClient((_) async {
          sent++;
          return http.Response('{}', 201);
        }),
        userA,
      );
      final pending = book
          .createReminder('Nhắc riêng A', DateTime.utc(2099, 1, 2, 9, 30))
          .then<Object?>((_) => null, onError: (Object error) => error);
      await device.writeStarted!.future;
      await book.sample();
      book.token = 'token-b';
      book.userId = userB;
      device.allowWrite!.complete();
      expect(await pending, isNotNull);
      expect(sent, 0);
      expect(device.drafts['$apiUrl:$userA'], isNotNull);
      expect(device.drafts['$apiUrl:$userB'], isNull);
      book.dispose();
    },
  );

  test('không xóa bản nháp khi chưa xóa được lưu trữ sau ACK', () async {
    final device = ReminderDevice()..failDelete = true;
    final requests = <Map<String, dynamic>>[];
    final book = signedIn(
      device,
      MockClient((request) async {
        final payload = jsonDecode(request.body) as Map<String, dynamic>;
        requests.add(payload);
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
      userA,
    );
    await expectLater(
      book.createReminder('Nhắc đóng tiền', DateTime.utc(2099, 1, 2, 9, 30)),
      throwsA(anything),
    );
    final before = device.drafts['$apiUrl:$userA'];
    expect(before, isNotNull);
    await expectLater(
      book.createReminder('Không được tạo trùng', DateTime.utc(2099, 1, 2, 10)),
      throwsA(anything),
    );
    expect(requests, hasLength(1));
    device.failDelete = false;
    await book.retryReminder();
    expect(requests, hasLength(2));
    expect(requests[1], requests[0]);
    expect(device.drafts, isEmpty);
    book.dispose();
  });

  test('xóa tài khoản đợi ghi nháp đang chạy rồi mới xóa', () async {
    final device =
        ReminderDevice()
          ..writeStarted = Completer<void>()
          ..allowWrite = Completer<void>();
    var sent = 0;
    final book = signedIn(
      device,
      MockClient((_) async {
        sent++;
        return http.Response('{}', 201);
      }),
      userA,
    );
    final create = book
        .createReminder('Nhắc riêng A', DateTime.utc(2099, 1, 2, 9, 30))
        .then<Object?>((_) => null, onError: (Object error) => error);
    await device.writeStarted!.future;
    final delete = book.clearDeletedReminder(userA, book.sessionGeneration);
    device.allowWrite!.complete();
    await delete;
    expect(await create, isNotNull);
    expect(sent, 0);
    expect(device.drafts['$apiUrl:$userA'], isNull);
    book.dispose();
  });

  test('bản nháp tài khoản A không xuất hiện ở B hoặc sau đăng xuất', () async {
    final device = ReminderDevice();
    final a = signedIn(
      device,
      MockClient((_) async {
        throw http.ClientException('mất kết nối');
      }),
      userA,
    );
    await expectLater(
      a.createReminder('Nội dung riêng A', DateTime.utc(2099, 1, 2, 9, 30)),
      throwsA(anything),
    );
    final b = signedIn(
      device,
      MockClient((_) async => http.Response('{}', 200)),
      userB,
    );
    expect(await b.pendingReminder(), isNull);
    expect((await a.pendingReminder())?['title'], 'Nội dung riêng A');
    await a.sample();
    await expectLater(a.pendingReminder(), throwsA(anything));
    a.dispose();
    b.dispose();
  });
}
