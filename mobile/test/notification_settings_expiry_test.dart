import 'package:app/book.dart';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class NotificationTestDevice extends DeviceSession {
  @override
  bool get supported => true;

  @override
  Future<String?> read(String url) async => null;

  @override
  Future<String?> readReminder(String url, String userId) async => null;
}

class NotificationTestApp extends Steward {
  const NotificationTestApp(this.book, {super.key});
  final Book book;

  @override
  State<Steward> createState() => NotificationTestHome();
}

class NotificationTestHome extends Home {
  @override
  Book get b => (widget as NotificationTestApp).book;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const photoChannel = MethodChannel('cloud.financialsteward.app/chat_photos');
  setUp(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, (call) async => call.method == 'pendingDeletes' ? <String>[] : null));
  tearDown(() => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(photoChannel, null));
  const channel = MethodChannel('cloud.financialsteward.app/notifications');

  for (final screen in ['reminders', 'settings']) {
    for (final clearSucceeds in [true, false]) {
      testWidgets(
        '$screen: phiên hết hạn cảnh báo ${clearSucceeds ? 'đã tắt' : 'không xóa được'} thông báo',
        (tester) async {
          debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
          try {
            addTearDown(() => debugDefaultTargetPlatformOverride = null);
            tester.view.physicalSize = const Size(430, 932);
            tester.view.devicePixelRatio = 1;
            addTearDown(tester.view.resetPhysicalSize);
            addTearDown(tester.view.resetDevicePixelRatio);
            var enabled = true;
            tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
              channel,
              (call) async {
                if (call.method == 'bind') return true;
                if (call.method == 'status') {
                  return {'permission': 'authorized', 'enabled': enabled};
                }
                if (call.method == 'clear') {
                  if (!clearSucceeds) throw PlatformException(code: 'cleanup');
                  enabled = false;
                  return true;
                }
                if (call.method == 'disable') {
                  enabled = false;
                  return true;
                }
                throw PlatformException(code: 'unexpected');
              },
            );
            addTearDown(
              () => tester.binding.defaultBinaryMessenger
                  .setMockMethodCallHandler(channel, null),
            );
            final book = Book(
              web: false,
              apiUrl: 'https://api.example.test',
              deviceSession: NotificationTestDevice(),
              client: MockClient((request) async {
                if (request.url.path.endsWith('/notification-snapshot')) {
                  return http.Response('{}', 401);
                }
                return http.Response('{"reminders":[],"nextCursor":null}', 200);
              }),
            );
            await tester.pumpWidget(NotificationTestApp(book));
            await tester.pumpAndSettle();
            final home = tester.state<NotificationTestHome>(
              find.byType(NotificationTestApp),
            );
            home.update(() {
              book.token = 'token-a';
              book.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
              home.active = true;
            });
            if (screen == 'reminders') {
              home.personalReminders();
            } else {
              home.notificationSettings(sync: true);
            }
            await tester.pumpAndSettle();
            final text = find.byWidgetPredicate(
              (widget) =>
                  widget is Text &&
                  (widget.data ?? '').toLowerCase().contains(
                    'phiên đăng nhập hết hạn',
                  ),
            );
            expect(text, findsOneWidget);
            expect(find.textContaining('Hãy kết nối mạng'), findsNothing);
            expect(find.textContaining('Thông báo chỉ cập nhật'), findsNothing);
            expect(find.text('Bật thông báo iPhone'), findsNothing);
            final warning =
                (tester.widget<Text>(text).data ?? '').toLowerCase();
            expect(
              warning,
              contains(clearSucceeds ? 'đã tắt' : 'không thể xóa'),
            );
            if (!clearSucceeds) {
              await tester.tap(find.text('Thử tắt thông báo iPhone'));
              await tester.pumpAndSettle();
              expect(find.text('Bật thông báo iPhone'), findsOneWidget);
            }
          } finally {
            debugDefaultTargetPlatformOverride = null;
          }
        },
      );
    }
  }
}
