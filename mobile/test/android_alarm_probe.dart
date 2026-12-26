// Run only on a disposable Android emulator with notifications granted.
// flutter build apk --debug -t test/android_alarm_probe.dart --dart-define=CU_ALARM_PROBE=true
// Check the two-due notification, then reboot and inspect the next alarm with dumpsys.
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:app/book.dart';

Future<void> main() async {
  if (!kDebugMode || !const bool.fromEnvironment('CU_ALARM_PROBE')) return;
  WidgetsFlutterBinding.ensureInitialized();
  await Book.detectNotifications();
  const channel = MethodChannel('cloud.financialsteward.app/notifications');
  const lease = {
    'owner': 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
    'session': 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb',
  };
  Future<dynamic> call(String method, [Map args = lease]) =>
      channel.invokeMethod(method, args);
  assert(await call('bind') == true);
  assert((await call('enable'))['enabled']);
  final now = DateTime.now().millisecondsSinceEpoch;
  final batch = {
    ...lease,
    'reminders': [
      for (int n = 0; n < 2; n++)
        {'id': 'cccccccc-cccc-4ccc-8ccc-ccccccccccc$n', 'dueAtMs': now + 4000},
    ],
  };
  assert(await call('replace', batch) == true);
  final other = {...lease, 'session': 'dddddddd-dddd-4ddd-8ddd-dddddddddddd'};
  assert(await call('bind', other) == true);
  assert((await call('status', other))['enabled'] == false);
  try {
    await call('replace', batch);
    throw StateError('Stale session accepted');
  } on PlatformException {
    // Expected.
  }
  assert(await call('bind') == true);
  assert((await call('enable'))['enabled']);
  assert(await call('replace', batch) == true);
  assert(await call('clear', other) == true);
  assert((await call('status'))['enabled']);
  await Future<void>.delayed(const Duration(milliseconds: 4150));
  // Server snapshot omits due reminders. Android may still be waiting to deliver.
  final next = now + 180000;
  final snapshot = {
    ...lease,
    'reminders': [
      {'id': 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee', 'dueAtMs': next},
    ],
  };
  assert(await call('replace', snapshot) == true);
  assert(await call('replace', snapshot) == true);
  debugPrint('CU_ALARM next=$next');
}
