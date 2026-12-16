import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:local_auth/local_auth.dart';

class DeviceSession {
  final _auth = LocalAuthentication();
  final _storage = const FlutterSecureStorage(
    iOptions: IOSOptions(
      accessibility: KeychainAccessibility.unlocked_this_device,
    ),
  );

  bool get supported =>
      !kIsWeb &&
      (defaultTargetPlatform == TargetPlatform.iOS ||
          defaultTargetPlatform == TargetPlatform.android);
  String key(String url) => 'steward.session.v1.$url';
  Future<bool> available() async =>
      supported && await _auth.isDeviceSupported();
  Future<bool> authenticate() async {
    if (!supported) return false;
    try {
      return await _auth.authenticate(
        localizedReason: 'Xác thực để bảo vệ dữ liệu tài chính của bạn',
        persistAcrossBackgrounding: true,
      );
    } catch (_) {
      return false;
    }
  }

  Future<String?> read(String url) async =>
      supported ? await _storage.read(key: key(url)) : null;
  Future<void> write(String url, String token) async {
    if (supported) await _storage.write(key: key(url), value: token);
  }

  Future<void> clear(String url) async {
    if (supported) await _storage.delete(key: key(url));
  }

  String reminderKey(String url, String userId) =>
      'steward.reminder.v1.$url.$userId';

  Future<String?> readReminder(String url, String userId) async {
    if (!supported) throw StateError('Secure storage unavailable');
    return _storage.read(key: reminderKey(url, userId));
  }

  Future<void> writeReminder(String url, String userId, String value) async {
    if (!supported) throw StateError('Secure storage unavailable');
    await _storage.write(key: reminderKey(url, userId), value: value);
  }

  Future<void> clearReminder(String url, String userId) async {
    if (!supported) throw StateError('Secure storage unavailable');
    await _storage.delete(key: reminderKey(url, userId));
  }
}
