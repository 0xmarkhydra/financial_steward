import 'dart:async';
import 'language.dart';
import 'dart:convert';
import 'dart:math';
import 'package:shared_preferences/shared_preferences.dart';
import 'chat_photo_cache.dart';
import 'currency.dart';
export 'currency.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'device_session.dart';
import 'package:http/http.dart' as http;
import 'session_client.dart'
    if (dart.library.js_interop) 'session_client_web.dart'
    as transport;

typedef J = Map<String, dynamic>;
String iso(DateTime t) => t.toIso8601String().substring(0, 10);
// Both arguments use UTC fields for Vietnam wall time, like createReminder.
DateTime nextMonthlyReminder(DateTime anchor, DateTime now) {
  if (anchor.isAfter(now)) return anchor;
  DateTime occurrence(int month) => DateTime.utc(now.year, month,
      min(anchor.day, DateTime.utc(now.year, month + 1, 0).day),
      anchor.hour, anchor.minute, anchor.second, anchor.millisecond, anchor.microsecond);
  final current = occurrence(now.month);
  return current.isAfter(now) ? current : occurrence(now.month + 1);
}

String dm(DateTime t) => '${t.day}/${t.month}';
String id() => DateTime.now().microsecondsSinceEpoch.toString();
String _secureUuid() {
  final random = Random.secure();
  final bytes = List<int>.generate(16, (_) => random.nextInt(256));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  final hex = bytes.map((v) => v.toRadixString(16).padLeft(2, '0')).join();
  return '${hex.substring(0, 8)}-${hex.substring(8, 12)}-'
      '${hex.substring(12, 16)}-${hex.substring(16, 20)}-${hex.substring(20)}';
}
int total(Iterable<int> values) => values.fold(0, (a, b) => a + b);
int spending(J t) => t['refundOf'] != null ? -numOf(t['amount']) :
    t['type'] == 'expense' ? numOf(t['amount']) : 0;
// Resolve report headings from the picker, not the wording of past payments.
Map<String, String> expenseRoots(List<J> defaults, J preferences) {
  final roots = <String, String>{};
  for (final group in defaults.where((g) => g['kind'] == 'expense')) {
    final name = group['name'] as String;
    roots[name.toLowerCase()] = name;
    roots[spendingPath(name).first] = name;
    for (final item in (group['items'] as List? ?? const [])) {
      roots[item.toString().toLowerCase()] = name;
    }
  }
  for (final c in list(preferences, 'categories')) {
    if (c['kind'] != 'expense' || c['mergedInto'] != null) continue;
    final root = (c['name'] as String).split('>').first.trim();
    roots.putIfAbsent(root.toLowerCase(), () => root);
  }
  for (final rule in list(preferences, 'expenseAliases')) {
    final root = (rule['group'] as String).split('>').first.trim();
    roots.putIfAbsent(root.toLowerCase(), () => root);
  }
  return roots;
}

// Mirror the server's explicit category hierarchy for offline budgets.
List<String> spendingPath(String category) {
  const aliases = {
    'ăn tại nhà': 'ăn nhà', 'cafe': 'cà phê', 'cafe sữa': 'cà phê sữa',
    'ca cao': 'cacao', 'xăng xe': 'xăng', 'học tập': 'giáo dục',
    'nhà cửa': 'nhà ở', 'vui chơi giải trí': 'giải trí',
    'y tế': 'sức khỏe', 'sức khoẻ': 'sức khỏe',
  };
  const parents = {
    'ăn ngoài': 'ăn uống', 'ăn nhà': 'ăn uống', 'đồ ăn': 'ăn uống',
    'ăn sáng': 'ăn uống', 'ăn trưa': 'ăn uống', 'ăn tối': 'ăn uống',
    'ăn vặt': 'ăn uống', 'đồ uống': 'ăn uống', 'cà phê': 'đồ uống',
    'trà sữa': 'đồ uống', 'cacao': 'đồ uống', 'cà phê sữa': 'cà phê',
    'cà phê đen': 'cà phê', 'cà phê đá': 'cà phê', 'đi chợ': 'ăn nhà',
    'thực phẩm': 'ăn nhà', 'nhà hàng': 'ăn ngoài', 'xăng': 'đi lại',
    'taxi': 'đi lại', 'xe buýt': 'đi lại', 'giao thông': 'đi lại',
    'giải trí': 'hưởng thụ', 'du lịch': 'hưởng thụ', 'làm đẹp': 'hưởng thụ',
    'mỹ phẩm': 'hưởng thụ', 'phim ảnh ca nhạc': 'hưởng thụ',
    'thuê nhà': 'nhà ở', 'điện nước': 'nhà ở', 'tiền nhà': 'nhà ở',
    'cưới': 'hiếu hỉ', 'đám cưới': 'hiếu hỉ', 'đám tang': 'hiếu hỉ',
    'mừng cưới': 'hiếu hỉ', 'quà biếu': 'hiếu hỉ', 'mừng tuổi': 'hiếu hỉ',
    'thuốc': 'sức khỏe', 'khám bệnh': 'sức khỏe', 'học phí': 'giáo dục',
    'phần mềm': 'công nghệ', 'ai': 'công nghệ',
  };
  String key(String s) {
    final name = s.toLowerCase().trim().replaceAll(RegExp(r'\s+'), ' ');
    return aliases[name] ?? name;
  }
  final nodes = <String>[];
  for (final part in category.split('>')) {
    final node = key(part);
    if (node.isEmpty) continue;
    final branch = [node];
    if (!category.contains('>') && !parents.containsKey(node)) {
      var prefix = node;
      while (prefix.contains(' ')) {
        prefix = prefix.substring(0, prefix.lastIndexOf(' '));
        if (parents.containsKey(key(prefix))) {
          branch.add(key(prefix));
          break;
        }
      }
    }
    while (parents.containsKey(branch.last)) {
      branch.add(parents[branch.last]!);
    }
    for (final name in nodes.isEmpty || nodes.first == branch.last ? branch.reversed : [node]) {
      if (!nodes.contains(name)) nodes.add(name);
    }
  }
  return nodes.isEmpty ? ['khác'] : nodes;
}

bool inCategory(String? category, String group) {
  if (category == null) return false;
  final actual = spendingPath(category);
  final wanted = spendingPath(group);
  if (!group.contains('>')) return actual.contains(wanted.last);
  if (wanted.length < 2 || actual.length < wanted.length) return false;
  for (var i = 0; i < wanted.length; i++) {
    if (actual[i] != wanted[i]) return false;
  }
  return true;
}

String originalLabel(J t) => ((t['originalAmount'] as String).replaceAll('.', ',')) + ' ' + t['originalCurrency'];

String transactionTitle(J t) => t['refundOf'] == null ? t['category'] : 'Hoàn tiền · ${t["category"]}';

int numOf(dynamic x) => (x as num?)?.round() ?? 0;
List<J> list(J d, String k) => (d[k] as List? ?? []).cast<J>();

Iterable<J> cardPeriodPayments(J debt, J statement, Iterable<J> payments) =>
    payments.where((p) =>
        p['debtId'] == debt['id'] &&
        ((p['period'] ?? '') == ''
                ? p['date'].toString().substring(0, 7)
                : p['period']) == statement['period']);

({int minimum, int remaining}) cardStatementDue(J debt, J statement, Iterable<J> payments) {
  final paid = total(
      cardPeriodPayments(debt, statement, payments).map((p) =>
          p['cardMethod'] == 'rollover' ? 0 :
          numOf(p['principal']) + numOf(p['interest']) +
          (p['cardMethod'] == 'minimum' ? numOf(p['fee']) : 0)));
  return (
    minimum: max(0, numOf(statement['minimumDue']) - paid),
    remaining: max(0, numOf(statement['statementBalance']) - paid),
  );
}

int cardRolloverFeeRemaining(J debt, J statement, Iterable<J> payments) =>
    max(0, numOf(statement['rolloverFee']) - total(
      cardPeriodPayments(debt, statement, payments)
          .where((p) => p['cardMethod'] == 'rollover')
          .map((p) => numOf(p['fee']))));

String investmentTitle(J x) {
  final label = const {'invest':'Bỏ vốn','recover':'Thu hồi','fee':'Phí','close':'Kết thúc','opening':'Vốn ban đầu'}[x['operation']];
  return '$label · ${x["name"]}';
}

Event transferEvent(J x) => Event(x['date'], '${x["from"]} → ${x["to"]}',
    -numOf(x['fee']), true, 'transfers', x);

Event loanReceiptEvent(J loan, J r) => Event(
    r['date'], '${loan["borrower"]} trả', numOf(r['amount']) + numOf(r['interest']),
    true, 'receipts', r, loan: loan);

Event debtPaymentEvent(J? debt, J payment) {
  final type = payment['cardMethod'] == 'rollover' ? 'Phí đáo thẻ'
      : debt?['kind'] == 'card' ? 'Trả thẻ' : 'Trả nợ';
  return Event(payment['date'], debt?['name'] == null ? type : '$type · ${debt!["name"]}',
      -numOf(payment['principal']) - numOf(payment['interest']) - numOf(payment['fee']),
      true, 'payments', payment, debt: debt);
}

final estimatedSuffix = RegExp(r' \(ngày và mức trả tạm tính\)$', caseSensitive: false);

class Event {
  final J? loan, debt;
  final String day, name, kind;
  final int value;
  final bool done;
  final J raw;
  bool get estimated => !done && value < 0 && estimatedSuffix.hasMatch(name);
  bool get transfer => kind == 'transfers';
  final int? interestDue, round;
  final int? reference;
  final int? statementRemaining;
  bool get marker => reference != null;
  bool get onCard => done && (kind == 'transactions' || kind == 'receivables') && raw['cardId'] != null;
  int get cashValue => onCard ? 0 : value;
  bool get cardPayment => debt?['kind'] == 'card';
  int get ledgerValue {
    if (kind == 'investments') return 0;
    if (done && kind == 'receivables') return 0;
    if (kind == 'receipts') return numOf(raw['interest']);
    return cardPayment ? value + numOf(raw['principal']) : value;
  }
  int get displayAmount => transfer ? numOf(raw['amount']) : value;
  int get spent => switch (kind) {
    'payments' when done => numOf(raw['interest']) + numOf(raw['fee']),
    'transactions' => spending(raw),
    _ => transfer ? -value : 0,
  };
  String? get spendingCategory {
    if (kind != 'payments') return transfer ? 'Phí chuyển tiền' : raw['category'];
    if (raw['cardMethod'] == 'rollover') return 'Ngân hàng > Phí đáo thẻ';
    if (numOf(raw['interest']) == 0) return 'Ngân hàng > Phí vay và thẻ';
    if (numOf(raw['fee']) == 0) return 'Ngân hàng > Lãi vay và thẻ';
    return 'Ngân hàng > Lãi và phí vay';
  }
  Event(this.day, this.name, this.value, this.done, this.kind, this.raw, {this.debt, this.loan, this.interestDue, this.round, this.reference, this.statementRemaining});
}

class SessionApiError implements Exception {
  final int status;
  final String message;
  const SessionApiError(this.status, this.message);
  @override
  String toString() => message;
}

class Book {
  Book({
    http.Client? client,
    bool? web,
    String? apiUrl,
    DeviceSession? deviceSession,
  }) : device = deviceSession ?? DeviceSession(),
       _client = client ?? transport.createSessionClient(),
       web = web ?? transport.cookieSession,
       apiUrl = apiUrl ?? url;
  final http.Client _client;
  final DeviceSession device;
  final chatPhotos = ChatPhotoCache();
  final _pendingPhotoOwners = <String>{};
  bool get supportsChatPhotos => !web && chatPhotos.supported &&
      (defaultTargetPlatform == TargetPlatform.iOS || defaultTargetPlatform == TargetPlatform.android);
  bool remembered = false;
  bool lockEnabled = false;
  bool get nativeSession =>
      !web && device.supported && apiUrl.startsWith('https://');
  final bool web;
  final String apiUrl;
  bool _webSignedIn = false;
  int _sessionGeneration = 0;
  bool _reminderBusy = false;
  // ponytail: retain ambiguous web writes in this tab only; use server drafts for reload recovery.
  J? _webReminder;
  int _notificationSequence = 0, _reminderEpoch = 0;
  int? _notificationLeaseGeneration;
  String? _notificationLease;
  static const _notifications = MethodChannel(
    'cloud.financialsteward.app/notifications',
  );
  final _reminderWrites = <String, Future<void>>{};
  static final _sessionStorageTail = <String, Future<void>>{};

  Future<T> _withSessionStorage<T>(Future<T> Function() operation) {
    final previous = _sessionStorageTail[apiUrl] ?? Future<void>.value();
    final done = Completer<void>();
    final tail = done.future;
    _sessionStorageTail[apiUrl] = tail;
    return () async {
      await previous;
      try {
        return await operation();
      } finally {
        if (identical(_sessionStorageTail[apiUrl], tail)) {
          _sessionStorageTail.remove(apiUrl);
        }
        done.complete();
      }
    }();
  }
  int get sessionGeneration => _sessionGeneration;
  bool isReminderSession(int generation, String owner) =>
      generation == _sessionGeneration && userId == owner && !demo;
  bool get canRestore =>
      (web || nativeSession) && apiUrl.startsWith('https://');
  static bool _androidReminders = false;
  static bool _androidPhotos = false;
  bool get androidPhotos => _androidPhotos && !kIsWeb && defaultTargetPlatform == TargetPlatform.android && nativeSession;
  static Future<bool> _supported(MethodChannel channel) async {
    if (kIsWeb || defaultTargetPlatform != TargetPlatform.android) return false;
    try {
      return await channel.invokeMethod<bool>('supported')
          .timeout(const Duration(seconds: 2)) == true;
    } on MissingPluginException {
      // Build 34 lacks Android scheduling and folder scanning.
      return false;
    } on PlatformException {
      return false;
    } on TimeoutException {
      return false;
    }
  }

  static Future<void> detectNotifications() async {
    _androidReminders = await _supported(_notifications);
  }

  static Future<void> detectPhotos() async {
    _androidPhotos = await _supported(const MethodChannel('cloud.financialsteward.app/receipts'));
  }

  bool get supportsNotifications => nativeSession && !kIsWeb &&
      (defaultTargetPlatform == TargetPlatform.iOS || _androidReminders);
  String get notificationDevice => _androidReminders ? 'Android' : 'iPhone';
  bool get supportsPhotoScan => androidPhotos ||
      !kIsWeb && defaultTargetPlatform == TargetPlatform.iOS && nativeSession;

  String requestKey() => _secureUuid();

  String get notificationLease {
    if (_notificationLeaseGeneration != _sessionGeneration) {
      _notificationLeaseGeneration = _sessionGeneration;
      _notificationLease = _secureUuid();
    }
    return _notificationLease!;
  }

  Future<void> bindNotifications(String owner, int generation, String lease) async {
    if (!isReminderSession(generation, owner)) throw 'Phiên đã thay đổi.';
    final result = await _notifications.invokeMethod<dynamic>('bind', {
      'owner': owner,
      'session': lease,
    });
    if (result != true || !isReminderSession(generation, owner)) {
      throw 'Không thể xác nhận phiên thông báo.';
    }
  }

  Future<J> notificationStatus({bool enable = false}) async {
    if (!supportsNotifications || demo || userId.isEmpty) {
      throw 'Không thể kiểm tra thông báo trên thiết bị này.';
    }
    final owner = userId, generation = _sessionGeneration;
    final lease = notificationLease;
    await bindNotifications(owner, generation, lease);
    final result = await _notifications.invokeMethod<dynamic>(
      enable ? 'enable' : 'status',
      {'owner': owner, 'session': lease},
    );
    if (!isReminderSession(generation, owner)) {
      throw 'Phiên đã thay đổi. Hãy kiểm tra lại thông báo.';
    }
    if (result is! Map ||
        result['enabled'] is! bool ||
        !['notDetermined', 'denied', 'authorized'].contains(result['permission'])) {
      throw 'Không thể kiểm tra quyền thông báo.';
    }
    return Map<String, dynamic>.from(result);
  }

  Future<void> changeRemoteSource(bool remote, {bool renew = false, bool Function()? inForeground}) async {
    final owner = userId, generation = sessionGeneration;
    final args = {'owner': owner, 'session': notificationLease};
    void check() {
      if (!isReminderSession(generation, owner)) throw 'Phiên đã thay đổi.';
    }
    final status = await notificationStatus();
    check();
    if (status['remoteCapable'] != true) throw 'Cần cập nhật Cú trên iPhone.';
    Future<void> restoreLocal() async {
      check();
      await disableNotifications(remote: true);
      check();
      if (status['permission'] == 'authorized') {
        await notificationStatus(enable: true);
        check();
        await syncNotifications();
      }
    }
    if (!remote) return restoreLocal();
    if (renew && (status['remoteOnly'] != true || status['permission'] != 'authorized')) return;
    if (!renew && (status['enabled'] != true || status['permission'] != 'authorized')) {
      throw 'Bật thông báo iPhone trước khi chuyển nguồn.';
    }
    final device = await _notifications.invokeMapMethod<String, dynamic>('remoteToken', args);
    check();
    if (device == null || device['token'] is! String ||
        !const ['sandbox', 'production'].contains(device['environment'])) {
      throw 'Chưa đăng ký được với Apple. Lịch trên iPhone vẫn được giữ.';
    }
    if (inForeground?.call() == false) throw 'Giữ Cú mở để xác minh thông báo.';
    if (renew) device['renew'] = true;
    final start = await api('push/remote', method: 'POST', body: device);
    check();
    if (renew && start['enabled'] == true) return;
    if (start['pending'] != true) throw 'Chưa bắt đầu xác minh thông báo.';
    final proof = await _notifications.invokeMethod<String>('remoteProof', args);
    check();
    if (proof == null || !RegExp(r'^[A-Za-z0-9_-]{43}$').hasMatch(proof)) {
      throw 'Chưa nhận được xác minh. Lịch trên iPhone vẫn được giữ.';
    }
    if (inForeground?.call() == false) throw 'Giữ Cú mở để xác minh thông báo.';
    if (renew) {
      final current = await notificationStatus();
      check();
      if (current['remoteOnly'] != true || current['permission'] != 'authorized' ||
          inForeground?.call() == false) return;
      final result = await api('push/remote', method: 'POST',
          body: {...device, 'proof': proof, 'localDisabled': true});
      check();
      if (result['enabled'] != true) throw 'Chưa xác minh lại được iPhone.';
      return;
    }
    _notificationSequence++;
    try {
      final cleared = await _notifications.invokeMethod<bool>('suspendLocal', args);
      check();
      if (cleared != true) throw 'Chưa tắt được lịch trên iPhone.';
      if (inForeground?.call() == false) throw 'Đã rời màn hình xác minh.';
      final result = await api('push/remote', method: 'POST',
          body: {...device, 'proof': proof, 'localDisabled': true});
      check();
      if (result['enabled'] == true) return;
    } catch (_) {
      check();
    }
    try {
      final state = await api('push/remote');
      check();
      if (state['enabled'] == true) return;
      await restoreLocal();
    } catch (e) {
      if (e is SessionApiError && e.status == 401) rethrow;
      throw 'Chưa xác nhận được nguồn nhắc. Kết nối mạng và mở lại Thông báo iPhone để kiểm tra.';
    }
    throw 'Chưa chuyển được nguồn. Đã khôi phục lịch trên iPhone.';
  }

  Future<int?> syncNotifications({bool checkInsOnly = false}) => _syncNotifications(0, checkInsOnly);

  Future<int?> _syncNotifications(int attempt, bool checkInsOnly) async {
    if (!supportsNotifications || demo || userId.isEmpty) {
      throw 'Không thể đồng bộ thông báo trên thiết bị này.';
    }
    final owner = userId, generation = _sessionGeneration;
    final sequence = ++_notificationSequence, epoch = _reminderEpoch;
    final lease = notificationLease;
    await bindNotifications(owner, generation, lease);
    if (!isReminderSession(generation, owner) || sequence != _notificationSequence) return null;
    Future<int?> retry() {
      if (attempt >= 2) throw 'Lời nhắc đang thay đổi. Hãy thử đồng bộ lại.';
      return _syncNotifications(attempt + 1, checkInsOnly);
    }
    final J snapshot;
    try {
      snapshot = await api('reminders/notification-snapshot');
      if (!isReminderSession(generation, owner) || sequence != _notificationSequence) return null;
      if (snapshot['bookRevision'] case final int remote) {
        if (remote > revision) {
          await reload(minimumRevision: remote);
          if (!isReminderSession(generation, owner) || sequence != _notificationSequence) return null;
          if (revision < remote) return retry();
        }
      }
    } on SessionApiError catch (e) {
      if (e.status != 401 || !isReminderSession(generation, owner)) rethrow;
      try {
        await clearNotifications(owner, lease: lease);
      } catch (_) {
        throw SessionApiError(
          401,
          'Phiên đăng nhập hết hạn. Không thể xóa thông báo cũ; hãy tắt thông báo trong Cài đặt $notificationDevice.',
        );
      }
      throw const SessionApiError(
        401,
        'Phiên đăng nhập hết hạn. Thông báo đã tắt; hãy đăng nhập và bật lại.',
      );
    }
    if (!isReminderSession(generation, owner) || sequence != _notificationSequence) return null;
    if (epoch != _reminderEpoch) return retry();
    final rows = snapshot['reminders'], total = snapshot['total'];
    if (rows is! List || total is! int || total < 0 ||
        rows.length != min(total, 50)) {
      throw 'Không thể đọc danh sách để đồng bộ thông báo.';
    }
    final ids = <String>{}, reminders = <J>[];
    for (final row in rows) {
      if (row is! J || row['id'] is! String ||
          !RegExp(r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$').hasMatch(row['id']) ||
          !ids.add(row['id']) || row['dueAt'] is! String ||
          row['revision'] is! int || row['revision'] < 1) {
        throw 'Không thể đọc danh sách để đồng bộ thông báo.';
      }
      final match = RegExp(
        r'^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d{1,9})?Z$',
      ).firstMatch(row['dueAt']);
      final due = DateTime.tryParse(row['dueAt']);
      if (match == null || due == null || due.year < 1 ||
          due.year != int.parse(match[1]!) || due.month != int.parse(match[2]!) ||
          due.day != int.parse(match[3]!) || due.hour != int.parse(match[4]!) ||
          due.minute != int.parse(match[5]!) || due.second != int.parse(match[6]!)) {
        throw 'Không thể đọc thời gian thông báo.';
      }
      if (due.isAfter(DateTime.now())) {
        reminders.add({'id': row['id'], 'dueAtMs': due.millisecondsSinceEpoch});
      }
    }
    if (!isReminderSession(generation, owner) || sequence != _notificationSequence) return null;
    if (epoch != _reminderEpoch) return retry();
    // Never displace a personal reminder. Keep lock-screen reminders free of financial details.
    final prefs = await checkInPreferences();
    if (!isReminderSession(generation, owner) || sequence != _notificationSequence) return null;
    if (epoch != _reminderEpoch) return retry();
    final personal = checkInsOnly ? List<J>.of(reminders) : reminders;
    if (checkInsOnly) reminders.clear();
    if (prefs != null && prefs.getBool('cu.checkIn.$owner') != false) {
      final now = DateTime.now().toUtc();
      final vn = now.add(const Duration(hours: 7));
      final dues = dueWindow(vn, days: 9);
      final dueDays = dues.where((e) => e.day.compareTo(iso(vn)) >= 0).map((e) => e.day).toSet()
        ..addAll(statementRisks(vn, days: 9).map((e) => e.day));
      // iOS holds 64 at once and keeps the old ones until the new ones are in.
      final limit = min(50, reminders.length + max(7, min(14, (64 - personal.length) ~/ 2)));
      for (var i = 0; i < 7; i++) {
        final day = DateTime.utc(vn.year, vn.month, vn.day + i);
        final ask = dueNotice(day, prefs, dues);
        final early = ask != null || [0, 1, 3].any((offset) =>
            dueDays.contains(iso(DateTime.utc(vn.year, vn.month, vn.day + i + offset))));
        final morning = DateTime.utc(vn.year, vn.month, vn.day + i, 2);
        final night = DateTime.utc(vn.year, vn.month, vn.day + i, 13);
        final useMorning = early && morning.isAfter(now);
        // A bill due that day is asked about again in the evening.
        for (final at in [if (useMorning) morning, if (!useMorning || dueDays.contains(iso(day))) night]) {
          if (reminders.length >= limit || !at.isAfter(now) || personal.any((r) =>
              (r['dueAtMs'] - at.millisecondsSinceEpoch).abs() < 3600000)) continue;
          final body = dueNotice(day, prefs, dues, evening: at == night);
          reminders.add({'id': 'c0ffee00-0000-4000-8000-${at.millisecondsSinceEpoch ~/ 10}',
            'dueAtMs': at.millisecondsSinceEpoch, if (body != null) 'body': body});
        }
      }
    }
    final result = await _notifications.invokeMethod<dynamic>('replace', {
      'owner': owner,
      'session': lease,
      if (checkInsOnly) 'checkInsOnly': true,
      'reminders': reminders,
    });
    if (!isReminderSession(generation, owner) || sequence != _notificationSequence) return null;
    if (result != true) throw 'Chưa thể xác nhận lịch thông báo trên $notificationDevice.';
    if (epoch != _reminderEpoch) return retry();
    return total;
  }

  void reminderChanged() => _reminderEpoch++;

  Future<void> clearNotifications(String owner, {String? lease}) async {
    _notificationSequence++;
    if (supportsNotifications && owner.isNotEmpty) {
      final currentLease = lease ?? notificationLease;
      if (lease == null) {
        await bindNotifications(owner, _sessionGeneration, currentLease);
      }
      final result = await _notifications.invokeMethod<dynamic>('clear', {
        'owner': owner,
        'session': currentLease,
      });
      if (result != true) throw 'Không thể xác nhận đã xóa lịch thông báo.';
    }
  }

  Future<void> disableNotifications({bool remote = false}) async {
    final owner = userId, generation = _sessionGeneration;
    if (remote) {
      final removed = await api('push/remote', method: 'DELETE');
      if (!isReminderSession(generation, owner)) throw 'Phiên đã thay đổi.';
      if (removed['enabled'] != false) throw 'Chưa xác nhận ngắt thông báo máy chủ.';
    }
    _notificationSequence++;
    final lease = notificationLease;
    await bindNotifications(owner, generation, lease);
    final result = await _notifications.invokeMethod<dynamic>('disable', {
      'owner': owner,
      'session': lease,
    });
    if (result != true) throw 'Không thể xác nhận đã tắt thông báo.';
    if (!isReminderSession(generation, owner)) {
      throw 'Phiên đã thay đổi. Hãy kiểm tra lại thông báo.';
    }
  }
  void dispose() => _client.close();
  List<J> categoryDefaults = [];
  J _data = {};
  J get data => _data;
  set data(J value) {
    _data = value;
    final code = (value['preferences'] as Map?)?['currency'];
    ledgerCurrency = ledgerCurrencies.containsKey(code) ? code as String : 'VND';
  }

  /// The currency can change only while no amount would change meaning.
  bool get currencyOpen {
    final p = data['preferences'];
    return !demo && p is Map && data['cashOpening'] == null &&
        const ['investments', 'savingsGoals', 'walletOpenings', 'transfers', 'receivables', 'debts', 'debtReconciliations', 'transactions',
          'payments', 'budgets', 'periodBudgets', 'rollovers', 'phuongGroups', 'phuongEntries', 'cashPlans']
            .every((k) => (data[k] as List? ?? const []).isEmpty) &&
        const ['monthlyIncome', 'essentials', 'reserve'].every((k) => numOf(p[k]) == 0);
  }

  Future<void> setCurrency(String code) => edit((d) => d['preferences']['currency'] = code);
  int revision = 0;
  String provider = '';
  String token = '', email = '', userId = '';
  String? _refreshToken, _savedRecord;
  DateTime? _renewAt;
  Future<void>? _renewal;
  void _resetTokens() {
    _webReminder = null;
    token = '';
    _refreshToken = null;
    _renewAt = null;
    lockEnabled = false;
    remembered = false;
    _renewal = null;
    _savedRecord = null;
  }

  String _record(
    String access,
    String refresh,
    String owner,
    String lease,
    DateTime renewAt,
    bool locked,
  ) => jsonEncode({
    'locked': locked,
    'token': access,
    'refreshToken': refresh,
    'retryKey': _secureUuid(),
    'owner': owner,
    'lease': lease,
    'renewAt': renewAt.toIso8601String(),
  });

  DateTime _renewTime(J response) {
    if (response['expiresIn'] != 900 ||
        response['token'] is! String ||
        response['refreshToken'] is! String ||
        (response['token'] as String).length != 43 ||
        (response['refreshToken'] as String).length != 43) {
      throw const FormatException('Phiên đăng nhập không hợp lệ.');
    }
    return DateTime.now().toUtc().add(const Duration(minutes: 14));
  }

  Future<void> _renew(int generation, String used) {
    if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
    if (token != used) return Future.value();
    final pending = _renewal;
    if (pending != null) return pending;
    final secret = _refreshToken!;
    return _renewal = _withSessionStorage(() async {
      if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
      final saved = _savedRecord;
      if (remembered && (saved == null || await device.read(apiUrl) != saved))
        throw 'Phiên đã thay đổi.';
      if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
      final record = remembered ? jsonDecode(saved!) as J : null;
      final retryKey = record?['retryKey'] as String? ?? _secureUuid();
      if (record != null && record['retryKey'] == null) {
        final pending = jsonEncode({...record, 'retryKey': retryKey});
        await device.write(apiUrl, pending);
        if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
        _savedRecord = pending;
      }
      Future<J> rotate() => _send(
        'auth/refresh',
        method: 'POST',
        body: {'refreshToken': secret, 'retryKey': retryKey},
      );
      J result;
      try {
        result = await rotate();
      } catch (e) {
        if (generation != _sessionGeneration ||
            !(e is http.ClientException || e is TimeoutException || e is FormatException ||
              e is SessionApiError && const [502, 503, 504].contains(e.status))) rethrow;
        await Future<void>.delayed(const Duration(milliseconds: 350));
        if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
        result = await rotate();
      }
      if (generation != _sessionGeneration || token != used)
        throw 'Phiên đã thay đổi.';
      final renewAt = _renewTime(result);
      final access = result['token'] as String,
          refresh = result['refreshToken'] as String;
      final owner = record?['owner'] ?? userId;
      if (result['user']?['id'] != owner) throw 'Tài khoản đã thay đổi.';
      if (record != null) {
        final updated = _record(
          access,
          refresh,
          owner,
          record['lease'],
          renewAt,
          lockEnabled,
        );
        await device.write(apiUrl, updated);
        if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
        _savedRecord = updated;
      }
      token = access;
      _refreshToken = refresh;
      _renewAt = renewAt;
    }).whenComplete(() {
      if (generation == _sessionGeneration) _renewal = null;
    });
  }

  static const url = String.fromEnvironment('API_URL');
  bool get demo => token.isEmpty && !_webSignedIn;
  DateTime get today =>
      demo
          ? DateTime(2026, 12, 12)
          : DateTime.parse(
            iso(DateTime.now().toUtc().add(const Duration(hours: 7))),
          );
  List<J> items(String k) => list(data, k);
  // Net spending so far today or since Monday, for a daily or weekly cap.
  int periodSpent(J budget, DateTime now) {
    final to = iso(now);
    final from = budget['period'] == 'week'
        ? iso(DateTime(now.year, now.month, now.day - now.weekday + 1)) : to;
    return total(events(now, asOf: now).where((e) => e.spent != 0 &&
        e.day.compareTo(from) >= 0 && e.day.compareTo(to) <= 0 &&
        inCategory(e.spendingCategory, budget['category'])).map((e) => e.spent));
  }
  Future<void> sample() async {
    final previousOwner = userId;
    final generation = ++_sessionGeneration;
    userId = '';
    _resetTokens();
    _webSignedIn = false;
    remembered = false;
    data = {};
    if (supportsChatPhotos && previousOwner.isNotEmpty) {
      await chatPhotos.deleteOwner(previousOwner);
    }
    if (generation != _sessionGeneration || userId.isNotEmpty || token.isNotEmpty) return;
    revision = 0;
    email = 'Bản trải nghiệm';
    data = {
      'version': 1,
      'transactions': [],
      'cashPlans': [],
      'cashOpening': {'date': '2026-12-01', 'amount': 10000000},
      'budgets': [
        {'category': 'Ăn uống', 'limit': 3000000},
        {'category': 'Đi chợ', 'limit': 1500000},
      ],
      'preferences': {
        'monthlyIncome': 25000000,
        'reserve': 4000000,
        'strategy': 'avalanche',
        'essentials': 9000000,
      },
      'debts': [],
      'payments': [],
    };
    for (final row in sampleData) {
      final day = row[0] as int,
          v = (row[1] as int) * 1000,
          name = row[2] as String;
      final date = iso(DateTime(2026, 12, day));
      final done = day < 12 || name == 'Ăn trưa';
      data[done ? 'transactions' : 'cashPlans'].add({
        'id': 's${data[done ? "transactions" : "cashPlans"].length}',
        'amount': v.abs(),
        'note': '',
        if (done) ...{
          'category': name,
          'date': date,
          'type': v > 0 ? 'income' : 'expense',
        } else ...{
          'title': name,
          'dueDate': date,
          'direction': v > 0 ? 'in' : 'out',
          'status': 'planned',
        },
      });
    }
  }

  Future<J> api(
    String path, {
    String method = 'GET',
    J? body,
    void Function(String)? onDelta,
    void Function(String)? onTool,
    Future<void>? abortTrigger,
  }) async {
    final generation = _sessionGeneration;
    final auth = const {'auth/register', 'auth/login', 'auth/social', 'auth/reset-password', 'auth/email-status'}.contains(path);
    final renewable = !auth && nativeSession && _refreshToken != null;
    if (renewable && (_renewal != null || !_renewAt!.isAfter(DateTime.now()))) {
      await _renew(generation, token);
    }
    if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
    final used = token;
    Future<J> send() => _send(
      path,
      method: method,
      body: body,
      onDelta: onDelta,
      onTool: onTool,
      abortTrigger: abortTrigger,
      bearer: auth ? '' : token,
    );
    try {
      return await send();
    } on SessionApiError catch (e) {
      if (!renewable || e.status != 401 || generation != _sessionGeneration)
        rethrow;
      await _renew(generation, used);
      if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
      return send();
    }
  }

  // Only these writes have durable server receipts. Never replay the AI prompt.
  Future<J> chatWrite(String path, J body, bool Function() current) async {
    if (path != 'ai/confirm') {
      throw ArgumentError.value(path);
    }
    final owner = userId, generation = _sessionGeneration;
    Future<J> send() => api(path, method: 'POST', body: body);
    try {
      return await send();
    } catch (e) {
      if (e is! http.ClientException && e is! TimeoutException && e is! FormatException &&
          !(e is SessionApiError && const [502, 503, 504].contains(e.status))) rethrow;
      await Future<void>.delayed(const Duration(milliseconds: 350));
      if (!isReminderSession(generation, owner) || !current()) rethrow;
      return send();
    }
  }

  Future<J> _send(
    String path, {
    required String method,
    J? body,
    String bearer = '',
    void Function(String)? onDelta,
    void Function(String)? onTool,
    Future<void>? abortTrigger,
  }) async {
    if (!apiUrl.startsWith('https://')) {
      throw 'Chưa cấu hình API HTTPS. Bạn có thể dùng bản trải nghiệm.';
    }
    final req = http.AbortableRequest(method, Uri.parse('$apiUrl/api/v1/$path'), abortTrigger: abortTrigger)
      ..followRedirects = false;
    req.headers['Accept-Language'] = appLanguage;
    req.headers['Content-Type'] = 'application/json';
    if (web) {
      req.headers['X-Steward-Web'] = '1';
      if (userId.isNotEmpty) req.headers['X-Steward-Owner'] = userId;
    } else if (bearer.isNotEmpty) {
      req.headers['Authorization'] = 'Bearer $bearer';
    }
    if (body != null) req.bodyBytes = utf8.encode(jsonEncode(body));
    if (onDelta != null) req.headers['Accept'] = 'application/x-ndjson';
    return _receive(req, onDelta, onTool).timeout(
      Duration(seconds: onTool != null || path == 'ai/chat?turn=long' ? 108 : path == 'ai/reminder-proposal' || path == 'backup' ? 30 : 15),
    );
  }

  Future<J> _receive(
    http.Request req,
    void Function(String)? onDelta,
    void Function(String)? onTool,
  ) async {
    final res = await _client.send(req);
    if (onDelta != null && res.statusCode == 200 &&
        res.headers['content-type']?.split(';').first == 'application/x-ndjson') {
      J? finalEvent;
      await for (final line in res.stream
          .transform(utf8.decoder)
          .transform(const LineSplitter())) {
        final event = jsonDecode(line) as J;
        if (finalEvent != null) throw const FormatException('Dữ liệu thừa.');
        if (event['proposal'] is Map) {
          finalEvent = event;
        } else if (event['tool'] is String) {
          onTool?.call(event['tool'] as String);
        } else if (event['delta'] is String) {
          onDelta(event['delta'] as String);
        } else if (event['error'] == 'context_length_exceeded' && req.url.path.endsWith('/ai/chat')) {
          throw const SessionApiError(422, 'context_length_exceeded');
        } else {
          throw const FormatException('Phản hồi AI bị gián đoạn.');
        }
      }
      if (finalEvent != null) return finalEvent;
      throw const FormatException('Phản hồi AI chưa hoàn tất.');
    }
    final response = await http.Response.fromStream(res);
    if (web && response.statusCode == 412) {
      throw const SessionApiError(412, 'Tài khoản đã thay đổi. Hãy tải lại trang.');
    }
    if (response.statusCode == 409 && onTool == null) {
      throw 'Dữ liệu đã thay đổi. Hãy đồng bộ lại trước khi lưu.';
    }
    if (response.statusCode == 429 && req.url.path.endsWith('/ai/chat')) {
      final seconds = int.tryParse(response.headers['retry-after'] ?? '');
      final retry = seconds == null || seconds < 1 || seconds > 86401
          ? null : DateTime.now().toUtc().add(Duration(hours: 7, seconds: seconds));
      if (retry == null) {
        throw SessionApiError(429, tr('AI đang tạm giới hạn. Thử lại sau nhé.',
            'AI is temporarily limited. Try again later.',
            'AI 暂时限流，请稍后再试。', 'Лимит ИИ временно исчерпан. Попробуйте позже.'));
      }
      final at = '${iso(retry)} ${retry.hour.toString().padLeft(2, '0')}:${retry.minute.toString().padLeft(2, '0')}';
      throw SessionApiError(429, tr('Thử lại AI lúc $at (giờ Việt Nam).',
          'Retry AI at $at (Vietnam time).', '请在 $at（越南时间）重试 AI。',
          'Повторите запрос к ИИ в $at (время Вьетнама).'));
    }
    if (response.statusCode >= 300) {
      if (response.statusCode == 422 && req.url.path.endsWith('/ai/chat')) {
        try {
          final problem = jsonDecode(utf8.decode(response.bodyBytes));
          if (problem is J && problem['code'] == 'context_length_exceeded') {
            throw const SessionApiError(422, 'context_length_exceeded');
          }
        } on FormatException { /* Keep generic error for invalid responses. */ }
      }
      if (const {'password', 'verify-email', 'reset-password', 'backup'}.contains(req.url.pathSegments.last) &&
          const {400, 403, 429, 503}.contains(response.statusCode)) {
        final problem = jsonDecode(utf8.decode(response.bodyBytes));
        if (problem is J && problem['error'] is String) {
          throw SessionApiError(response.statusCode, problem['error']);
        }
      }
      throw SessionApiError(
        response.statusCode,
        response.statusCode == 401
            ? 'Phiên đăng nhập hết hạn hoặc thông tin đăng nhập không đúng.'
            : 'Không thể thực hiện yêu cầu (${response.statusCode}). Kiểm tra thông tin và thử lại.',
      );
    }
    return response.bodyBytes.isEmpty
        ? {}
        : jsonDecode(utf8.decode(response.bodyBytes)) as J;
  }

  Future<J> createReminder(String title, DateTime wallTime, {bool monthly = false}) async {
    if (!canRestore || demo || userId.isEmpty) {
      throw 'Không thể lưu lời nhắc an toàn trên thiết bị này.';
    }
    final name = title.trim();
    if (name.isEmpty ||
        name.runes.length > 200 ||
        RegExp(r'[\x00-\x1f\x7f-\x9f]').hasMatch(name) ||
        wallTime.year < 1 ||
        wallTime.year > 9999) {
      throw 'Kiểm tra nội dung và thời gian lời nhắc.';
    }
    if (_reminderBusy) throw 'Đang xử lý lời nhắc. Hãy đợi.';
    _reminderBusy = true;
    final owner = userId, generation = _sessionGeneration;
    void checkSession() {
      if (!isReminderSession(generation, owner)) {
        throw 'Phiên đã thay đổi. Hãy đăng nhập lại để kiểm tra lời nhắc.';
      }
    }

    try {
      if (await pendingReminder() != null) {
        throw 'Có lời nhắc chưa xác nhận. Hãy kiểm tra trước khi tạo mới.';
      }
      checkSession();
      final key = _secureUuid();
      final time =
          '${wallTime.hour.toString().padLeft(2, '0')}:'
          '${wallTime.minute.toString().padLeft(2, '0')}';
      final payload = {
        'requestKey': key,
        if (monthly) 'monthly': true,
        'title': name,
        'dueAt': '${iso(wallTime)}T$time:00+07:00',
        'timeZone': 'Asia/Ho_Chi_Minh',
      };
      if (web) {
        _webReminder = payload;
        return await _sendReminder(owner, generation, payload);
      }
      final write = device.writeReminder(apiUrl, owner, jsonEncode(payload));
      _reminderWrites[owner] = write;
      try {
        await write;
      } finally {
        if (identical(_reminderWrites[owner], write)) {
          _reminderWrites.remove(owner);
        }
      }
      checkSession();
      return await _sendReminder(owner, generation, payload);
    } finally {
      _reminderBusy = false;
    }
  }

  Future<J> retryReminder() async {
    if (!canRestore || demo || userId.isEmpty) {
      throw 'Không thể kiểm tra lời nhắc an toàn trên thiết bị này.';
    }
    if (_reminderBusy) throw 'Đang xử lý lời nhắc. Hãy đợi.';
    _reminderBusy = true;
    final owner = userId, generation = _sessionGeneration;
    try {
      final decoded = await pendingReminder();
      if (decoded == null) throw 'Không có lời nhắc đang chờ xác nhận.';
      return await _sendReminder(owner, generation, decoded);
    } finally {
      _reminderBusy = false;
    }
  }

  Future<J?> pendingReminder() async {
    if (!canRestore || demo || userId.isEmpty) {
      throw 'Không thể kiểm tra lời nhắc an toàn trên thiết bị này.';
    }
    final owner = userId, generation = _sessionGeneration;
    if (web) return _webReminder;
    final raw = await device.readReminder(apiUrl, owner);
    if (!isReminderSession(generation, owner)) {
      throw 'Phiên đã thay đổi. Hãy đăng nhập lại để kiểm tra lời nhắc.';
    }
    if (raw == null) return null;
    final dynamic decoded;
    try {
      decoded = jsonDecode(raw);
    } catch (_) {
      throw 'Dữ liệu lời nhắc đang chờ không hợp lệ. Hãy liên hệ hỗ trợ.';
    }
    if (decoded is! J ||
        decoded.length != (decoded['monthly'] == true ? 5 : 4) ||
        decoded['requestKey'] is! String ||
        !RegExp(
          r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
        ).hasMatch(decoded['requestKey']) ||
        decoded['title'] is! String ||
        (decoded['title'] as String).trim().isEmpty ||
        decoded['dueAt'] is! String ||
        DateTime.tryParse(decoded['dueAt']) == null ||
        decoded['timeZone'] != 'Asia/Ho_Chi_Minh') {
      throw 'Dữ liệu lời nhắc đang chờ không hợp lệ. Hãy liên hệ hỗ trợ.';
    }
    return decoded;
  }

  Future<void> discardPendingReminder(String requestKey) async {
    if (_reminderBusy) throw 'Đang xử lý lời nhắc. Hãy đợi.';
    _reminderBusy = true;
    final owner = userId, generation = _sessionGeneration;
    try {
      final pending = await pendingReminder();
      if (pending == null || pending['requestKey'] != requestKey) {
        throw 'Yêu cầu chờ đã thay đổi. Hãy kiểm tra lại.';
      }
      if (!isReminderSession(generation, owner)) {
        throw 'Phiên đã thay đổi. Hãy đăng nhập lại để kiểm tra lời nhắc.';
      }
      if (web) {
        _webReminder = null;
        return;
      }
      try {
        await device.clearReminder(apiUrl, owner);
      } catch (_) {
        throw 'Không thể xóa yêu cầu chờ trên thiết bị.';
      }
    } finally {
      _reminderBusy = false;
    }
  }

  Future<J> _sendReminder(String owner, int generation, J payload) async {
    final result = await api('reminders', method: 'POST', body: payload);
    if (!isReminderSession(generation, owner)) {
      throw 'Phiên đã thay đổi. Hãy đăng nhập lại để kiểm tra lời nhắc.';
    }
    final item = result['reminder'];
    if (item is! J ||
        item['id'] is! String ||
        !RegExp(
          r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$',
        ).hasMatch(item['id']) ||
        item['monthly'] != payload['monthly'] ||
        item['title'] != payload['title'] ||
        item['timeZone'] != payload['timeZone'] ||
        item['dueAt'] is! String ||
        DateTime.tryParse(item['dueAt']) !=
            DateTime.tryParse(payload['dueAt']) ||
        item['revision'] != 1) {
      throw 'Không thể xác nhận lời nhắc đã lưu. Hãy thử kiểm tra lại.';
    }
    reminderChanged();
    if (web) {
      _webReminder = null;
      return result;
    }
    try {
      await device.clearReminder(apiUrl, owner);
    } catch (_) {
      throw 'Đã nhận phản hồi nhưng chưa xóa được yêu cầu lưu trên thiết bị. Hãy thử xác nhận lại.';
    }
    if (!isReminderSession(generation, owner)) {
      throw 'Phiên đã thay đổi. Hãy đăng nhập lại để kiểm tra lời nhắc.';
    }
    return result;
  }

  Future<void> clearDeletedReminder(String owner, int generation) async {
    if (isReminderSession(generation, owner)) {
      _sessionGeneration++;
      _webReminder = null;
      userId = '';
    }
    final write = _reminderWrites[owner];
    if (write != null) {
      try {
        await write;
      } catch (_) {
        // Deletion still has to clear a possibly partial secure-storage write.
      }
    }
    Object? cleanupError;
    if (nativeSession && owner.isNotEmpty) {
      try {
        await device.clearReminder(apiUrl, owner);
      } catch (_) {
        cleanupError = 'Không thể xóa bản nháp lời nhắc trên thiết bị.';
      }
    }
    if (supportsChatPhotos && owner.isNotEmpty) {
      try { await chatPhotos.deleteOwner(owner); } catch (error) { cleanupError ??= error; }
    }
    if (cleanupError != null) throw cleanupError;
  }

  Future<void> reconcileChatPhotoDeletes(String owner, int generation) async {
    if (!supportsChatPhotos || owner.isEmpty) return;
    final pending = await chatPhotos.pendingDeletes(owner) ?? [];
    for (final thread in pending.where((entry) => entry != 'owner' && entry != 'account')) {
      if (!isReminderSession(generation, owner)) return;
      try {
        await api('ai/chats/$thread?owner=$owner', method: 'DELETE');
        if (isReminderSession(generation, owner)) await chatPhotos.deleteThread(owner, thread);
      } on SessionApiError catch (error) {
        if (error.status == 404 && isReminderSession(generation, owner)) {
          await chatPhotos.deleteThread(owner, thread);
        }
      } catch (_) { /* Keep the marker until the outcome is known. */ }
    }
  }

  Future<void> signIn(String mail, String password, bool create, {J? social}) async {
    final previousOwner = userId;
    if (supportsChatPhotos && previousOwner.isNotEmpty) _pendingPhotoOwners.add(previousOwner);
    final generation = ++_sessionGeneration;
    _resetTokens();
    userId = '';
    data = {};
    final response = await api(
      social != null ? 'auth/social' : create ? 'auth/register' : 'auth/login',
      method: 'POST',
      body: {
        if (social != null) ...social else ...{'email': mail, 'password': password},
        if (nativeSession)
          'device':
              defaultTargetPlatform == TargetPlatform.iOS ? 'iOS' : 'Android',
      },
    );
    if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
    final nextUser = response['user'];
    final nextOwner = nextUser is Map && nextUser['id'] is String ? nextUser['id'] as String : '';
    if (supportsChatPhotos && _pendingPhotoOwners.isNotEmpty && nextOwner.isEmpty) {
      throw 'Không xác định được tài khoản đăng nhập.';
    }
    if (supportsChatPhotos) {
      for (final owner in _pendingPhotoOwners.toList()) {
        if (owner == nextOwner) continue;
        await chatPhotos.deleteOwner(owner);
        _pendingPhotoOwners.remove(owner);
        if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
      }
    }
    if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
    userId = '';
    if (nativeSession) {
      await _withSessionStorage(() async {
        if (generation == _sessionGeneration) await device.clear(apiUrl);
      });
    }
    if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
    token = web ? '' : response['token'] as String;
    try {
      if (nativeSession && response['refreshToken'] != null) {
        userId = response['user']['id'] as String;
        _renewAt = _renewTime(response);
        _refreshToken = response['refreshToken'] as String;
      }
      final user = response['user'] as J;
      if (web) userId = user['id'] ?? '';
      await reload();
      provider = social?['provider'] ?? '';
      email = user['email'] as String;
      userId = user['id'] is String ? user['id'] as String : '';
      if (supportsChatPhotos && userId.isNotEmpty) await chatPhotos.recoverOwner(userId);
      if (supportsChatPhotos) await chatPhotos.barrier();
      if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
      chatPhotos.allowOwner(userId);
      _pendingPhotoOwners.remove(userId);
      _webSignedIn = web;
      if (_refreshToken != null) {
        try {
          if (!await _saveSession(generation, false)) throw 'Phiên đã thay đổi.';
        } on PlatformException {
          if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
          // Keep this login usable even if secure storage is temporarily unavailable.
        }
      }
    } catch (_) {
      if (generation == _sessionGeneration) {
        _resetTokens();
        userId = '';
        data = {};
        _webSignedIn = false;
      }
      rethrow;
    }
  }

  // The browser owns the HttpOnly cookie. No session secret is stored in Dart or JS.
  Future<bool?> restoreSession() async {
    final generation = ++_sessionGeneration;
    _resetTokens();
    String? savedOwner, savedLease;
    userId = '';
    if (!canRestore) return false;
    try {
      if (nativeSession) {
        final saved = await _withSessionStorage(() => device.read(apiUrl));
        if (generation != _sessionGeneration) return null;
        if (saved == null || saved.isEmpty) return false;
        _savedRecord = saved;
        final dynamic record = saved.startsWith('{') ? jsonDecode(saved) : null;
        // Older records were stored only after enabling device authentication.
        final locked = record is! Map || record['locked'] != false;
        if (locked && !await device.authenticate()) {
          throw 'Chưa mở khóa. Thử lại bằng Face ID, vân tay hoặc mã khóa thiết bị.';
        }
        if (generation != _sessionGeneration) return null;
        lockEnabled = locked;
        if (saved.startsWith('{')) {
          final uuid = RegExp(r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$');
          if (record is! Map || record['token'] is! String ||
              (record['token'] as String).isEmpty || record['owner'] is! String ||
              record['lease'] is! String || !uuid.hasMatch(record['owner'] as String) ||
              !uuid.hasMatch(record['lease'] as String)) {
            throw 'Phiên lưu trên thiết bị không hợp lệ.';
          }
          token = record['token'] as String;
          savedOwner = record['owner'] as String;
          savedLease = record['lease'] as String;
          if(record['refreshToken']!=null){
            _refreshToken=record['refreshToken'] as String;
            _renewAt=DateTime.parse(record['renewAt'] as String);
          }
        } else {
          token = saved;
        }
        remembered = true;
      }
      final me = await api('me');
      if (generation != _sessionGeneration) return null;
      if (nativeSession && await _withSessionStorage(() => device.read(apiUrl)) != _savedRecord) {
        if (generation == _sessionGeneration) await sample();
        return null;
      }
      if (generation != _sessionGeneration) return null;
      final user = me['user'] as J;
      if (savedOwner != null && user['id'] != savedOwner) {
        _resetTokens();
        remembered = false;
        throw 'Tài khoản phiên lưu không khớp. Hãy đăng nhập lại.';
      }
      if (web) userId = user['id'] ?? '';
      await reload();
      if (generation != _sessionGeneration) return null;
      if (nativeSession && await _withSessionStorage(() => device.read(apiUrl)) != _savedRecord) {
        if (generation == _sessionGeneration) await sample();
        return null;
      }
      if (generation != _sessionGeneration) return null;
      if (supportsNotifications && savedOwner == null && user['id'] is String &&
          RegExp(r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$').hasMatch(user['id'] as String)) {
        final migrated = await _withSessionStorage(() async {
          if (generation != _sessionGeneration || await device.read(apiUrl) != _savedRecord) return false;
          final updated = jsonEncode({
            'token': token, 'owner': user['id'], 'lease': notificationLease,
          });
          await device.write(apiUrl, updated);
          if (generation != _sessionGeneration) return false;
          _savedRecord = updated;
          return true;
        });
        if (!migrated) {
          if (generation == _sessionGeneration) await sample();
          return null;
        }
      }
      provider = me['provider'] ?? '';
      email = user['email'] as String;
      userId = user['id'] is String ? user['id'] as String : '';
      try {
        if (supportsChatPhotos && userId.isNotEmpty) await chatPhotos.recoverOwner(userId);
        if (supportsChatPhotos) await chatPhotos.barrier();
      } catch (_) {
        if (generation == _sessionGeneration) {
          _resetTokens();
          userId = '';
          data = {};
          remembered = false;
          _webSignedIn = false;
        }
        rethrow;
      }
      if (generation != _sessionGeneration) return null;
      chatPhotos.allowOwner(userId);
      if (savedLease != null) {
        _notificationLeaseGeneration = generation;
        _notificationLease = savedLease;
      }
      _webSignedIn = web;
      return true;
    } catch (e) {
      if (generation != _sessionGeneration) return null;
      if (e is SessionApiError && e.status == 401) {
        try {
          final cleared = nativeSession
              ? await _withSessionStorage(() async {
                  if (generation != _sessionGeneration ||
                      await device.read(apiUrl) != _savedRecord) return false;
                  if (supportsNotifications && savedOwner == null) {
                    throw 'Phiên cũ đã hết hạn; không thể xác định lịch thông báo để xóa. Hãy tắt thông báo trong Cài đặt $notificationDevice trước khi đăng nhập lại.';
                  }
                  if (savedOwner != null && savedLease != null) {
                    await clearNotifications(savedOwner, lease: savedLease);
                  }
                  if (generation != _sessionGeneration) return false;
                  if (supportsChatPhotos && savedOwner != null) {
                    await chatPhotos.deleteOwner(savedOwner);
                  }
                  if (generation != _sessionGeneration) return false;
                  await device.clear(apiUrl);
                  return true;
                })
              : true;
          if (!cleared) {
            if (generation == _sessionGeneration) await sample();
            return null;
          }
        } catch (_) {
          if (generation != _sessionGeneration) return null;
          await sample();
          rethrow;
        }
        if (generation != _sessionGeneration) return null;
        await sample();
        return false;
      }
      rethrow;
    }
  }

  Future<bool> enableRememberedSession() => setDeviceLock(true);

  Future<bool> setDeviceLock(bool enabled) async {
    final generation = _sessionGeneration;
    if (!nativeSession || demo || token.isEmpty || !await device.available()) return false;
    if (generation != _sessionGeneration || !await device.authenticate()) return false;
    return _saveSession(generation, enabled);
  }

  Future<bool> _saveSession(int generation, bool locked) =>
    _withSessionStorage(() async {
      if (generation != _sessionGeneration) return false;
      if (remembered && await device.read(apiUrl) != _savedRecord) return false;
      if (generation != _sessionGeneration) return false;
      final sessionToken = token;
      final uuid = RegExp(
        r'^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$',
      );
      if (!locked && !uuid.hasMatch(userId)) return false;
      final saved =
          _refreshToken != null
              ? _record(
                sessionToken,
                _refreshToken!,
                userId,
                notificationLease,
                _renewAt!,
                locked,
              )
              : (!locked || supportsNotifications) && uuid.hasMatch(userId)
              ? jsonEncode({
                if (!locked) 'locked': false,
                'token': sessionToken,
                'owner': userId,
                'lease': notificationLease,
              })
              : sessionToken;
      await device.write(apiUrl, saved);
      if (generation != _sessionGeneration || token != sessionToken)
        return false;
      _savedRecord = saved;
      remembered = true;
      lockEnabled = locked;
      return true;
    });

  Future<void> clearDeviceSession() async {
    final generation = _sessionGeneration;
    try {
      if (nativeSession) {
        await _withSessionStorage(() async {
          if (generation == _sessionGeneration) {
            await device.clear(apiUrl);
            if (generation == _sessionGeneration) {
              _savedRecord = null;
              remembered = false;
              lockEnabled = false;
            }
          }
        });
      }
      if (generation == _sessionGeneration) remembered = false;
    } catch (_) {
      throw 'Không thể xóa phiên đăng nhập đã lưu trên thiết bị.';
    }
  }

  Future<void> reload({int minimumRevision = 0}) async {
    final generation = _sessionGeneration, before = revision;
    final r = await api('state');
    if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
    if (r['data'] is! J || r['revision'] is! int) throw const FormatException();
    if ((r['revision'] as int) < minimumRevision ||
        revision != before && (r['revision'] as int) < revision) return;
    categoryDefaults = list(r, 'defaults');
    data = r['data'];
    revision = r['revision'];
  }

  void Function(List<J>)? onSpendAlerts;

  Future<void> edit(void Function(J) change) async {
    final generation = _sessionGeneration;
    final copy = jsonDecode(jsonEncode(data)) as J;
    change(copy);
    if (!demo) {
      final r = await api(
        'state',
        method: 'PUT',
        body: {'data': copy, 'revision': revision, 'owner': userId},
      );
      if (generation != _sessionGeneration) throw 'Phiên đã thay đổi.';
      if ((r['revision'] as int) < revision) return;
      revision = r['revision'];
      if (r['spendingAlerts'] case final List alerts) {
        final rows = alerts.whereType<J>().where(
          (w) => w['label'] is String && w['amount'] is num,
        ).toList();
        if (rows.isNotEmpty) onSpendAlerts?.call(rows);
      }
    }
    data = copy;
  }

  int debtDueDay(J debt, DateTime month) {
    final history = list(debt, 'dueDayHistory');
    if (history.isEmpty) return numOf(debt['dueDay']);
    final period = iso(month).substring(0, 7);
    var day = numOf(history.first['day']);
    for (final change in history) {
      if ((change['fromMonth'] as String).compareTo(period) > 0) break;
      day = numOf(change['day']);
    }
    return day;
  }

  Map<String, J> installmentStatements(String cutoff) => {
    for (final row in items('debtReconciliations'))
      if (row['nextDueDate'] != null && (row['asOf'] as String).compareTo(cutoff) <= 0)
        row['debtId'] as String: row,
  };

  bool statementEnded(J statement, DateTime month) {
    final first = DateTime.parse(statement['nextDueDate']);
    final index = (month.year - first.year) * 12 + month.month - first.month;
    return index >= numOf(statement['totalPeriods']) - numOf(statement['paidPeriods']);
  }

  int fixedMonth(J debt, DateTime month) {
    final firstDueDate = debt['fixedPlan']['firstDueDate'];
    final start = DateTime.parse(firstDueDate ?? debt['createdAt']);
    final firstDay = min(debtDueDay(debt, start), DateTime(start.year, start.month + 1, 0).day);
    return (month.year - start.year) * 12 + month.month - start.month -
        (firstDueDate == null && start.day > firstDay ? 1 : 0);
  }

  // Imported books may already deduct principal for payments dated in the future.
  ({List<J> paid, Map<String, int> balances}) paymentsThrough(String cutoff) {
    final balances = <String, int>{
      for (final d in items('debts')) d['id']: numOf(d['balance']),
    };
    final paid = <J>[];
    for (final r in items('debtReconciliations')) {
      final id = r['debtId'];
      if (balances.containsKey(id) && r['asOf'].compareTo(cutoff) > 0) {
        balances[id] = balances[id]! + numOf(r['before']) - numOf(r['after']);
      }
    }
    for (final p in items('payments')) {
      if (p['date'].compareTo(cutoff) <= 0) {
        paid.add(p);
      } else {
        final id = p['debtId'];
        if (balances.containsKey(id)) balances[id] = balances[id]! + numOf(p['principal']);
      }
    }
    void reverseCard(J x, int amount) {
      final id = x['cardId'];
      if (balances.containsKey(id) && x['date'].compareTo(cutoff) > 0) {
        balances[id] = balances[id]! - amount;
      }
    }
    for (final t in items('transactions')) {
      if (t['cardId'] != null) reverseCard(t, spending(t));
    }
    for (final l in items('receivables')) {
      if (l['cardId'] != null) reverseCard(l, numOf(l['amount']));
    }
    return (paid: paid, balances: balances);
  }

  int phuongBase(J g) => numOf(g['contribution']) * max(1, numOf(g['shareCount']));

  ({int from, int amount}) phuongRate(J g, int round) {
    final rate = list(g, 'rates').where((r) => numOf(r['round']) <= round).lastOrNull;
    return (from: numOf(rate?['round'] ?? 1), amount: rate == null ? phuongBase(g) : numOf(rate['amount']));
  }

  Event phuongEvent(J x) {
    final label = x['kind'] == 'payout' ? 'Lĩnh' : x['kind'] == 'fee' ? 'Phí' : 'Góp';
    final group = items('phuongGroups').where((g) => g['id'] == x['groupId']).firstOrNull;
    return Event(x['date'], '$label ${group?["name"] ?? "phường"} · Kỳ ${x["round"]}',
        numOf(x['amount']) * (x['kind'] == 'payout' ? 1 : -1), true, 'phuongEntries', x);
  }

  List<Event> events(DateTime month, {DateTime? asOf}) {
    final cutoff = iso(asOf ?? today);
    final payments = paymentsThrough(cutoff);
    final out = <Event>[];
    final debts = {for (final d in items('debts')) d['id']: d};
    void add(
      J x,
      String type,
      String name,
      String day,
      int value, [
      bool done = true,
      int? interestDue,
    ]) {
      if (value != 0) out.add(Event(day, name, value, done, type, x, interestDue: interestDue));
    }

    for (final x in items('investments')) {
      if (x['date'].compareTo(cutoff) > 0 || x['operation'] == 'opening') continue;
      final amount = numOf(x['amount']);
      add(x, 'investments', investmentTitle(x), x['date'],
          ['invest', 'fee'].contains(x['operation']) ? -amount : amount);
    }
    for (final x in items('transfers')) {
      if (x['date'].compareTo(cutoff) <= 0) out.add(transferEvent(x));
    }
    for (final x in items('transactions')) {
      if (x['date'].compareTo(cutoff) > 0) continue;
      add(
        x,
        'transactions',
        transactionTitle(x),
        x['date'],
        numOf(x['amount']) * (x['type'] == 'income' ? 1 : -1),
      );
    }
    for (final x in items('cashPlans').where((e) => e['status'] == 'planned')) {
      add(
        x,
        'cashPlans',
        x['title'],
        x['dueDate'],
        numOf(x['amount']) * (x['direction'] == 'in' ? 1 : -1),
        false,
      );
    }
    for (final x in payments.paid) {
      out.add(debtPaymentEvent(debts[x['debtId']], x));
    }
    final entries = items('phuongEntries').where((e) => e['date'].compareTo(cutoff) <= 0).toList();
    for (final x in entries) {
      out.add(phuongEvent(x));
    }
    for (final x in items('receivables')) {
      if (x['origin'] != 'opening' && x['date'].compareTo(cutoff) > 0) continue;
      if (x['origin'] != 'opening') add(
        x,
        'receivables',
        (x['note'] ?? '').toString().startsWith('Chia hóa đơn · ')
            ? 'Trả hộ ${x["borrower"]}' : 'Cho ${x["borrower"]} vay',
        x['date'],
        -numOf(x['amount']),
      );
      int remaining = numOf(x['amount']);
      for (final r in list(x, 'receipts')) {
        if (r['date'].compareTo(cutoff) > 0) continue;
        out.add(loanReceiptEvent(x, r));
        remaining -= numOf(r['amount']);
      }
      if (remaining > 0 && (x['dueDate'] ?? '') != '') {
        add(
          x,
          'receivables',
          'Thu từ ${x["borrower"]}',
          x['dueDate'],
          remaining,
          false,
        );
      }
    }
    final prefix = iso(month).substring(0, 7);
    final loanStatements = installmentStatements(cutoff);

    for (final g in items(
      'phuongGroups',
    ).where((g) => g['status'] == 'active')) {
      final anchor = DateTime.parse(g['startDate']);
      final logs = entries.where((e) => e['groupId'] == g['id']);
      final dates = (g['monthlyDays'] as List? ?? []).cast<int>();
      final plans = list(g, 'payoutPlans').toList();
      if (plans.isEmpty && g['payoutRound'] != null) {
        plans.add({
          'round': g['payoutRound'],
          'shareIndex': 1,
          'expectedNet': g['payoutExpected'],
        });
      }
      plans.removeWhere(
        (p) => logs.any(
          (e) =>
              e['kind'] == 'payout' &&
              (e['shareIndex'] ?? 1) == p['shareIndex'],
        ),
      );
      for (int i = 1; i <= numOf(g['rounds']); i++) {
        final offset = i - numOf(g['anchorRound'] ?? 1);
        final step = numOf(
          g['intervalDays'] ??
              (numOf(g['intervalMonths']) > 0 ? 0 : g['cycle'] == 'daily'
                  ? 1
                  : g['cycle'] == 'weekly'
                  ? 7
                  : 0),
        );
        final index = dates.indexOf(anchor.day) + offset;
        final m = anchor.month + offset * numOf(g['intervalMonths'] ?? 1);
        final t =
            dates.isNotEmpty
                ? DateTime(
                  anchor.year,
                  anchor.month + (index / dates.length).floor(),
                  dates[index % dates.length],
                )
                : step != 0
                ? DateTime(
                  anchor.year,
                  anchor.month,
                  anchor.day + offset * step,
                )
                : DateTime(
                  anchor.year,
                  m,
                  min(anchor.day, DateTime(anchor.year, m + 1, 0).day),
                );
        if (!iso(t).startsWith(prefix)) continue;
        final rate = phuongRate(g, i);
        int amount = rate.amount;
        bool covered = false;
        for (final e in logs) {
          if (e['kind'] == 'payout' && e['round'] >= rate.from && e['round'] < i) {
            amount += numOf(e['postPayoutIncrement']);
          }
          if (e['round'] == i) {
            if (e['kind'] == 'contribution') amount -= numOf(e['amount']);
            if (e['kind'] == 'payout') {
              amount -= numOf(e['withheldContribution']);
              covered |= e['coversRound'] == true;
            }
          }
        }
        amount = max(0, amount);
        for (final p in plans) {
          if (p['round'] >= rate.from && p['round'] < i) amount += numOf(p['expectedIncrement']);
          if (p['round'] == i) {
            covered |= p['coversRound'] == true;
            amount -= numOf(p['expectedWithheld']);
            final payout = numOf(p['expectedNet']);
            out.add(Event(iso(t), 'Lĩnh ${g["name"]}', payout, false,
                'phuongGroups', g, round: i, reference: payout == 0 ? 0 : null));
          }
        }
        if (!covered && amount > 0) {
          out.add(Event(iso(t), '${g["name"]} · Kỳ $i', -amount, false,
              'phuongGroups', g, round: i));
        }
      }
    }

    for (final x in items('rollovers')) {
      final date = x['dueDate'] as String;
      if (x['status'] != 'planned' || !date.startsWith(prefix)) continue;
      final debt = debts[x['debtId']];
      if (x['kind'] == 'card' && debt != null &&
          list(debt, 'cardStatements').any((s) => s['period'] == prefix)) continue;
      out.add(Event(date, 'Đáo hạn · ${debt?["name"] ?? "Khoản nợ"}', 0, false,
          'rollovers', x, reference: numOf(x['amount'])));
    }
    for (final x in items('debts')) {
      if (x['origin'] == 'new_cash' && x['createdAt'].compareTo(cutoff) <= 0) {
        add(x, 'debts', x['name'], x['createdAt'], numOf(x['cashReceived']));
      }
      final statements = list(x, 'cardStatements');
      if (statements.isNotEmpty) {
        for (final s in statements.where((s) => s['period'] == prefix)) {
          final rollover = s['method'] == 'rollover';
          final (:minimum, :remaining) = cardStatementDue(x, s, payments.paid);
          if (rollover && minimum > 0) {
            out.add(Event(s['dueDate'], 'Đối soát tối thiểu · ${x["name"]}', 0,
                false, 'debts', x, reference: minimum));
          }
          final left = rollover
              ? cardRolloverFeeRemaining(x, s, payments.paid) : minimum;
          if (left > 0) {
            out.add(Event(s['dueDate'], '${rollover ? "Phí đáo" : "Nạp tối thiểu"}: ${x["name"]}',
                -left, false, 'debts', x, interestDue: rollover ? 0 : null,
                statementRemaining: rollover ? null : remaining));
          }
        }
        continue;
      }
      var balance = payments.balances[x['id']]!;
      if (balance <= 0) continue;
      String due(int n) => iso(
        DateTime(
          month.year,
          month.month,
          min(n, DateTime(month.year, month.month + 1, 0).day),
        ),
      );
      String periodOf(J p) => ((p['period'] ?? '') == '' ? p['date'] : p['period'])
          .toString().substring(0, 7);
      final history = payments.paid.where((p) => p['debtId'] == x['id']);
      final paid = history.where((p) => periodOf(p) == prefix).toList();
      final paidTotal = total(
        paid.map(
          (e) => numOf(e['principal']) + numOf(e['interest']) + numOf(e['fee']),
        ),
      );
      final statement = loanStatements[x['id']];
      final next = statement?['nextDueDate']?.toString().substring(0, 7);
      if (statement != null && (prefix.compareTo(next!) < 0 || statementEnded(statement, month))) continue;
      final schedule = list(x, 'installments');
      if (schedule.isNotEmpty) {
        final credit = {
          for (final key in ['principal', 'interest', 'fee'])
            key: total(paid.map((p) => numOf(p[key]))),
        };
        for (final r in schedule.where(
          (r) => r['date'].toString().startsWith(prefix),
        )) {
          final interest = max(0, numOf(r['interest']) - credit['interest']!);
          var remaining = 0;
          for (final key in credit.keys) {
            final due = numOf(r[key]);
            remaining += max(0, due - credit[key]!);
            credit[key] = max(0, credit[key]! - due);
          }
          add(x, 'debts', x['name'], r['date'], -remaining, false, interest);
        }
        continue;
      }
      final minimum = numOf(x['minimum']);
      final principalOnly = x['interestFree'] == true && x['kind'] != 'card' &&
          x['fixedPlan'] == null && minimum > 0;
      // Project only from this month forward. Past unpaid cycles stay unpaid.
      if (principalOnly && prefix.compareTo(cutoff.substring(0, 7)) > 0) {
        final credits = <String, int>{};
        for (final p in history) {
          final key = periodOf(p);
          final quoted = key == next;
          credits[key] = (credits[key] ?? 0) + numOf(p['principal']) +
              (quoted ? numOf(p['interest']) + numOf(p['fee']) : 0);
        }
        final start = DateTime.parse(cutoff);
        final target = DateTime(month.year, month.month);
        for (var m = DateTime(start.year, start.month);
            balance > 0 && m.isBefore(target);
            m = DateTime(m.year, m.month + 1)) {
          final day = min(debtDueDay(x, m), DateTime(m.year, m.month + 1, 0).day);
          final date = iso(DateTime(m.year, m.month, day));
          final key = date.substring(0, 7);
          if (date.compareTo(x['createdAt']) < 0 || next != null && key.compareTo(next) < 0) continue;
          final dueAmount = key == next ? numOf(statement!['nextAmount']) : minimum;
          balance -= max(0, dueAmount - (credits[key] ?? 0));
        }
        if (balance <= 0) continue;
      }
      final int remaining;
      if (next == prefix) {
        remaining = numOf(statement!['nextAmount']) - paidTotal;
      } else if (x['fixedPlan'] case final J plan) {
        final index = fixedMonth(x, month);
        final months = numOf(plan['months']);
        if (index < 0 || index >= months) continue;
        remaining = (index == months - 1 ? numOf(plan['lastPayment']) : minimum) - paidTotal;
      } else if (x['repaymentType'] == 'interest_only') {
        remaining = minimum - total(paid.map((p) => numOf(p['interest'])));
      } else {
        final principal = total(paid.map((p) => numOf(p['principal'])));
        remaining = min(minimum, balance + principal) -
            (principalOnly ? principal : paidTotal);
      }
      final date = due(debtDueDay(x, month));
      if (remaining > 0 && date.compareTo(x['createdAt']) >= 0) {
        final expected = numOf(x['interestExpected']);
        final interest = x['interestFree'] == true ? 0
            : x['repaymentType'] == 'interest_only' && next != prefix && x['fixedPlan'] == null ? remaining
            : expected > 0 ? max(0, expected - total(paid.map((p) => numOf(p['interest'])))) : null;
        add(x, 'debts', x['name'], date, -remaining, false, interest);
      }
      if (remaining <= 0 && x['interestDueDay'] != null &&
          due(x['interestDueDay']).compareTo(x['createdAt']) >= 0) {
        final interest =
            numOf(x['interestExpected']) -
            total(paid.map((p) => numOf(p['interest'])));
        if (interest > 0) {
          add(
            x,
            'debts',
            'Lãi ${x["name"]}',
            due(x['interestDueDay']),
            -interest,
            false,
            interest,
          );
        }
      }
    }
    out.sort((a, b) => a.day.compareTo(b.day));
    return out;
  }

  Future<SharedPreferences?> checkInPreferences() async {
    try {
      return await SharedPreferences.getInstance();
    } on MissingPluginException {
      return null;
    }
  }

  Future<({int limit, String? reason})?> dailyCheckIn(DateTime now) async {
    if (data['cashOpening'] == null) return null;
    final owner = userId, generation = sessionGeneration, rev = revision;
    try {
      final response = await api('state?view=daily-check-in&owner=${Uri.encodeQueryComponent(owner)}');
      final limit = response['limit'];
      if (isReminderSession(generation, owner) && revision == rev && response['revision'] == rev &&
          response['date'] == iso(now) && limit is int && limit >= 0) {
        final reason = response['reason'];
        return (limit: limit, reason: limit == 0 && reason is String ? reason : null);
      }
    } catch (_) {
      // Keep the local spending recap without promising any allowance.
    }
    return null;
  }

  Future<String?> weekCheckIn(DateTime now) async {
    if (data['cashOpening'] == null) return null;
    final owner = userId, generation = sessionGeneration, rev = revision;
    try {
      final response = await api('state?view=week-check-in&owner=${Uri.encodeQueryComponent(owner)}');
      final prompt = response['prompt'];
      if (isReminderSession(generation, owner) && revision == rev && response['revision'] == rev &&
          response['date'] == iso(now) && prompt is String && prompt.isNotEmpty) return prompt;
    } catch (_) {
      // Offline: keep the local check-in.
    }
    return null;
  }

  Future<J?> savingsCheckIn(DateTime now) async {
    final today = iso(now);
    final week = iso(now.add(const Duration(days: 7)));
    final yesterday = iso(now.subtract(const Duration(days: 1)));
    if (!items('savingsGoals').any((g) {
      final due = g['dueDate'];
      return due is String && due.isNotEmpty && due.compareTo(week) <= 0 &&
          (due.compareTo(yesterday) >= 0 || now.weekday == DateTime.sunday) &&
          numOf(g['saved']) < numOf(g['target']);
    })) return null;
    final owner = userId, generation = sessionGeneration, rev = revision;
    try {
      final response = await api('state?view=savings-check-in&owner=${Uri.encodeQueryComponent(owner)}');
      final n = response['notice'];
      if (isReminderSession(generation, owner) && revision == rev && response['revision'] == rev &&
          n is J && n['date'] == today && n['type'] == 'savings' &&
          n['title'] is String && n['status'] is String && n['detail'] is String) return n;
    } catch (_) {
      // Offline: keep the regular local check-in.
    }
    return null;
  }

  List<Event> debtWindow(DateTime now, {int days = 3, int lookback = 7}) {
    final begin = DateTime.utc(now.year, now.month, now.day - lookback);
    final end = DateTime.utc(now.year, now.month, now.day + days);
    final start = iso(begin), last = iso(end);
    return [
      for (final month in [if (begin.month != now.month) begin, now, if (end.month != now.month) end])
        for (final e in events(month, asOf: now))
          if (!e.done && e.value < 0 &&
              e.day.startsWith(iso(month).substring(0, 7)) &&
              e.day.compareTo(start) >= 0 && e.day.compareTo(last) <= 0) e,
    ]..sort((a, b) {
      final date = a.day.compareTo(b.day);
      return date != 0 ? date : a.value.compareTo(b.value);
    });
  }

  /// Bills to ask about: 28 days back so an old one is never silently dropped.
  List<Event> dueWindow(DateTime now, {int days = 3}) => debtWindow(now, days: days, lookback: 28);

  String _dueKey(Event e) => '${e.kind}:${e.raw["id"] ?? ""}:${e.day}:${e.name}';

  Map<String, dynamic> _dueLater(SharedPreferences prefs) {
    try {
      return jsonDecode(prefs.getString('cu.checkIn.$userId.later') ?? '{}') as J;
    } catch (_) {
      return {};
    }
  }

  List<String> _dueAsked(DateTime now, SharedPreferences prefs) {
    final asked = prefs.getStringList('cu.checkIn.$userId.asked') ?? const [];
    return asked.firstOrNull == iso(now) ? asked : [iso(now)];
  }

  /// Today's bills first, then the oldest overdue one, then what is coming up.
  /// An unanswered question returns in the evening; "chưa" waits for its date.
  /// [again] repeats one already asked today, for someone who tapped its notification.
  Event? nextDue(List<Event> dues, DateTime now, SharedPreferences prefs, {bool again = false}) {
    final today = iso(now), later = _dueLater(prefs), asked = _dueAsked(now, prefs);
    final open = dues.where((e) {
      final key = _dueKey(e);
      return '${later[key] ?? ''}'.compareTo(today) <= 0 &&
          (again || !asked.contains(key) || now.hour >= 18 && e.day.compareTo(today) <= 0 && !asked.contains('$key:2'));
    }).toList();
    return debtFocus(open, today);
  }

  Future<void> markDueAsked(Event e, DateTime now, SharedPreferences prefs) async {
    final asked = _dueAsked(now, prefs), key = _dueKey(e);
    await prefs.setStringList('cu.checkIn.$userId.asked',
        [...asked, if (!asked.contains(key)) key, if (now.hour >= 18) '$key:2']);
  }

  Future<void> askDueLater(Event e, String until) async {
    final prefs = await checkInPreferences();
    if (prefs == null) return;
    final cutoff = iso(today.subtract(const Duration(days: 30)));
    final later = _dueLater(prefs)..removeWhere((_, day) => '$day'.compareTo(cutoff) < 0);
    later[_dueKey(e)] = until;
    await prefs.setString('cu.checkIn.$userId.later', jsonEncode(later));
  }

  /// Reads like a message from Cú. No amounts: this can appear on the lock screen.
  String? dueNotice(DateTime day, SharedPreferences prefs, List<Event> dues, {bool evening = false}) {
    final date = iso(day), next = iso(day.add(const Duration(days: 1))), later = _dueLater(prefs);
    final open = dues.where((e) => e.day.compareTo(next) <= 0 &&
        '${later[_dueKey(e)] ?? ''}'.compareTo(date) <= 0).toList();
    final first = debtFocus(open, date);
    if (first == null) return null;
    var name = first.name.replaceFirst(estimatedSuffix, '');
    if (name.runes.length > 60) name = '${String.fromCharCodes(name.runes.take(59))}…';
    final more = open.length > 1 ? ' Còn ${open.length - 1} khoản nữa cần xem.' : '';
    if (first.day == next) return 'Ngày mai đến hạn $name. Bạn chuẩn bị tiền chưa?$more';
    if (first.day == date && !evening) return 'Hôm nay đến hạn $name. Bạn trả chưa?$more';
    return 'Bạn đã trả $name chưa?$more';
  }

  /// True once after the person taps one of Cú's notifications.
  Future<bool> notificationOpened() async {
    try {
      return await _notifications.invokeMethod<dynamic>('opened',
          {'owner': userId, 'session': notificationLease}) == true;
    } catch (_) {
      return false; // Older builds cannot tell.
    }
  }

  Event? debtFocus(List<Event> debts, String today) =>
      debts.where((e) => e.day == today).firstOrNull ?? debts.firstOrNull;

  String debtPrompt(Event e, DateTime now) {
    // Chat matches the scheduled group name; the round suffix is display-only.
    final name = e.kind == 'phuongGroups' ? e.raw['name'] : e.name;
    final days = DateTime.parse('${e.day}T00:00:00Z')
        .difference(DateTime.utc(now.year, now.month, now.day)).inDays;
    final verb = e.estimated ? 'dự kiến trả' : 'đến hạn';
    if (days < 0) {
      return 'Theo lịch, $name $verb ngày ${e.day.substring(8)}/${e.day.substring(5, 7)}/${e.day.substring(0, 4)} · ${money(-e.value)}. Bạn đã thanh toán khoản này chưa?';
    }
    final when = days == 0 ? 'hôm nay' : days == 1 ? 'ngày mai' : 'sau $days ngày';
    return 'Theo lịch, $name $verb $when · ${money(-e.value)}. Bạn đã thanh toán khoản này chưa?';
  }

  // Paying the minimum satisfies the deadline, but may still incur interest.
  // Never add this optional payment to events or mandatory cash requirements.
  Iterable<({String day, String name, int remaining})> statementRisks(DateTime now, {int days = 3}) sync* {
    final start = iso(now), end = iso(DateTime.utc(now.year, now.month, now.day + days));
    final paid = paymentsThrough(start).paid;
    for (final debt in items('debts')) {
      for (final statement in list(debt, 'cardStatements')) {
        final day = statement['dueDate'] as String;
        if (statement['method'] != 'minimum' || day.compareTo(start) < 0 || day.compareTo(end) > 0) continue;
        final (:minimum, :remaining) = cardStatementDue(debt, statement, paid);
        if (minimum == 0 && remaining > 0) {
          yield (day: day, name: debt['name'] as String, remaining: remaining);
        }
      }
    }
  }

  // Stable across launches without saving the text of a financial reminder.
  String noticeId(String prompt) => prompt.codeUnits.fold<int>(
      0, (hash, unit) => (hash * 31 + unit) & 0x7fffffff).toString();

  String? checkIn(DateTime now, {bool skipDebts = false, int? trial, int? dailyLimit, String? dailyReason, String? shownBudget}) {
    if (now.hour < 8 || now.hour >= 22) return null;
    final date = iso(now);
    if (!skipDebts) {
      final debt = debtFocus(debtWindow(now), date);
      if (debt != null) return debtPrompt(debt, now);
    }
    if (now.hour < 12) {
      final risks = statementRisks(now).toList()..sort((a, b) => a.day.compareTo(b.day));
      if (risks.isNotEmpty) {
        final risk = risks.first;
        final when = risk.day == date ? 'hôm nay' : 'ngày ${risk.day.substring(8)}/${risk.day.substring(5, 7)}';
        return 'Trong 7 ngày tới, sao kê ${risk.name} đến hạn $when. Bạn đã trả đủ tối thiểu. Phần còn lại ${money(risk.remaining)} có thể phát sinh lãi. Bạn muốn xem có thể trả thêm bao nhiêu không?';
      }
    }
    if (now.hour < 12 && data['cashOpening'] == null) {
      return 'Bạn đang có tổng cộng bao nhiêu tiền trong ví và tài khoản? Mình sẽ dùng số dư này để tính số tiền có thể chi.';
    }
    final expenses = events(now, asOf: now).where((e) => e.spent != 0 &&
        e.day.startsWith(date.substring(0, 7)) && e.day.compareTo(date) <= 0);
    final todayItems = expenses.where((e) => e.day == date).map((e) => e.spent).toList();
    final spent = total(todayItems);
    final refunds = -total(todayItems.where((n) => n < 0));
    if (now.hour < 18) {
      // One afternoon slot, after savings reminders. Mirror the server's net pace.
      final lastDay = DateTime.utc(now.year, now.month + 1, 0).day;
      final forecast = now.hour >= 12 && now.day >= 7 && now.day < lastDay;
      final budgets = items('budgets');
      final daily = <String, Map<String, int>>{};
      Iterable<String> keys(List<String> path) sync* {
        for (var i = 0; i < path.length; i++) {
          yield path[i];
          if (i > 0) yield path.take(i + 1).join(' > ');
        }
      }
      for (final e in expenses) {
        if (budgets.isEmpty) break;
        if (e.spendingCategory == null) continue;
        final path = spendingPath(e.spendingCategory!);
        for (final key in keys(path)) {
          final days = daily[key] ??= {};
          days[e.day] = (days[e.day] ?? 0) + e.spent;
        }
      }
      String budgetKey(String label) {
        final path = spendingPath(label);
        return label.contains('>') ? path.join(' > ') : path.last;
      }
      final room = <String, int>{};
      for (final budget in budgets) {
        final key = budgetKey(budget['category']);
        final left = numOf(budget['limit']) - total(daily[key]?.values ?? const <int>[]);
        room[key] = min(room[key] ?? left, left);
      }
      String? warning;
      var repeated = false;
      var priority = (0, 0);
      for (final budget in budgets) {
        final limit = numOf(budget['limit']);
        final label = budget['category'] as String;
        final days = daily[budgetKey(label)];
        if (limit <= 0 || days == null) continue;
        final used = total(days.values);
        final remaining = limit - used;
        final excess = forecast && days.values.where((n) => n > 0).length >= 3
            ? (used * lastDay / now.day).round() - limit : 0;
        final rank = remaining <= 0 ? 3 : excess > 0 ? 2 : used >= limit * .8 ? 1 : 0;
        final impact = remaining <= 0 ? -remaining : excess;
        if (rank == 0 || rank < priority.$1 || rank == priority.$1 && impact <= priority.$2) continue;
        final String candidate;
        if (remaining < 0) {
          candidate = '$label đã vượt ngân sách tháng ${money(-remaining)}. Bạn muốn xem các khoản lớn nhất không?';
        } else if (remaining > 0 && excess > 0) {
          var shared = remaining;
          for (final key in keys(spendingPath(label))) {
            shared = min(shared, room[key] ?? shared);
          }
          if (shared <= 0) continue;
          candidate = '$label còn ${money(shared)} trong ngân sách. Nếu giữ nhịp chi này, cuối tháng có thể vượt ${money(excess)}. Bạn muốn Cú gợi ý cách cân đối không?';
        } else {
          candidate = 'Tháng này, $label đã dùng ${money(used)} trên ${money(limit)}. Bạn muốn xem các khoản lớn nhất không?';
        }
        if (shownBudget != null && noticeId(candidate) == shownBudget) {
          repeated = true;
          continue;
        }
        priority = (rank, impact);
        warning = candidate;
      }
      if (warning != null || repeated && trial == null) return warning;
      if (now.hour < 12) return 'Hôm nay bạn muốn dành tối đa bao nhiêu cho chi tiêu?';
      if (trial == null && todayItems.isNotEmpty) return null;
    }
    if (todayItems.isEmpty && trial == null) {
      return now.hour < 18
          ? 'Từ sáng đến giờ bạn có khoản ăn uống hoặc đi lại nào chưa ghi không?'
          : 'Hôm nay sổ chưa có khoản chi. Có khoản nào bạn muốn ghi trước khi kết ngày không?';
    }
    final summary = refunds == 0
        ? 'Hôm nay mình đã ghi ${money(spent)} tiền chi.'
        : 'Hôm nay đã chi ${money(spent + refunds)}, nhận hoàn ${money(refunds)}.';
    if (trial == null) return '$summary Còn khoản nào chưa vào sổ không?';
    final left = trial - (spent > 0 ? spent : 0);
    if (left > 0 && dailyLimit == null && data['cashOpening'] != null) {
      return '$summary Bạn chưa chạm mức tự chọn, nhưng Cú chưa xác định được ngân sách còn lại. Còn khoản nào chưa vào sổ không?';
    }
    if (left > 0 && dailyLimit != null) {
      final advice = dailyLimit == 0 ? [if (dailyReason != null) dailyReason, 'Nên hoãn chi chưa cần thiết.'].join(' ')
          : 'Tạm tính theo sổ, chưa trừ hóa đơn chưa ghi: còn ${money(left < dailyLimit ? left : dailyLimit)}.';
      return '$summary $advice Còn khoản nào chưa vào sổ không?';
    }
    final status = left < 0 ? 'đã vượt ${money(-left)}'
        : left == 0 ? 'đã chạm mức này' : 'còn ${money(left)} theo mức tự chọn, chưa xét ngân sách tháng';
    return '$summary So với mức tính thử ${money(trial)} hôm nay, bạn $status. Còn khoản nào chưa vào sổ không?';
  }

  Map<String, int?> walletBalances(DateTime date, List<Event> events) {
    final end = iso(date);
    final names = <String, String>{};
    final starts = <String, String>{};
    final balances = <String, int?>{};
    final preferred = data['preferences']?['defaultWallet'] as String?;
    if (preferred != null && preferred.isNotEmpty) {
      names[preferred.toLowerCase()] = preferred;
      balances[preferred] = null;
    }
    for (final w in items('walletOpenings')) {
      if (end.compareTo(w['date']) < 0) continue;
      final name = w['name'] as String;
      balances.remove(names[name.toLowerCase()]);
      names[name.toLowerCase()] = name;
      starts[name] = w['date'];
      balances[name] = numOf(w['amount']);
    }
    void post(String? wallet, String day, int amount) {
      if (wallet == null || wallet.isEmpty) return;
      final name = names.putIfAbsent(wallet.toLowerCase(), () => wallet);
      final start = starts[name];
      if (start == null) {
        balances[name] = null;
      } else if (day.compareTo(start) >= 0) {
        balances[name] = balances[name]! + amount;
      }
    }
    for (final e in events) {
      if (!e.done || e.day.compareTo(end) > 0) continue;
      if (e.transfer) {
        post(e.raw['from'], e.day, e.value - e.displayAmount);
        post(e.raw['to'], e.day, e.displayAmount);
      } else {
        post(e.raw['wallet'], e.day, e.cashValue);
      }
    }
    return balances;
  }

  int? cash(DateTime date, List<Event> events, {bool forecast = false}) {
    final opening = data['cashOpening'];
    final end = iso(date);
    if (opening == null || end.compareTo(opening['date']) < 0) {
      return null;
    }
    final start = opening['date'] as String;
    final month = start.substring(0, 7);
    final asOf = iso(today);
    return numOf(opening['amount']) +
        total(
          events
              .where(
                (x) =>
                    (forecast || x.done) &&
                    (x.done || x.value <= 0 || x.day.compareTo(asOf) >= 0) &&
                    (x.day.compareTo(start) >= 0 ||
                        (!x.done && x.value < 0 && (x.kind == 'cashPlans' || x.day.startsWith(month)))) &&
                    x.day.compareTo(end) <= 0,
              )
              .map((x) => x.cashValue),
        );
  }
}

const sampleData = <List<Object>>[
  [1, 12000, 'Lương'],
  [1, -180, 'Ăn uống'],
  [2, -4500, 'Tiền nhà'],
  [3, -90, 'Ăn sáng'],
  [4, 2000, 'Thu nợ'],
  [5, -500, 'Phường'],
  [6, -320, 'Đi chợ'],
  [7, -950, 'Điện nước'],
  [8, -120, 'Ăn uống'],
  [9, 3500, 'Dự án'],
  [10, -500, 'Phường'],
  [11, -180, 'Xăng xe'],
  [12, 3000, 'Tú trả nợ'],
  [12, -2500, 'Đáo thẻ'],
  [12, -500, 'Phường'],
  [12, -85, 'Ăn trưa'],
  [13, -260, 'Internet'],
  [15, 8000, 'Dự án'],
  [15, -500, 'Phường'],
  [16, -1200, 'Lãi vay'],
  [18, -650, 'Bảo hiểm'],
  [19, 1500, 'Thu nợ'],
  [20, -500, 'Phường'],
  [21, -3200, 'Đáo thẻ'],
  [23, -350, 'Điện'],
  [25, 12000, 'Lương'],
  [25, -500, 'Phường'],
  [27, -900, 'Trả góp'],
  [28, -250, 'Nước'],
  [30, -500, 'Phường'],
  [31, -4000, 'Trả nợ'],
];

/// Same rule as the server's debt_plan.go: a hand-entered calendar entry for
/// this repayment closes only when lender, month and amount match exactly one.
void closeDebtPlan(J data, J debt, J payment) {
  String words(Object? raw) => ' ${_plain('${raw ?? ''}').split(RegExp(r'[^a-z0-9]+')).where((w) => w.isNotEmpty).join(' ')} ';
  List<String> names(J d) => [
    for (final raw in [d['lender'], '${d['name'] ?? ''}'.split(' – ').first])
      if (words(raw).length > 4) words(raw),
  ];
  bool named(J plan, J d) => names(d).any(words(plan['title']).contains);
  bool described(J plan, J d) {
    final detail = words('${d['name'] ?? ''}'.split(' – ').skip(1).join(' – ').split('(').first);
    return detail.length > 4 && words(plan['title']).contains(detail);
  }
  final paid = numOf(payment['principal']) + numOf(payment['interest']) + numOf(payment['fee']);
  final month = '${payment['period'] ?? payment['date']}'.substring(0, 7);
  final found = list(data, 'cashPlans').where((p) => p['status'] == 'planned' && p['direction'] == 'out' &&
      '${p['dueDate']}'.startsWith(month) && (numOf(p['amount']) - paid).abs() <= numOf(p['amount']) * .05 &&
      named(p, debt) && !words(p['title']).contains(' phuong ')).toList();
  if (found.length != 1 || list(data, 'debts').any((d) =>
      d['id'] != debt['id'] && numOf(d['balance']) > 0 && named(found.single, d) &&
      (!described(found.single, debt) || described(found.single, d)))) return;
  found.single.addAll({'status': 'completed', 'completedAt': payment['date'], 'linkedTransactionId': payment['id']});
}

String _plain(String text) {
  const marks = {
    'a': 'àáạảãâầấậẩẫăằắặẳẵ', 'e': 'èéẹẻẽêềếệểễ', 'i': 'ìíịỉĩ',
    'o': 'òóọỏõôồốộổỗơờớợởỡ', 'u': 'ùúụủũưừứựửữ', 'y': 'ỳýỵỷỹ', 'd': 'đ',
  };
  var out = text.toLowerCase();
  marks.forEach((base, all) => out = out.replaceAll(RegExp('[$all]'), base));
  return out;
}
