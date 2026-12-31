part of 'main.dart';

const _photos = MethodChannel('cloud.financialsteward.app/receipts');
const _vault = FlutterSecureStorage(
  iOptions: IOSOptions(
    accessibility: KeychainAccessibility.unlocked_this_device,
  ),
);

String _unaccented(String text) {
  var s = text.toLowerCase();
  for (final group in [
    'aàáảãạăằắẳẵặâầấẩẫậ',
    'eèéẻẽẹêềếểễệ',
    'iìíỉĩị',
    'oòóỏõọôồốổỗộơờớởỡợ',
    'uùúủũụưừứửữự',
    'yỳýỷỹỵ',
    'dđ',
  ]) {
    s = s.replaceAll(RegExp('[${group.substring(1)}]'), group[0]);
  }
  return s;
}

J? transferDraft(
  String text,
  DateTime today, {
  bool useFallbackDate = true,
  String? asset,
}) {
  if (hasCents) return null;
  final folded = _unaccented(text);
  final s = folded.replaceAll(RegExp(r'\s+'), ' ');
  final standard = RegExp(
    r'(chuyen (khoan|tien)|thanh toan|giao dich|nhan tien) thanh cong|transfer successful',
  ).hasMatch(s);
  final receipt = RegExp(
    r'chuyen (tien|khoan)|thanh toan|ma gd|giao dich|so tham chieu|nguoi nhan|payment|transfer|transaction',
  ).hasMatch(s);
  if ((!standard && !(receipt && RegExp(
        r'thanh cong|da thanh toan|hoan tat|successful|completed|success\b',
      ).hasMatch(s))) ||
      _unconfirmedNotice(folded)) {
    return null;
  }
  // A VND balance next to a foreign payment is not a settlement amount.
  if (_foreignNotice.hasMatch(s)) return null;
  // Keep OCR line boundaries so a date or account above the amount is
  // not mistaken for another thousands group.
  final moneyText = folded.replaceAll(RegExp(r'[ \t\r]*\n\s*'), '\n').replaceAll(RegExp(r'[^\S\n]+'), ' ');
  if (RegExp(r'\d([.,])\d{3}\1\d{2}\s*(?:vnd|₫|d\b|dong\b)|\bvnd\s*:?\s*\d[\d., ]*([.,])\d{3}\2\d{2}\b').hasMatch(moneyText)) {
    return null;
  }
  // Nonstandard currency layouts are drafts only.
  final normalized = moneyText.replaceAll(RegExp(r'(?<=\d)[.,]00(?=\s*(?:vnd|₫|d\b|dong\b))'), '').replaceAllMapped(
    RegExp(r'(?<![0-9] )\b(vnd)\s*[:]?\s*(\d{1,3}(?:[., ]\d{3})+|\d{1,12})(?:[.,]00)?(?!\d|[.,]\d)'),
    (m) => '${m[2]} vnd',
  ).replaceAll(RegExp(r'\bdong\b'), 'vnd');
  final amounts = RegExp(
    r'(?:^|[\s:+-])(\d{1,3}(?:[., ]\d{3})+|\d{1,12})\s*(?:vnd|₫|d)(?![a-z])',
  ).allMatches(normalized);
  final labelled = RegExp(
    r'(?:so tien(?: giao dich| chuyen(?: khoan)?| thanh toan| nhan)?|transaction amount|amount)\s*[:\-]?\s*$',
  );
  final other = RegExp(
    r'(?:so du|phi|han muc|so tai khoan|stk|balance|fee|limit|account)(?: [a-z]+){0,4}\s*[:\-]?\s*$',
  );
  final primary = <RegExpMatch>[], unknown = <RegExpMatch>[];
  var start = 0;
  for (final match in amounts) {
    final prefix = normalized.substring(start, match.start).trim();
    start = match.end;
    if (match[0]!.startsWith(' ') && RegExp(r'\d$').hasMatch(prefix))
      return null;
    final context = prefix.replaceAll(RegExp(r'\s+'), ' ');
    final explicit = labelled.hasMatch(context);
    if (other.hasMatch(context) && !(explicit && prefix.contains('\nso tien')))
      continue;
    (explicit ? primary : unknown).add(match);
  }
  final candidates = primary.isEmpty ? unknown : primary;
  if (candidates.length != 1) return null;
  final m = candidates.single;
  if (RegExp(r'[., ]').allMatches(m[1]!).map((v) => v[0]).toSet().length > 1)
    return null;
  final amount = int.tryParse(m[1]!.replaceAll(RegExp(r'\D'), ''));
  if (amount == null || amount < 1 || amount > 999999999999) return null;
  var date = today;
  final dates = RegExp(
    r'(?<!\d)(?:(\d{1,2})[./-](\d{1,2})[./-](20\d\d)|(20\d\d)[./-](\d{1,2})[./-](\d{1,2}))(?!\d)',
  ).allMatches(s);
  DateTime? printed;
  for (final d in dates) {
    final day = int.parse(d[1] ?? d[6]!);
    final month = int.parse(d[2] ?? d[5]!);
    date = DateTime(int.parse(d[3] ?? d[4]!), month, day);
    if (date.isAfter(today) ||
        date.month != month ||
        date.day != day ||
        printed != null && printed != date) {
      return null;
    }
    printed = date;
  }
  final ref =
      RegExp(
        r'(?:ma giao dich|ma gd|(?:ma|so) tham chieu|transaction id|reference(?: number| no[.]?)?)\s*:?\s*([a-z0-9][a-z0-9./_-]{5,99})(?![a-z0-9./_-])',
      ).firstMatch(s)?[1];
  return {
    'key': [iso(date), amount, ref ?? asset ?? s.hashCode].join(':'),
    'amount': amount,
    if (printed != null || useFallbackDate) 'date': iso(date),
    if (standard &&
        normalized == moneyText &&
        ref != null &&
        printed != null &&
        amounts.length == 1 &&
        RegExp(
          r'(chuyen (tien|khoan)|thanh toan|transfer) (thanh cong|successful)',
        ).hasMatch(s) &&
        !_unsafeNotice.hasMatch(s) &&
        !RegExp(
          r'[+＋]\s*\d|nhan tien|so tien nhan|so du|tien vao|bao co|ghi co|tien vay|dao han|tat toan|hoan tra|refund|credited|incoming|received|repayment|internal transfer',
        ).hasMatch(s))
      'outgoing': true,
  };
}

const transferBubble = 'Bạn · [Ảnh] Ảnh chuyển khoản';
const scanPrompt = '[Ảnh] Đối chiếu nhóm ảnh chuyển khoản với sổ.';

// Only explicitly labelled destination accounts qualify; never match a suffix.
String? recipientKey(String text, String secret) {
  final folded = _unaccented(text);
  final numbers = RegExp(
    r'^[ \t]*(?:(?:so tai khoan|stk|tai khoan) (?:nguoi nhan|thu huong|nhan|dich|den)|(?:recipient|beneficiary) account(?: number)?|chuyen den|nguoi nhan)\s*[:#-]?\s*([0-9][0-9 .-]{5,30})[ \t]*$',
    multiLine: true,
  ).allMatches(folded).map((m) => m[1]!.replaceAll(RegExp(r'\D'), '')).toSet();
  if (numbers.length != 1 || !RegExp(r'^\d{6,20}$').hasMatch(numbers.single)) return null;
  final bank = RegExp(r'^(?:ngan hang (?:nhan|thu huong)|recipient bank)\s*:?\s*([a-z0-9 ]+)$', multiLine: true).firstMatch(folded)?[1]?.trim();
  return Hmac(sha256, utf8.encode(secret)).convert(utf8.encode('${bank ?? ""}:${numbers.single}')).toString();
}

final _thumbnails = <String, Future<Uint8List?>>{};

extension Receipts on Home {
  // One native read per photo, however often the chat rebuilds.
  Future<Uint8List?> thumbnail(String asset) {
    final key = '${b.userId}/$asset';
    if (_thumbnails[key] case final cached?) return cached;
    if (_thumbnails.length >= 120) _thumbnails.remove(_thumbnails.keys.first);
    final load = _photos.invokeMethod<Uint8List>('thumbnail', photoArgs(asset)).then<Uint8List?>((data) {
      if (data == null) _thumbnails.remove(key);
      return data;
    }, onError: (Object _) { _thumbnails.remove(key); return null; });
    return _thumbnails[key] = load;
  }

  // The transfer screenshot stays in the thread on this device, even after the
  // original is cleaned up from the photo library.
  Future<void> keepTransferPhoto(String asset, int? bubble, String owner, Object? thread, Object? message, {Uint8List? shown}) async {
    final generation = b.sessionGeneration;
    final epoch = aiEpoch;
    final line = bubble != null && bubble < chat.length ? chat[bubble] : null;
    final image = shown ?? await receiptImage(asset);
    if (image == null || !mounted || !b.isReminderSession(generation, owner)) return;
    if (epoch == aiEpoch && line != null && bubble! < chat.length && chat[bubble] == line) {
      update(() => sentPhotos[bubble] = [image]);
    }
    if (!b.supportsChatPhotos || thread is! String || message is! String) return;
    try {
      await b.chatPhotos.save(owner, thread, message, [image], current: () => b.isReminderSession(generation, owner));
    } catch (_) { /* The transaction is saved; only this device's copy is missing. */ }
  }

  String receiptKey(String owner) => 'receipts.${b.apiUrl}.$owner';
  Object? photoArgs([Object? value]) => b.androidPhotos
      ? {'tree': receipts['tree'], 'value': value}
      : value;
  List get pendingPhotos => receipts['pending'] ?? [];
  Future<void> saveQueue(J state, {bool quiet = false}) async {
    final owner = b.userId, generation = b.sessionGeneration;
    await _vault.write(key: receiptKey(owner), value: jsonEncode(state));
    if (!b.isReminderSession(generation, owner)) return;
    // Scan progress alone must not rebuild the whole app after every batch.
    quiet ? receipts = state : update(() => receipts = state);
  }

  bool get visionEnabled => receipts['visionProvider'] is String;
  // Older versions renumbered the remaining photos after each save.
  String? get scanQuestion => (receipts['scanQuestion'] as String?)
      ?.replaceAll(RegExp(r'\n?STT còn lại \(mới=gốc\): [0-9, =]+\.'), '').trim();
  bool get scanPaused => receipts['paused'] == true ||
      (receipts['scanThread'] is String &&
          (receipts['scanThread'] as String).isNotEmpty &&
          receipts['scanThread'] != conversationId);

  Future<void> stopVision() => saveQueue({...receipts, 'visionProvider':null, 'scanIds':null, 'scanOrigin':null,
    'scanThread':null, 'scanMessage':null, 'scanQuestion':null, 'pending':pendingPhotos.where((e) => e['vision'] != true).toList()});

  List<J> get scanGroup {
    final ids = receipts['scanIds'] as List?;
    final items = pendingPhotos.whereType<J>().where((e) => !visionEnabled || e['asset'] is String).toList();
    if (ids == null) {
      if (visionEnabled) {
        final ready = items.where((e) => e['reading'] != null && e['reading']['status'] != 'skip');
        // Photos Cú has not looked at yet go first, so old questions cannot crowd them out.
        if (ready.isNotEmpty) {
          return [...ready.where((e) => e['waited'] != true), ...ready.where((e) => e['waited'] == true)].take(8).toList();
        }
      }
      return items.take(8).toList();
    }
    final byId = {for (final item in items) item['id']:item};
    return [for (final id in ids) if (byId[id] case final item?) item];
  }

  // Arrived after Cú's last question. They must not wait for that answer.
  List<J> get _freshPhotos {
    final ids = receipts['scanIds'];
    if (ids is! List) return const [];
    return pendingPhotos.whereType<J>().where((e) => e['waited'] != true && !ids.contains(e['id']) &&
        e['asset'] is String && e['reading']?['status'] != 'skip').toList();
  }

  Future<Uint8List?> receiptImage(String asset) async {
    try {
      return await _photos.invokeMethod<Uint8List>('receiptImage',photoArgs(asset));
    } on MissingPluginException {
      // ponytail: builds 34 and 35 only expose previews; full resolution requires native 36.
      return thumbnail(asset);
    } on PlatformException {
      return null;
    }
  }

  bool _visionAllowed(SharedPreferences prefs) =>
      mounted && active && !hasCents && !b.demo && b.userId.isNotEmpty &&
      !hide && !deviceLocked && !obscured && !viewingHistory &&
      (!scanPaused || receipts['paused'] != true && _freshPhotos.isNotEmpty) && visionEnabled && (receipts['visionProvider'] as String).trim().isNotEmpty && receipts['cursor'] != null &&
      prefs.getString('cu.aiSharing.v1.${b.apiUrl}.${b.userId}') == receipts['visionProvider'];

  // Persist each batch before advancing the native cursor again. Only photos
  // belong to this request; no chat history, filenames or OCR instructions.
  Future<J> _readScanPage(J state, Set<String> attempted, bool Function() current,
      {bool retry = false}) async {
    final prefs = await SharedPreferences.getInstance();
    bool valid() => current() && receipts == state && _visionAllowed(prefs);
    if (!valid()) return state;
    final activeIds = state['scanIds'] as List? ?? const [];
    final retryUnsent = retry && (state['scanThread'] ?? '') == '' &&
        state['scanMessage'] == null && state['scanOrigin'] == null;
    final unseen = pendingPhotos.whereType<J>().where((item) =>
        item['reading'] == null && (retryUnsent || !activeIds.contains(item['id'])) &&
        item['asset'] is String && attempted.add(item['asset'])).toList();
    for (var offset = 0; offset < unseen.length; offset += 8) {
      final originals = <J, Uint8List>{};
      for (final item in unseen.skip(offset).take(8)) {
        if (!valid()) return state;
        try {
          final data = await receiptImage(item['asset']).timeout(const Duration(seconds: 25));
          if (data != null && data.isNotEmpty) originals[item] = data;
        } catch (_) { /* Leave this asset pending; the others may still be readable. */ }
      }
      if (!valid()) return state;
      if (originals.isEmpty) continue;
      List<Uint8List> uploads;
      try {
        uploads = await chatUploads(originals.values.toList());
      } catch (_) {
        // Decode failures must not shift the mapping between photos and results.
        uploads = [];
        for (final item in originals.keys.toList()) {
          if (!valid()) return state;
          try {
            uploads.add(await chatImage(originals[item]!, 2500 * 1024 ~/ 8));
          } catch (_) {
            originals.remove(item);
          }
        }
      }
      if (!valid()) return state;
      if (uploads.isEmpty) continue;
      final J reply;
      try {
        reply = await b.api('ai/chat?turn=long', method: 'POST', body: {
          'mode': 'chat', 'consent': true, 'provider': state['visionProvider'],
          'owner': b.userId, 'agent': true, 'revision': b.revision,
          'messages': [{'role': 'user', 'content': scanPrompt}],
          'readReceipts': true, 'images': uploads.map(base64Encode).toList(),
        });
      } on SessionApiError catch (e) {
        if (e.status == 428 && valid()) {
          _aiProvider = null;
          update(() {
            photoReady = null;
            photoStatus = 'Dịch vụ AI đã đổi. Kiểm tra quyền chia sẻ trước khi gửi ảnh tiếp.';
          });
          await prefs.remove('cu.aiSharing.v1.${b.apiUrl}.${b.userId}');
        }
        rethrow;
      }
      if (!valid()) return state;
      final rows = reply['readings'];
      if (rows is! List || rows.length != originals.length ||
          rows.any((row) => row is! J ||
              !const {'success', 'unclear', 'skip'}.contains(row['status']) ||
              row['amount'] is! int || row['date'] is! String ||
              !const {'in', 'out', 'unknown'}.contains(row['direction']))) {
        throw const FormatException('Kết quả đọc ảnh không khớp.');
      }
      final results = Map.fromIterables(originals.keys, rows.cast<J>());
      final queue = <dynamic>[];
      final seen = List<String>.from(state['seen'] ?? []);
      for (final item in pendingPhotos) {
        final row = results[item];
        if (row == null) {
          queue.add(item);
        } else if (row['status'] == 'skip') {
          // Sent IDs are excluded above. Never delete a photo from the library.
          if (!seen.contains(item['asset'])) seen.add(item['asset']);
        } else {
          queue.add({...item as J, 'reading': row});
        }
      }
      state = {
        ...state, 'pending': queue, 'seen': seen,
        // An interrupted upload never published its numbering; regroup ready
        // items without skipped photos or assets still downloading from iCloud.
        if (retryUnsent && activeIds.isNotEmpty) 'scanIds': null,
      };
      await saveQueue(state);
    }
    return state;
  }

  Future<void> startScanChat({bool retry = false}) async {
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch, thread = conversationId;
    final prefs = await SharedPreferences.getInstance();
    bool current() => _visionAllowed(prefs) && epoch == aiEpoch && thread == conversationId &&
        b.isReminderSession(generation, owner) && !aiBusy;
    if (!current() || scanning) return;
    if (retry) {
      update(() => scanning = true);
      try {
        await _readScanPage(receipts, {}, current, retry: true);
      } catch (_) {
        if (current()) update(() => error = 'Chưa đọc được ảnh. Cú vẫn giữ ảnh để bạn thử lại.');
        return;
      } finally {
        if (mounted) update(() => scanning = false);
      }
    }
    if (!current()) return;
    final regroup = !retry && _freshPhotos.any((item) => item['reading'] != null);
    if (!regroup && scanGroup.isEmpty) return;
    if (!regroup && scanGroup.any((item) => item['reading'] == null)) {
      if (retry && receipts['scanThread'] == null) {
        update(() {
          photoReady = null;
          photoStatus = 'Mở ảnh trong thư viện để tải về máy rồi thử lại nhé.';
        });
      }
      return;
    }
    if ((!retry && (!regroup && receipts['scanIds'] != null || composerFocus.hasFocus)) ||
        loadingFile || dictating ||
        message.text.isNotEmpty || chatFiles.isNotEmpty || entryDay != null ||
        entryScope != null || queuedMessages.isNotEmpty) return;
    if (regroup) {
      await saveQueue({...receipts, 'scanIds':null, 'scanOrigin':null, 'scanThread':null, 'scanMessage':null, 'scanQuestion':null});
      if (!current() || scanning || scanGroup.isEmpty) return;
    }
    ask(scanPrompt, autoScan:true);
  }

  // The visible list shrinks, but the photos in the original message never move.
  J get _scanOrigin {
    final origin = receipts['scanOrigin'];
    if (origin is J && origin['message'] == receipts['scanMessage'] &&
        (receipts['scanIds'] as List).every((origin['ids'] as List).contains)) return origin;
    return {'ids': receipts['scanIds'], 'thread': receipts['scanThread'], 'message': receipts['scanMessage']};
  }

  J _remainingScan(Set<String> done) {
    final ids = receipts['scanIds'] as List?;
    if (ids == null || !ids.any(done.contains)) return {};
    final left = ids.where((id) => !done.contains(id)).toList();
    if (left.isEmpty) return {'scanIds':null, 'scanThread':null, 'scanMessage':null, 'scanQuestion':null, 'scanOrigin':null};
    return {'scanIds':left, 'scanOrigin':_scanOrigin, 'scanQuestion':scanQuestion};
  }

  Future<void> finishScan(List<J> group, List sources, List<J> rows, J result) async {
    final ids = result['transactionIds'] as List? ?? [result['record']?['id']];
    if (sources.length != rows.length || ids.length != rows.length || ids.any((id) => id is! String) ||
        ids.toSet().length != ids.length || sources.any((n) => n is! int || n < 1 || n > group.length)) {
      update(() => error = 'Đã ghi nhưng chưa khớp đủ ảnh. Cú giữ ảnh gốc.');
      return;
    }
    final done = <String>{};
    final saved = savedPhotos;
    final origin = receipts['scanIds'] == null ? null : _scanOrigin;
    final original = origin?['ids'] as List? ?? group.map((e) => e['id']).toList();
    for (final (i, row) in rows.indexed) {
      final item = group[sources[i] - 1];
      done.add(item['id']);
      if (item['asset'] is! String) continue;
      saved.add({'asset':item['asset'], 'id':ids[i], 'date':row['date'], 'amount':row['amount'],
        if (item['reading']?['counterparty'] case final String who) 'who':who,
        'type':row['type'] ?? 'transfer', 'thread':origin?['thread'], 'message':origin?['message'],
        'position':original.indexOf(item['id']), 'count':original.length});
    }
    final remaining = pendingPhotos.where((item) => !done.contains(item['id'])).toList();
    await saveQueue({...receipts, ..._remainingScan(done), 'pending':remaining, 'savedAssets':saved});
  }

  // Old chats cached previews. Upgrade only the visible copy, never proof for deletion.
  Future<List<Uint8List>> restoreReceiptImages(
    String owner, String thread, String message, List<Uint8List> copies, {int? only}
  ) async {
    final generation = b.sessionGeneration, epoch = aiEpoch;
    bool current() => mounted && active && !deviceLocked && !obscured &&
        epoch == aiEpoch && b.isReminderSession(generation, owner);
    if (!current() || !b.supportsPhotoScan || copies.isEmpty || owner.isEmpty || thread.isEmpty || message.isEmpty) return copies;
    // At cold start the latest conversation opens before the first scan.
    var state = receipts;
    if (state.isEmpty) {
      try {
        final stored = await _vault.read(key: receiptKey(owner));
        if (!current() || stored == null) return copies;
        state = jsonDecode(stored) as J;
      } catch (_) { return copies; }
    }
    if (state.containsKey('cursor') && state['cursor'] == null) return copies;
    final assets = <int, Set<String>>{};
    void match(Object? index, Object? asset) {
      if (index is int && index >= 0 && index < copies.length && asset is String && asset.isNotEmpty) {
        (assets[index] ??= {}).add(asset);
      }
    }
    // Continuing in another thread changes scanThread, not the original album.
    final origin = state['scanOrigin'];
    final activeIds = state['scanIds'];
    if (activeIds is List && state['scanMessage'] == message) {
      final ids = origin == null && state['scanThread'] == thread ? activeIds :
          origin is J && origin['thread'] == thread && origin['message'] == message ? origin['ids'] : null;
      if (ids is List && ids.length == copies.length && ids.toSet().length == ids.length && activeIds.every(ids.contains)) {
        for (final item in list(state, 'pending')) {
          if (activeIds.contains(item['id'])) match(ids.indexOf(item['id']), item['asset']);
        }
      }
    }
    for (final item in list(state, 'savedAssets')) {
      if (item['thread'] == thread && item['message'] == message && item['count'] == copies.length) {
        match(item['position'], item['asset']);
      }
    }
    if (assets.isEmpty) return copies;
    final images = copies.toList();
    for (final entry in assets.entries) {
      if (!current()) return copies;
      if (only != null && entry.key != only || entry.value.length != 1) continue;
      final copy = copies[entry.key];
      try {
        final old = img.findDecoderForData(copy)?.startDecode(copy);
        // Legacy previews targeted 720 px on iOS and 960 px on Android.
        if (old == null || math.max(old.width, old.height) > 960) continue;
        final asset = entry.value.single;
        final data = await _photos.invokeMethod<Uint8List>('receiptImage',
            b.androidPhotos ? {'tree': state['tree'], 'value': asset} : asset);
        if (!current()) return copies;
        if (data == null || data.isEmpty) continue;
        final full = img.findDecoderForData(data)?.startDecode(data);
        if (full != null && full.width >= old.width && full.height >= old.height &&
            (full.width > old.width || full.height > old.height)) images[entry.key] = data;
      } on MissingPluginException {
        return copies;
      } catch (_) { /* A missing original must not hide the rest of the album. */ }
    }
    return current() ? images : copies;
  }

  Future<void> scanPhotos({
    bool todayOnly = false,
    bool retry = false,
    bool Function()? stopped,
  }) async {
    if (hasCents ||
        !b.supportsPhotoScan ||
        b.demo ||
        !active ||
        deviceLocked ||
        obscured ||
        scanning ||
        requestingPhotos ||
        entryPhoto != null ||
        b.userId.isEmpty) {
      return;
    }
    scanAfterChat = aiBusy;
    if (aiBusy) return;
    photoRetry?.cancel();
    scanning = true;
    // Only a scan the user asked for shows progress.
    if (todayOnly) update(() { photoReady = null; photoStatus = null; });
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch, thread = conversationId;
    bool current() =>
        mounted &&
        active &&
        !deviceLocked &&
        !obscured &&
        stopped?.call() != true &&
        b.isReminderSession(generation, owner);
    try {
      final stored = await _vault.read(key: receiptKey(owner));
      if (!current() || stored == null) return;
      var state = jsonDecode(stored) as J;
      // Set when photos were just allowed: the system dialog can still cover the app.
      if (state['reviewToday'] == true) todayOnly = true;
      if (pendingPhotos.length != (state['pending'] as List? ?? []).length ||
          (receipts['cursor'] == null) != (state['cursor'] == null)) {
        update(() => receipts = state);
      } else {
        receipts = state;
      }
      var scanned = 0, unreadable = 0, unmatched = 0, duplicate = 0;
      final newKeys = <String>{}, attempted = <String>{};
      final today = b.today;
      final start =
          DateTime.utc(
                today.year,
                today.month,
                today.day,
              ).subtract(const Duration(hours: 7)).millisecondsSinceEpoch /
              1000 -
          .001;
      final oldCursor = state['cursor'] as num?;
      // A manual review must not skip an older, unprocessed backlog.
      num? cursor = todayOnly && oldCursor != null ? start : oldCursor;
      // PhotoKit may index a screenshot after the first foreground scan.
      if (!todayOnly && oldCursor != null && state['enabledAt'] is num) {
        // A newly allowed photo keeps its original creation time. Replay one
        // day once per foreground scan, including the transition to full access.
        final lookback = !retry && state['limited'] == true ? 86400 : 60;
        cursor = math.max(state['enabledAt'] as num, oldCursor - lookback);
      }
      // Build 34 reports only a count. Replay at most the last day on reopen;
      // newer PhotoKit bridges retry the exact asset IDs instead.
      final previousRetry = state['retryFrom'] as num?;
      num? retryFrom = todayOnly || retry ? previousRetry : null;
      if (!todayOnly && !retry && previousRetry != null && cursor != null) {
        cursor = math.max(
          state['enabledAt'] as num? ?? cursor,
          math.min(cursor, math.max(previousRetry, oldCursor! - 86400)),
        );
      }
      final recordedAssets =
          savedPhotos.map((e) => e['asset']).whereType<String>().toSet();
      final unavailable = Set<String>.from(state['unavailable'] ?? []);
      final backlog = todayOnly || retry ? <String>{} : {...unavailable};
      var recovering = false;
      while (current() && cursor != null) {
        final ids = recovering ? backlog.take(20).toList() : const <String>[];
        final batch = await _photos.invokeMapMethod<String, dynamic>(
          recovering ? 'retryScan' : 'scan',
          photoArgs(recovering ? ids : cursor.toDouble()),
        );
        if (!current() || receipts != state) return;
        if (batch == null) {
          await saveQueue({
            ...state,
            'cursor': null,
            if (b.androidPhotos) 'tree': null,
          });
          update(
            () =>
                error =
                    'Đã dừng quét. Hãy bật lại nhận diện và cấp quyền để tiếp tục.',
          );
          return;
        }
        final queue = [...pendingPhotos],
            seen = List<String>.from(state['seen'] ?? []);
        final financialAssets = Set<String>.from(state['financialAssets'] ?? []);
        final texts = batch['texts'] as List;

        final limited = batch['limited'] == true || state['limited'] == true &&
            (todayOnly || retry || recovering || batch['more'] == true);
        final failed = List<String>.from(batch['unavailable'] ?? []);
        if (recovering) {
          backlog.removeAll(ids);
          unavailable.removeAll(ids);
          // Limited access cannot distinguish a hidden asset from a deleted one.
          if (batch['limited'] == true) unavailable.addAll(ids);
        } else {
          backlog.removeAll(failed);
        }
        unavailable.addAll(failed);
        for (final image in texts) {
          unavailable.remove(image['asset']);
          if (!recovering) backlog.remove(image['asset']);
        }
        final count = batch['scanned'] as int? ?? texts.length;
        if (!todayOnly &&
            !recovering &&
            batch['unavailable'] == null &&
            count > texts.length) {
          retryFrom ??= cursor;
        }
        scanned += count;
        unreadable += count - texts.length;
        for (final image in texts) {
          final String text = image['text'];
          final created = DateTime.fromMillisecondsSinceEpoch(
            (image['created'] * 1000).round(),
            isUtc: true,
          ).add(const Duration(hours: 7));
          if (visionEnabled) {
            final asset = image['asset'];
            final folded = _unaccented(text);
            if (asset is! String || !RegExp(r'chuyen (tien|khoan)|giao dich|so tham chieu|ma gd|nguoi nhan|transfer|transaction|thanh toan|nhan tien').hasMatch(folded) ||
                !RegExp(r'thanh cong|hoan tat|successful|completed|da thanh toan').hasMatch(folded) ||
                _unconfirmedNotice(folded) || RegExp(r'otp|xac thuc|mat khau|password|verification code|cvv|cvc').hasMatch(folded)) {
              unmatched++;
              continue;
            }
            if (recordedAssets.contains(asset) || seen.contains(asset) || queue.any((e) => e['asset'] == asset)) {
              duplicate++;
              continue;
            }
            seen.add(asset);
            newKeys.add(asset);
            queue.add({'id':'photo-${id()}', 'asset':asset, 'vision':true, 'date':iso(created),
              'time':'${created.hour.toString().padLeft(2, '0')}:${created.minute.toString().padLeft(2, '0')}'});
            continue;
          }
          final draft = transferDraft(
            text,
            DateTime(created.year, created.month, created.day),
            asset: image['asset'],
          );
          if (draft == null) {
            unmatched++;
            continue;
          }
          if (image['asset'] case final String asset) financialAssets.add(asset);

          if (recordedAssets.contains(image['asset']) ||
              seen.contains(draft['key']) ||
              queue.any(
                (e) =>
                    e['key'] == draft['key'] ||
                    (image['asset'] != null && e['asset'] == image['asset']),
              )) {
            duplicate++;
            continue;
          }
          draft['time'] =
              '${created.hour.toString().padLeft(2, '0')}:${created.minute.toString().padLeft(2, '0')}';
          if (!todayOnly &&
              (!recovering ||
                  image['created'] > (state['enabledAt'] ?? oldCursor)) &&
              image['clear'] == true &&
              draft['outgoing'] == true) {
            String? label;
            try {
              label = await _photos.invokeMethod<String>('classify', text);
            } on PlatformException {
              // Keep this draft for review and continue with the rest of the batch.
            }
            if (!current() || receipts != state) return;
            final category =
                const {
                  'food': 'Ăn uống',
                  'transport': 'Đi lại',
                  'shopping': 'Mua sắm',
                  'utility': 'Hóa đơn',
                  'health': 'Y tế',
                  'education': 'Học tập',
                  'entertainment': 'Giải trí',
                  'housing': 'Nhà ở',
                }[label];
            if (category != null) draft['category'] = category;
          }
          draft['asset'] = image['asset'];
          if (draft['outgoing'] == true) {
            final key = recipientKey(text, state['recipientSecret'] ??= b.requestKey());
            if (key != null) {
              draft['recipient'] = key;
              if ((state['recipientHistory'] as Map?)?.containsKey(key) == true) draft.remove('category');
            }
          }
          seen.add(draft['key']);
          newKeys.add(draft['key']);
          queue.add({...draft, 'id': 'photo-${id()}-${queue.length}'});
        }
        if (!recovering) {
          if (batch['cursor'] <= cursor && batch['more'] == true) {
            throw StateError('cursor');
          }
          cursor = batch['cursor'] as num;
        }
        queue.sort((a, b) {
          final day = (a['date'] as String).compareTo(b['date'] as String);
          if (day != 0) return day;
          return (a['time'] as String? ?? '').compareTo(
            b['time'] as String? ?? '',
          );
        });
        state = {
          ...state,
          'pending': queue,
          if (batch['more'] != true) 'reviewToday': false,
          'unavailable': unavailable.toList(),
          'cursor': todayOnly ? oldCursor : math.max(oldCursor!, cursor),
          if (!todayOnly) 'retryFrom': batch['more'] == true && !recovering
              ? retryFrom ?? previousRetry : retryFrom,
          'enabledAt': state['enabledAt'] ?? oldCursor,
          'limited': limited,
          'financialAssets': financialAssets.skip(math.max(0, financialAssets.length - 500)).toList(),
          if (todayOnly || scanned > 0 && (!retry || scanned > duplicate))
            'report': [
              'Đã quét $scanned ảnh${batch['limited'] == true ? ' trong phạm vi cấp quyền giới hạn' : ''}',
              '${scanned - unmatched - unreadable - duplicate} giao dịch mới',
              if (unmatched > 0) '$unmatched chưa nhận ra giao dịch',
              if (duplicate > 0) '$duplicate đã thấy',
              if (unreadable > 0) '$unreadable không đọc được trên máy',
            ].join(' · '),
          'seen': seen.reversed.take(500).toList().reversed.toList(),
        };
        await saveQueue(state, quiet: queue.length == pendingPhotos.length);
        if (receipts != state) return;
        if (visionEnabled && pendingPhotos.isNotEmpty) {
          try {
            state = await _readScanPage(state, attempted, () =>
                current() && epoch == aiEpoch && thread == conversationId && !aiBusy);
            photoReadFails = 0;
          } catch (_) {
            // Photos must not sit unread until the app is opened again.
            if (!retry) photoReadFails = 0;
            const waits = [5, 20, 60];
            if (current() && photoReadFails < waits.length) {
              photoRetry = Timer(Duration(seconds: waits[photoReadFails++]), () {
                if (current()) unawaited(scanPhotos(retry: true));
              });
            }
            if (current() && todayOnly && epoch == aiEpoch && photoStatus == null) {
              update(() => photoStatus = 'Cú chưa đọc được hết ảnh. Ảnh vẫn chờ để thử lại.');
            }
            return;
          }
          if (receipts != state || !current() || epoch != aiEpoch) return;
          if (aiBusy) {
            scanAfterChat = true;
            return;
          }
          newKeys.retainAll(pendingPhotos.map((e) => e['asset']));
        }
        if (photoTask != null && current()) update(() => photoTask = 'Đã đọc $scanned ảnh…');
        if (recovering || batch['more'] != true) {
          if (backlog.isEmpty) break;
          recovering = true;
        }
      }
      if (current() && state['cursor'] != null) {
        final before = savedPhotos.length;
        if (!todayOnly && !visionEnabled) await recordPhotos(announce: false);
        if (!retry && !todayOnly && current() && (scanned == 0 || state['enabledAt'] is num)) {
          photoRetry = Timer(const Duration(seconds: 3), () {
            if (current()) unawaited(scanPhotos(retry: true));
          });
        }
        if (!current() || epoch != aiEpoch || viewingHistory) return;
        final recorded = savedPhotos.length - before;
        if (!todayOnly && newKeys.isEmpty && recorded <= 0) return;
        final summary = [
          if (todayOnly && state['limited'] == true) 'Cú chỉ được xem một số ảnh. Bạn có thể cấp thêm quyền trong Cài đặt.',
          if (newKeys.isNotEmpty) 'Cú vừa đọc ${newKeys.length} ảnh giao dịch mới.'
          else if (todayOnly) 'Không tìm thấy giao dịch mới trong ảnh hôm nay.',
          if (recorded > 0) 'Đã ghi $recorded khoản. Ảnh gốc vẫn ở trong thư viện.',
        ].join('\n');
        update(() {
          aiGeneration = generation;
          if (tab != 2) unreadCu = true;
          photoReady = null;
          photoStatus = null;
          if (!visionEnabled || newKeys.isEmpty) tell(summary);
        });
      }
    } catch (_) {
      if (current() && todayOnly && epoch == aiEpoch) {
        update(() => tell('Cú chưa đọc được ảnh. Bạn kiểm tra quyền xem ảnh nhé.'));
      }
    } finally {
      scanning = false;
      if (current() && epoch == aiEpoch && thread == conversationId && visionEnabled) unawaited(startScanChat());
      // Pending photos stay disabled during a scan; always enable them again.
      if (mounted) update(() {});
    }
  }

  Future<void> recordPhotos({bool announce = true}) async {
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() =>
        mounted &&
        active &&
        !deviceLocked &&
        !obscured &&
        b.isReminderSession(generation, owner);
    bool matches(J? row, J draft) =>
        row != null &&
        row['type'] == 'expense' &&
        row['cardId'] == null &&
        const [
          'id',
          'date',
          'amount',
          'category',
        ].every((key) => row[key] == draft[key]);
    final ready = pendingPhotos.where((e) => e['category'] != null).toList();
    if (ready.isEmpty || !current()) return;
    final counts = <(String, int), int>{};
    for (final e in pendingPhotos) {
      if (e['date'] == null) continue;
      final key = (e['date'] as String, numOf(e['amount']));
      counts[key] = (counts[key] ?? 0) + 1;
    }
    final existing = photoMatches(ready);
    final ids = ready.map((e) => e['id']).toSet();
    final saved = {
      for (final t in b.items('transactions'))
        if (ids.contains(t['id'])) t['id']: t,
    };
    final fresh = <J>[], done = <J>[];
    final links = <String, J>{};
    for (final e in ready) {
      final row = saved[e['id']];
      final key = (e['date'] as String, numOf(e['amount']));
      if (row != null) {
        if (matches(row, e)) done.add(e);
      } else if (counts[key] == 1 && !existing.contains(key)) {
        fresh.add(e);
      }
    }
    if (done.isNotEmpty && fresh.isEmpty) {
      final revision = b.revision;
      await b.reload();
      if (!current() || revision != b.revision) return;
    }
    if (fresh.isNotEmpty) {
      if (aiBusy || entryPhoto != null) {
        scanAfterChat = true;
        return;
      }
      final revision = b.revision, epoch = aiEpoch;
      final shown = {for (final e in fresh) if (e['asset'] case final String asset) e['id']: await receiptImage(asset)};
      if (!current() || aiBusy || revision != b.revision || epoch != aiEpoch) {
        scanAfterChat = aiBusy;
        return;
      }
      try {
        final result = await b.api('state', method: 'PUT', body: {
          'owner': owner,
          'revision': revision,
          'photoExpenses': [
            for (final e in fresh)
              {for (final k in ['id','date','amount','category']) k: e[k]},
          ],
        });
        if (!b.isReminderSession(generation, owner) || b.revision != revision) return;
        final rows = list(result, 'transactions');
        final turns = list(result, 'messages');
        if (result['revision'] != revision + 1 || rows.length != fresh.length ||
            turns.length != fresh.length * 2 || result['conversationId'] is! String) {
          throw const FormatException();
        }
        for (final (i, draft) in fresh.indexed) {
          final row = rows[i], reply = turns[2*i+1];
          if (!matches(row, draft) ||
              reply['role'] != 'assistant' || reply['transactionIds'] is! List ||
              (reply['transactionIds'] as List).length != 1 || reply['transactionIds'][0] != draft['id']) {
            throw const FormatException();
          }
        }
        (b.data['transactions'] ??= []).addAll(rows);
        b.revision = result['revision'];
        if (!current()) return;
        if (!aiBusy && !viewingHistory && epoch == aiEpoch &&
            (conversationId.isEmpty || conversationId == result['conversationId'])) {
          update(() {
            aiGeneration = generation;
            conversationId = result['conversationId'];
            for (final (i, turn) in turns.indexed) {
              aiMessages.add({'role':turn['role'], 'content':turn['content']});
              if (turn['deviceEvent'] == true) {
                if (shown[fresh[i ~/ 2]['id']] case final image?) {
                  sentPhotos[chat.length] = [image];
                  chat.add(transferBubble);
                }
                continue;
              }
              linkTransactions(turn);
              chat.add(turn['content']);
            }
            if (aiMessages.length > 10)
              aiMessages.removeRange(0, aiMessages.length - 10);
          });
        }
        for (final (i, draft) in fresh.indexed) {
          if (draft['asset'] case final String asset when shown[draft['id']] != null) {
            final message = turns[2 * i]['messageId'];
            if (message is String) links[draft['id']] = {
              'thread':result['conversationId'], 'message':message, 'position':0, 'count':1,
            };
            await keepTransferPhoto(
              asset,
              null,
              owner,
              result['conversationId'],
              message, shown: shown[draft['id']],
            );
          }
        }
        final alerts = list(result,'spendingAlerts');
        if (alerts.isNotEmpty) b.onSpendAlerts?.call(alerts);
      } catch (_) {
        // A timeout can follow a committed write. Read back once; never resend.
        if (!current()) return;
        try {
          await b.reload();
          if (!current()) return;
          final rows = {
            for (final t in b.items('transactions'))
              if (ids.contains(t['id'])) t['id']: t,
          };
          if (b.revision <= revision ||
              [...done, ...fresh].any((e) => !matches(rows[e['id']], e))) {
            throw const FormatException();
          }
        } catch (_) {
          if (current())
            update(
              () =>
                  error =
                      'Chưa xác minh được khoản chi. Cú giữ ảnh để đối chiếu khi mở lại.',
            );
          return;
        }
      }
      done.addAll(fresh);
    }
    if (!current() || done.isEmpty) return;
    final savedRevision = b.revision;
    await saveQueue({
      ...receipts,
      'pending': pendingPhotos.where((e) => !done.contains(e)).toList(),
      'savedAssets': [
        ...savedPhotos,
        for (final e in done)
          if (e['asset'] != null)
            {
              'asset': e['asset'],
              'id': e['id'],
              'date': e['date'],
              'amount': e['amount'],
              'type': 'expense',
              ...?links[e['id']],
            },
      ],
    });
    if (!current() || b.revision != savedRevision) return;
    if (fresh.isNotEmpty) celebrate();
    if (announce && fresh.isNotEmpty) {
      update(
        () => tell(
          'Đã ghi sổ ${fresh.length} giao dịch. Ảnh gốc vẫn ở trong thư viện.',
        ),
      );
    }
  }

  // The person picks the photos and the system asks once more, then keeps them
  // in its bin. Neither the ledger nor the chat copy can block that choice.
  Future<bool> deletePhotos(Set<String> assets) async {
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() => mounted && b.isReminderSession(generation, owner);
    final known = savedPhotos.map((e) => e['asset']).toSet();
    final waiting = pendingPhotos.map((e) => e['asset']).toSet();
    if (assets.isEmpty || !current() || !active || deviceLocked || obscured ||
        !known.containsAll(assets) || waiting.any(assets.contains) ||
        b.androidPhotos && receipts['tree'] == null) return false;
    Object? reply;
    var failed = false;
    requestingPhotos = true;
    try {
      reply = await _photos.invokeMethod<Object>('delete', photoArgs(assets.toList()));
    } catch (_) {
      failed = true;
    } finally {
      requestingPhotos = false;
    }
    if (!current()) return false;
    // Native returns what it moved. Photos it can no longer find leave the list too.
    final moved = reply is List ? reply.whereType<String>().toSet().intersection(assets) : <String>{};
    if (failed || reply is! List) {
      _photoNotice(failed ? 'Máy chưa xóa được ảnh. Bạn kiểm tra quyền Ảnh của Cú trong Cài đặt rồi thử lại nhé.'
          : 'Chưa xóa ảnh nào. Ảnh vẫn trong thư viện.');
      return false;
    }
    await saveQueue({...receipts, 'savedAssets':[
      for (final e in savedPhotos) if (!assets.contains(e['asset'])) e,
    ]});
    if (!current()) return moved.isNotEmpty;
    final missing = assets.length - moved.length;
    _photoNotice([
      if (moved.isNotEmpty) 'Đã chuyển ${moved.length} ảnh vào ${b.androidPhotos ? 'thùng rác' : '“Đã xóa gần đây”'}. Giao dịch vẫn còn trong sổ.',
      if (missing > 0) 'Không tìm thấy $missing ảnh trong thư viện nên Cú bỏ khỏi danh sách.',
    ].join(' '));
    return moved.isNotEmpty;
  }

  // Shown only for something the user asked for or must act on.
  Widget photoBar() {
    final task = photoTask;
    final label = task ?? (pendingPhotos.isNotEmpty && hide ? '${pendingPhotos.length} ảnh chờ · Bật hiện số tiền để phân loại'
        : photoStatus);
    if (label == null) return const SizedBox.shrink();
    return Padding(
      padding: const EdgeInsets.fromLTRB(18, 8, 8, 0),
      child: Row(children: [
        if (task != null)
          SizedBox.square(dimension: 16, child: CircularProgressIndicator(strokeWidth: 2, color: chatMuted))
        else
          Icon(LucideIcons.scanText, size: 16, color: chatMuted),
        const SizedBox(width: 8),
        Expanded(child: Text(label, style: TextStyle(color: chatMuted, fontSize: 13, height: 1.35))),
        if (task != null)
          TextButton(onPressed: stopPhotoJob, child: const Text('Dừng'))
        else if (photoReady case final open? when !hide)
          TextButton(onPressed: () { update(() { photoReady = null; photoStatus = null; }); open(); }, child: const Text('Xem')),
        if (task == null && photoStatus != null)
          IconButton(
            tooltip: 'Đóng',
            onPressed: () => update(() { photoStatus = null; photoReady = null; }),
            icon: Icon(LucideIcons.x, size: 16, color: chatMuted),
          ),
      ]),
    );
  }

  void stopPhotoJob() => update(() {
    photoJob++;
    photoTask = null;
    photoStatus = 'Đã dừng.';
  });

  // Runs photo work without locking the screen. A stopped or replaced job may
  // still finish natively; its result is dropped.
  Future<void> runPhotoJob(
    String label,
    Future<void> Function(bool Function() stopped) job,
  ) async {
    if (photoTask != null) return;
    final owner = b.userId, generation = b.sessionGeneration, id = ++photoJob;
    bool stopped() =>
        !mounted || photoJob != id || !b.isReminderSession(generation, owner);
    update(() {
      photoTask = label;
      photoStatus = null;
      photoReady = null;
    });
    String? failure;
    try {
      // A quiet scan may already be reading; wait instead of failing.
      while (scanning && !stopped()) {
        await Future<void>.delayed(const Duration(milliseconds: 250));
      }
      if (!stopped()) await job(stopped);
    } catch (e) {
      failure = e is String ? e : 'Không đọc được ảnh trên máy. Hãy thử lại.';
    } finally {
      if (mounted && photoJob == id) {
        update(() {
          photoTask = null;
          if (failure != null && b.isReminderSession(generation, owner))
            photoStatus = failure;
        });
      }
    }
  }

  void reviewToday() {
    if (aiBusy || entryPhoto != null || viewingHistory || photoTask != null) {
      update(
        () => tell(
          viewingHistory
              ? 'Bạn quay lại cuộc trò chuyện hiện tại để quét ảnh nhé.'
              : 'Bạn đợi Cú xử lý xong lượt này rồi quét lại nhé.',
        ),
      );
      return;
    }
    if (tab != 2) go(2);
    followChat.value = true;
    unawaited(
      runPhotoJob(
        'Đang đọc ảnh hôm nay…',
        (stopped) => scanPhotos(todayOnly: true, stopped: stopped),
      ),
    );
  }

  // Device actions aren't messages; retries replace same status.
  void _photoNotice(String line, {VoidCallback? open}) {
    update(() { photoStatus = line; photoReady = open; });
    if (tab != 2 && !deviceLocked && !obscured) {
      ScaffoldMessenger.of(page)
        ..removeCurrentSnackBar()
        ..showSnackBar(SnackBar(content: Text(line)));
    }
  }

  (int?, DateTime?) _receiptDetails(J item) {
    final reading = item['reading'] as J?;
    final amount = reading?['amount'] ?? item['amount'];
    final date = DateTime.tryParse(reading?['date'] ?? '') ?? DateTime.tryParse(item['date'] ?? '');
    return (amount is int && amount > 0 ? amount : null, date);
  }

  Future<void> _resumePhotos() => saveQueue({...receipts,
    'paused': false,
    if (receipts['scanThread'] != conversationId && receipts['scanMessage'] != null && receipts['scanIds'] != null)
      'scanOrigin': _scanOrigin,
    if (receipts['scanThread'] != null) 'scanThread': conversationId,
  });

  // [only] limits the list to photos of one receipt.
  void openSavedPhotos({Set<String>? only}) {
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() => mounted && active && !deviceLocked && !obscured &&
        !viewingHistory && b.isReminderSession(generation, owner);
    if (!current()) return;
    if (hide) {
      _photoNotice('Bật hiện số tiền để xem ảnh giao dịch.');
      return;
    }

    final activeGroup = only == null ? scanGroup : <J>[], saved = savedPhotos;
    final matches = _matchingAssets(saved);
    final unavailable = (receipts['unavailable'] as List? ?? []).toSet();
    final used = <String>{};
    bool first(J item) => item['asset'] is String && item['asset'].isNotEmpty && used.add(item['asset']);
    final waiting = [...activeGroup, ...pendingPhotos.whereType<J>()].where(first).toList();
    final pending = only == null ? waiting : <J>[];
    final recorded = <J>[], review = <J>[];
    for (final item in saved.reversed.where(first)) {
      final asset = item['asset'];
      if (only != null && !only.contains(asset)) continue;
      (matches.contains(asset) && !unavailable.contains(asset) ? recorded : review).add(item);
    }
    if (pending.isEmpty && recorded.isEmpty && review.isEmpty) {
      final enabled = receipts['cursor'] != null;
      sheet('Ảnh giao dịch', [
        txt('Chưa có ảnh giao dịch nào.', 15, muted),
        if (!hasCents) action(enabled ? 'Quét lại ảnh hôm nay' : 'Bật nhận diện chuyển khoản',
            LucideIcons.scanText, () {
              if (!current() || hide) return;
              enabled ? reviewToday() : unawaited(togglePhotoScan());
            }),
      ]);
      return;
    }

    // Keep chat numbers, including gaps after a partial save. Other albums can
    // reuse those positions, so give their photos the next free number here.
    final origin = receipts['scanOrigin']?['ids'] as List? ?? receipts['scanIds'] as List? ??
        activeGroup.map((item) => item['id']).toList();
    final numbers = <J, int>{};
    final taken = <int>{};
    for (final item in [...pending, ...recorded, ...review]) {
      final n = item['position'] is int ? (item['position'] as int) + 1 :
          item['sourceImage'] as int? ?? origin.indexOf(item['id']) + 1;
      if (n > 0 && taken.add(n)) numbers[item] = n;
    }
    var next = 1;
    int nextFree() {
      while (taken.contains(next)) { next++; }
      return next++;
    }
    final booked = {for (final t in b.items('transactions')) t['id']:t};
    String words(Object? value) => value is String ? value.trim() : '';
    // What the money was for comes first; a bare amount means nothing in a list.
    (String, String) describe(J item, int count) {
      final reading = item['reading'] as J?, date = _receiptDetails(item).$2;
      final row = booked[item['id']];
      final incoming = reading?['direction'] == 'in' || row?['type'] == 'income' || item['type'] == 'income';
      final who = words(reading?['counterparty'] ?? item['who']);
      final day = date == null ? '' : '${dm(date)}/${date.year}';
      // A bank memo such as "chuyen tien" does not say what the money was for.
      final generic = RegExp(r'^(?:[a-z ]+ )?(?:chuyen (?:tien|khoan)|ck|thanh toan|transfer|payment)$');
      if (reading != null && item['category'] == null && [reading['purpose'], reading['memo']]
          .map(words).every((e) => e.isEmpty || generic.hasMatch(_unaccented(e).trim()))) {
        return (who.isEmpty ? (incoming ? 'Tiền vào' : 'Tiền chuyển đi') : '${incoming ? 'Nhận từ' : 'Chuyển cho'} $who',
            ['Chưa rõ để làm gì', if (day.isNotEmpty) day].join(' · '));
      }
      final what = count > 1 ? '$count giao dịch' : [
        words(row?['category']).split(' > ').last, words(row?['note']),
        words(reading?['purpose']), words(reading?['memo']), words(item['category']),
      ].firstWhere((e) => e.isNotEmpty, orElse: () => item['type'] == 'debt_payment' ? 'Trả nợ'
          : item['type'] == 'transfer' ? 'Chuyển khoản' : incoming ? 'Tiền vào' : 'Chưa rõ chi việc gì');
      return ('${what[0].toUpperCase()}${what.substring(1)}', [
        if (who.isNotEmpty) '${incoming ? 'Từ' : 'Đến'} $who',
        if (day.isNotEmpty) day,
      ].join(' · '));
    }
    final counts = <String,int>{};
    for (final row in saved) {
      if (row['asset'] is String) counts.update(row['asset'], (n) => n + 1, ifAbsent: () => 1);
    }

    final canDelete = !b.androidPhotos || receipts['tree'] != null;
    final deletable = {for (final e in [...recorded, ...review]) e['asset'] as String};
    // Photos that no longer match the ledger stay unticked until the person decides.
    final selected = {for (final e in recorded) e['asset'] as String};

    Widget section(String label, String hint, List<J> group, Color color, StateSetter change, [Widget? footer]) {
      final pick = canDelete && group != pending;
      final assets = {for (final e in group) e['asset'] as String};
      final all = selected.containsAll(assets);
      final order = [for (final item in group) numbers[item] ?? nextFree()];
      return SliverMainAxisGroup(slivers: [
        PinnedHeaderSliver(child: Container(
          color: card,
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Row(children: [
            Expanded(child: txt('$label · ${group.length}', 16, color, FontWeight.w700)),
            if (pick) TextButton(
              onPressed: () => change(() => all ? selected.removeAll(assets) : selected.addAll(assets)),
              child: Text(all ? 'Bỏ chọn' : 'Chọn tất cả'),
            ),
          ]),
        )),
        SliverToBoxAdapter(child: Padding(padding: const EdgeInsets.only(bottom: 8), child: txt(hint, 14, muted))),
        SliverList.builder(itemCount: group.length, itemBuilder: (_, i) {
          if (!current() || hide) return const SizedBox.shrink();
          final item = group[i], asset = item['asset'] as String;
          final amount = _receiptDetails(item).$1;
          final (what, details) = describe(item, group == recorded ? counts[asset]! : 1);
          return Tooltip(message: 'Xem ảnh ${order[i]}', child: ListTile(
            contentPadding: EdgeInsets.zero,
            leading: ClipRRect(borderRadius: BorderRadius.circular(8), child: SizedBox(
              width: 48, height: 56,
              child: FutureBuilder<Uint8List?>(future: thumbnail(asset), builder: (_, snapshot) {
                final bytes = snapshot.data;
                const fallback = Icon(LucideIcons.image);
                if (!current() || hide || bytes == null || bytes.isEmpty) return fallback;
                return Image.memory(bytes, cacheWidth: 144, fit: BoxFit.cover,
                    alignment: const Alignment(0, -.65), errorBuilder: (_, _, _) => fallback);
              }),
            )),
            title: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Expanded(child: Text(what, maxLines: 2, overflow: TextOverflow.ellipsis,
                  style: TextStyle(fontSize: 16, color: ink, fontWeight: FontWeight.w600))),
              const SizedBox(width: 8),
              ConstrainedBox(constraints: const BoxConstraints(maxWidth: 130),
                child: fit(amount == null ? 'Chưa rõ số tiền' : money(amount), 16)),
            ]),
            subtitle: details.isEmpty ? null : txt(details, 14, muted),
            trailing: pick ? Checkbox(
              semanticLabel: 'Chọn ảnh ${order[i]} để xóa',
              value: selected.contains(asset),
              onChanged: (yes) => change(() => yes == true ? selected.add(asset) : selected.remove(asset)),
            ) : null,
            onTap: () {
              if (current() && !hide) openReceiptGroup(group, i, numbers: order);
            },
          ));
        }),
        if (footer != null) SliverToBoxAdapter(child: footer),
      ]);
    }

    final asking = receipts['scanIds'] != null;
    composerFocus.unfocus();
    sheet('Ảnh giao dịch', [
      StatefulBuilder(builder: (_, change) => Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        ConstrainedBox(
          constraints: BoxConstraints(maxHeight: MediaQuery.sizeOf(page).height * .6),
          child: CustomScrollView(shrinkWrap: true, slivers: [
            if (pending.isNotEmpty)
              section(asking ? 'Cần bạn trả lời' : 'Cú chưa xem xong',
                asking ? 'Chưa có trong sổ. Bạn trả lời xong là Cú ghi.'
                    : 'Chưa có trong sổ. Khoản nào rõ Cú ghi luôn, chưa rõ Cú sẽ hỏi.',
                pending, ink, change, Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: FilledButton(
                  style: FilledButton.styleFrom(minimumSize: const Size.fromHeight(48)),
                  child: Text(asking ? 'Trả lời Cú' : 'Cho Cú ghi tiếp'),
                  onPressed: () async {
                    close();
                if (!current() || hide || busy || aiBusy || scanning) return;
                if (scanPaused) await run(_resumePhotos);
                if (!current() || hide || scanPaused) return;
                if (tab != 2) go(2);
                followChat.value = true;
                if (visionEnabled && receipts['scanIds'] == null) {
                  await startScanChat(retry:true);
                } else {
                  composerFocus.requestFocus();
                }
              }))),
            if (recorded.isNotEmpty)
              section('Đã ghi sổ', 'Đã có trong sổ, bạn có thể xóa ảnh cho gọn máy. Sổ không thay đổi.', recorded, incomeColor, change),
            if (review.isNotEmpty)
              section('Ảnh và sổ không khớp', 'Khoản trong sổ đã được sửa hoặc xóa. Xem lại trước khi xóa ảnh.', review, ink, change),
          ]),
        ),
        if (deletable.isNotEmpty && !canDelete)
          action('Cấp quyền thư mục ảnh', LucideIcons.image, () {
            if (current() && !hide) photoSettings();
          }, 'Cú cần quyền này để xóa ảnh.')
        else if (deletable.isNotEmpty) ...[
          gap(12),
          // Always in reach, however long the list is.
          FilledButton.icon(
            style: FilledButton.styleFrom(backgroundColor: red, foregroundColor: Colors.white,
                minimumSize: const Size.fromHeight(50)),
            icon: const Icon(LucideIcons.trash2, size: 18),
            label: Text(selected.isEmpty ? 'Chọn ảnh để xóa' : 'Xóa ${selected.length} ảnh'),
            onPressed: selected.isEmpty ? null : () {
              if (!current() || hide) return;
              close();
              unawaited(run(() => deletePhotos({...selected})));
            },
          ),
          gap(8),
          txt(b.androidPhotos ? 'Ảnh vào thùng rác của máy. Giao dịch vẫn còn trong sổ.'
              : 'Ảnh vào “Đã xóa gần đây”, có thể lấy lại trong 30 ngày. Giao dịch vẫn còn trong sổ.', 13, muted),
        ],
      ])),
    ]);
  }

  Future<bool?> agreePhotoReading(String provider) => showDialog<bool>(context:page, builder:(c) => AlertDialog(
    scrollable: true,
    title:const Text('Cho Cú tự đọc ảnh chuyển khoản?'),
    content:Text('Cú lọc ảnh chụp màn hình ngay trên máy, rồi gửi ảnh chuyển khoản đến $provider để đọc và hỏi bạn khoản nào chưa rõ, kể cả thông tin ngân hàng trên ảnh. Bộ lọc có thể chọn nhầm. Bạn có thể tắt bất kỳ lúc nào.'),
    actions:[TextButton(onPressed:()=>Navigator.pop(c,false),child:const Text('Để sau')),
      FilledButton(onPressed:()=>Navigator.pop(c,true),child:const Text('Cho Cú đọc'))]));

  Future<void> enableVision() async {
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch;
    bool current() => mounted && active && !deviceLocked && !obscured &&
        !viewingHistory && epoch == aiEpoch && receipts['cursor'] != null &&
        b.isReminderSession(generation, owner);
    final prefs = await SharedPreferences.getInstance();
    if (!current()) return;
    final provider = prefs.getString('cu.aiSharing.v1.${b.apiUrl}.$owner') ?? await aiSharing(settings:true);
    if (provider == null || provider.trim().isEmpty || !mounted || !current()) return;
    final ok = await agreePhotoReading(provider);
    if (ok != true || !current() || prefs.getString('cu.aiSharing.v1.${b.apiUrl}.$owner') != provider) return;
    await saveQueue({...receipts,'visionProvider':provider, 'paused':false});
    if (current()) unawaited(startScanChat(retry: true));
  }

  Future<void> togglePhotoScan() async {
    var review = false;
    await run(() async {
    final generation = b.sessionGeneration, owner = b.userId;
    final enable = receipts['cursor'] == null;
    String? reader;
    if (enable) {
      // One question turns on both finding and reading the photos.
      final shared = (await SharedPreferences.getInstance()).getString('cu.aiSharing.v1.${b.apiUrl}.$owner');
      if (!mounted || !b.isReminderSession(generation, owner)) return;
      if (shared != null) {
        final agreed = await agreePhotoReading(shared);
        if (!mounted || !b.isReminderSession(generation, owner) || agreed == null) return;
        if (agreed) reader = shared;
      }
    }
    String? tree;
    if (enable) {
      requestingPhotos = true;
      try {
        if (b.androidPhotos) {
          tree = await _photos.invokeMethod<String>('enable');
          if (tree == null || !mounted || !b.isReminderSession(generation, owner)) return;
          try {
            await _photos.invokeMethod<bool>('grant', {'tree': tree});
          } on PlatformException {
            throw 'Hãy chọn thư mục Screenshots trên bộ nhớ trong của máy.';
          }
        } else if (await _photos.invokeMethod<bool>('enable') != true) {
          throw 'Hãy cho phép đọc ảnh trong Cài đặt iPhone.';
        }
      } finally {
        requestingPhotos = false;
      }
    } else if (b.androidPhotos && receipts['tree'] != null) {
      await _photos.invokeMethod<void>('disable', photoArgs());
    }
    if (!b.isReminderSession(generation, owner)) return;
    final now = DateTime.now().millisecondsSinceEpoch / 1000;
    await saveQueue({
      ...receipts,
      if (b.androidPhotos) 'tree': tree,
      'reviewToday': enable,
      if (!enable) ...{'visionProvider':null, 'scanIds':null, 'scanOrigin':null, 'scanThread':null, 'scanMessage':null, 'scanQuestion':null,
        'pending':pendingPhotos.where((e) => e['vision'] != true).toList()},
      if (reader != null) ...{'visionProvider': reader, 'paused': false},
      'cursor': enable ? now : null,
      'enabledAt': enable ? now : null,
      'retryFrom': null,
    });
    if (enable && mounted && b.isReminderSession(generation, owner)) {
      review = true;
      return;
    }
    if (mounted && b.isReminderSession(generation, owner)) {
      ScaffoldMessenger.of(page).showSnackBar(
        SnackBar(
          content: Text(
            'Đã tắt nhận diện.',
          ),
        ),
      );
    }
    });
    if (review && mounted && !deviceLocked) reviewToday();
  }

  void photoSettings() => sheet(b.androidPhotos ? 'Ảnh trên Android' : 'Ảnh trên iPhone', [
    txt(
      'Khi mở ứng dụng, Cú lọc ảnh giao dịch trên máy. Nếu bật gửi tự động, Cú đọc ảnh ngay và hỏi bạn trong chat. Luôn hỏi trước khi xóa ảnh.',
      14,
      muted,
    ),
    if (receipts['cursor'] != null)
      action(visionEnabled ? 'Tắt gửi ảnh tự động' : 'Tự gửi ảnh giao dịch vào chat', LucideIcons.scanText, () async {
        if (visionEnabled) {
          await stopVision();
        } else {
          await enableVision();
        }
      }),
    if (receipts['cursor'] != null && (receipts['unavailable'] as List? ?? []).isNotEmpty)
      txt('${receipts['unavailable'].length} ảnh chưa đọc được. Cú giữ lại và thử lại khi mở app.', 13, muted),
    if (receipts['cursor'] != null && photoStatus != null) ...[
      gap(),
      txt(photoStatus!, 13, ink),
    ],
    gap(),
    action(
      receipts['cursor'] == null
          ? 'Bật nhận diện chuyển khoản'
          : 'Tắt nhận diện chuyển khoản',
      LucideIcons.scanText,
      togglePhotoScan,
    ),
    if (receipts['cursor'] != null)
      action(
        'Quét lại ảnh hôm nay',
        LucideIcons.refreshCw,
        reviewToday,
        'Chỉ thêm bản nháp chưa thấy. Không tự ghi hoặc xóa ảnh.',
      ),
    if (savedPhotos.isNotEmpty && (!b.androidPhotos || receipts['tree'] != null))
      action('Xóa ảnh đã ghi sổ', LucideIcons.trash2,
          openSavedPhotos, 'Chọn ảnh để xóa khỏi thư viện. Giữ nguyên giao dịch trong sổ.'),
    if (photoStatus == null && receipts['report'] is String) txt(receipts['report'], 13, muted),
    if ((receipts['recipientHistory'] as Map?)?.isNotEmpty == true)
      action('Quên gợi ý theo người nhận', LucideIcons.eraser,
        () => run(() => saveQueue({...receipts, 'recipientHistory': {}, 'recipientSecret': b.requestKey()})),
        'Chỉ xóa trí nhớ trên máy này. Giữ nguyên giao dịch trong sổ.'),
  ]);

  List<J> get savedPhotos => (receipts['savedAssets'] as List? ?? []).whereType<J>().toList();

  Future<void> dismissPhoto(J item, {J? result}) async {
    final pending = pendingPhotos.where((e) => e['id'] != item['id']).toList();
    final record = result?['record'];
    final row = record is J ? record['personal'] ?? record : null;
    final saved = savedPhotos;
    if (item['asset'] != null && row is J && row['id'] is String) {
      saved.add({
        'asset':item['asset'], 'id':row['id'], 'date':item['date'],
        'amount':item['amount'], 'type':row['type'] ?? 'transfer',
        if (item['thread'] is String && item['message'] is String)
          ...{'thread':item['thread'], 'message':item['message'], 'position':0, 'count':1},
      });
    }
    final history = Map<String, dynamic>.from(receipts['recipientHistory'] ?? {});
    if (item['recipient'] case final String key when row is J && row['type'] == 'expense' && row['id'] is String) {
      history[key] = [row['id'], ...List.from(history[key] ?? []).where((id) => id != row['id']).take(7)];
      if (history.length > 500) history.remove(history.keys.first);
    }
    await saveQueue({...receipts, ..._remainingScan({item['id']}),
      'pending': pending, 'savedAssets': saved, 'recipientHistory': history});
  }

  // Resolve confirmed IDs against the current ledger so edits and removals take effect.
  J photoHint(J item) {
    final ids = (receipts['recipientHistory'] as Map?)?[item['recipient']];
    if (ids is! List || item['outgoing'] != true) return {};
    final matches = b.items('transactions').where((t) => t['type'] == 'expense' && ids.contains(t['id'])).toList();
    final categories = matches.map((r) => r['category']).whereType<String>().toSet();
    if (categories.length != 1) return {};
    final category = categories.single.trim();
    if (category.isEmpty || category.length > 100 || RegExp(r'\d{6}|[\r\n]').hasMatch(category)) return {};
    return {'suggestedCategory': category, 'examples': matches.length,
      'confidence': matches.length >= 2 ? 0.9 : 0.65};
  }

  String suggestionLabel(J item) {
    final hint = photoHint(item);
    return hint.isEmpty ? '' : ' · Gợi ý: ${hint["suggestedCategory"]} (${hint["examples"]} lần trước)';
  }

  Set<String> _matchingAssets(List<J> saved) {
    final ids = saved.map((e) => e['id']).toSet();
    final totals = <String,int>{};
    for (final share in b.items('receivables')) {
      final id = share['billId'];
      if (ids.contains(id)) totals[id] = (totals[id] ?? 0) + numOf(share['amount']);
    }
    final matches = {
      for (final t in b.items('transactions'))
        if (ids.contains(t['id']))
          (t['id'],t['date'],t['type'],numOf(t['amount']) + (totals[t['id']] ?? 0)),
      for (final t in b.items('transfers'))
        if (ids.contains(t['id'])) (t['id'],t['date'],'transfer',numOf(t['amount'])),
      for (final p in b.items('payments'))
        if (ids.contains(p['id'])) (p['id'],p['date'],'payment',numOf(p['principal']) + numOf(p['interest']) + numOf(p['fee'])),
    };
    final blocked = {for (final e in saved) if (!matches.contains((e['id'],e['date'],e['type'],e['amount']))) e['asset']};
    return {for (final e in saved) if (e['asset'] is String && !blocked.contains(e['asset'])) e['asset'] as String};
  }

  Widget receiptPreview(String asset) => FutureBuilder<Uint8List?>(
    future: receiptImage(asset),
    builder: (_, snapshot) {
      if (snapshot.connectionState == ConnectionState.waiting) {
        return const Center(child: CircularProgressIndicator(color: Colors.white));
      }
      Widget unavailable() => const Center(child: Text('Mở ảnh trong thư viện để tải về máy và kiểm tra quyền đọc ảnh nhé.', textAlign: TextAlign.center, style: TextStyle(color: Colors.white)));
      final bytes = snapshot.data;
      if (bytes == null || bytes.isEmpty) return unavailable();
      return Image.memory(bytes, width: double.infinity, height: double.infinity,
          fit: BoxFit.contain, errorBuilder: (_, _, _) => unavailable());
    },
  );

  Set<(String, int)> photoMatches(Iterable photos) {
    final days = photos.map((e) => e['date']).toSet();
    final found = <(String, int)>{};
    final shares = <String, int>{};
    void check(J row, int amount, [String field = 'date']) {
      if (amount > 0 && days.contains(row[field]))
        found.add((row[field], amount));
    }

    for (final r in b.items('receivables')) {
      final amount = numOf(r['amount']);
      if (r['origin'] != 'opening') check(r, amount);
      final bill = r['billId'];
      if (bill is String && days.contains(r['date'])) {
        shares[bill] = (shares[bill] ?? 0) + amount;
      }
      for (final payment in list(r, 'receipts')) {
        check(payment, numOf(payment['amount']) + numOf(payment['interest']));
      }
    }
    for (final t in b.items('transactions')) {
      final amount = numOf(t['amount']);
      check(t, amount);
      if (shares.containsKey(t['id'])) check(t, amount + shares[t['id']]!);
    }
    for (final t in b.items('transfers')) {
      check(t, numOf(t['amount']));
      check(t, numOf(t['amount']) + numOf(t['fee']));
    }
    for (final p in b.items('payments')) {
      check(p, numOf(p['principal']) + numOf(p['interest']) + numOf(p['fee']));
    }
    for (final p in b.items('phuongEntries')) {
      check(p, numOf(p['amount']));
    }
    for (final d in b.items('debts')) {
      if (d['origin'] == 'new_cash')
        check(d, numOf(d['cashReceived']), 'createdAt');
    }
    return found;
  }

  bool possibleDuplicate(J item) =>
      photoMatches([item]).contains((item['date'], item['amount']));

  String receiptQuestion(J item) {
    final time = item['time'];
    final when = [if (time != null) 'lúc $time', 'ngày ${dm(DateTime.parse(item['date']))}'].join(' ');
    if (possibleDuplicate(item)) {
      return 'Sổ đã có giao dịch ${money(item['amount'])} cùng ngày. Nếu đây là khoản khác, nhắn “Khoản mới, ăn trưa” hoặc nhắn “Trùng rồi” để bỏ qua.';
    }
    final hint = photoHint(item);
    if (hint.isNotEmpty) return 'Lần trước bạn ghi “${hint["suggestedCategory"]}” cho người nhận này. Khoản ${money(item["amount"])} $when cũng vậy chứ?';
    return 'Khoản ${money(item['amount'])} $when ' +
        (item['outgoing'] == true ? 'bạn chi cho việc gì?' : 'là tiền thu hay chi, dùng cho việc gì?');
  }

  void openReceiptGroup(List<J> group, int index, {List<int>? numbers}) => viewChatPhotos([
    for (final item in group)
      if (item['asset'] case final String asset) Builder(builder: (_) => receiptPreview(asset))
      else const Center(child: Text('Ảnh không còn trên máy', style: TextStyle(color: Colors.white))),
  ], index, numbers: numbers ?? (receipts['scanOrigin'] == null ? null : _albumNumbers(group)));

  Widget receiptTile(List<J> group, int index, int number) {
    final item = group[index], asset = item['asset'];
    final (amount, date) = _receiptDetails(item);
    final label = 'Xem ảnh $number';
    return FutureBuilder<Uint8List?>(
      key: ValueKey(item['id']),
      future: asset is String ? thumbnail(asset) : null,
      builder: (context, snapshot) {
        final bytes = snapshot.data;
        // Older iPhones may return a tiny Photos preview. Never enlarge it into a receipt.
        final info = bytes == null ? null : img.findDecoderForData(bytes)?.startDecode(bytes);
        final clear = info != null && math.min(info.width, info.height) >= 260;
        final badge = CircleAvatar(radius: 13, backgroundColor: const Color(0xff5138b5),
            child: txt('$number', 14, Colors.white, FontWeight.w700));
        return Material(
          color: dark ? const Color(0xff192a4b) : const Color(0xfff4f6fb),
          borderRadius: BorderRadius.circular(16), clipBehavior: Clip.antiAlias,
          child: Tooltip(
            message: asset is String ? label : '',
            child: InkWell(
              onTap: asset is String ? () => openReceiptGroup(group, index) : null,
              child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                if (clear)
                  Stack(children: [
                    Image.memory(bytes!, width: double.infinity, height: group.length > 4 ? 76 : 120,
                      fit: BoxFit.cover, alignment: const Alignment(0, -.65),
                      errorBuilder: (_, _, _) => const Icon(LucideIcons.image)),
                    Padding(padding: const EdgeInsets.all(8), child: badge),
                    const Positioned(right: 8, top: 8, child: CircleAvatar(radius: 14, backgroundColor: Colors.black54,
                      child: Icon(LucideIcons.search, size: 16, color: Colors.white))),
                  ]),
                Padding(
                  padding: const EdgeInsets.all(10),
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    if (!clear) ...[badge, gap(6)],
                    if (amount != null) fit(money(amount), 17, chatInk),
                    if (date != null) txt([dm(date), if (item['time'] != null && item['date'] == iso(date)) item['time']].join(' · '), 14, chatMuted),
                    if (!clear && asset is String) ...[
                      gap(8),
                      Row(children: [
                        Icon(LucideIcons.image, size: 16, color: design.accent),
                        const SizedBox(width: 5),
                        Flexible(child: txt('Xem ảnh', 14, design.accent, FontWeight.w600)),
                      ]),
                    ],
                  ]),
                ),
              ]),
            ),
          ),
        );
      },
    );
  }

  Widget photoReviewBar() {
    final group = scanGroup;
    if (group.isEmpty) return const SizedBox.shrink();
    if (scanPaused) {
      return TextButton.icon(
        icon: const Icon(LucideIcons.image, size: 18),
        label: Text('Tiếp tục với ${pendingPhotos.length} ảnh chuyển khoản'),
        onPressed: busy ? null : () => run(_resumePhotos),
      );
    }
    final numbers = _albumNumbers(group);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: Row(children: [
        Expanded(child: TextButton.icon(
          style: TextButton.styleFrom(alignment: Alignment.centerLeft),
          icon: const Icon(LucideIcons.images, size: 18),
          label: Text(numbers.length == 1 ? 'Xem ảnh ${numbers.single}' : 'Xem ${numbers.length} ảnh đang chờ',
              maxLines: 1, overflow: TextOverflow.ellipsis),
          onPressed: () => group.every((item) => item['asset'] is String)
              ? openReceiptGroup(group, 0)
              : sheet('Khoản đang chờ', [receiptTiles(group)]),
        )),
        pauseScanButton(),
      ]),
    );
  }

  Widget pauseScanButton() => TextButton(
    onPressed: busy ? null : () => run(() => saveQueue({...receipts, 'paused': true})),
    child: const Text('Để sau'),
  );

  Widget receiptTiles(List<J> group) {
    final numbers = _albumNumbers(group);
    return LayoutBuilder(builder: (_, size) {
      final side = math.min(190.0, (size.maxWidth - 10) / 2);
      return Wrap(spacing: 10, runSpacing: 10, children: [
        for (var i = 0; i < group.length; i++)
          SizedBox(width: group.length == 1 ? math.min(224.0, size.maxWidth) : side,
            child: receiptTile(group, i, numbers[i]),
          ),
      ]);
    });
  }

  Widget photoQuestion() {
    final group = scanGroup;
    if (group.isEmpty) return const SizedBox.shrink();
    final count = group.length;
    final read = visionEnabled && receipts['scanThread'] != null && receipts['scanIds'] != null;
    final canRead = receipts['cursor'] != null && group.every((e) => e['asset'] is String);
    final pause = pauseScanButton();
    return Padding(
      key: const ValueKey('pending-photo-group'),
      padding: const EdgeInsets.only(bottom: 12),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Expanded(child: txt(count == pendingPhotos.length ? '$count ảnh chuyển khoản' : '$count ảnh đầu · Còn ${pendingPhotos.length - count} ảnh sau', 16, chatInk, FontWeight.w700)),
          if (read && count <= 4) pause,
        ]),
        gap(6),
        receiptTiles(group),
        if (!read && receipts['scanQuestion'] == null) ...[
          gap(12),
          txt(count == 1 ? 'Khoản này dùng cho việc gì vậy?' : 'Bạn nhắn một lượt nhé, ví dụ “${scanNumbers[0]} tiền nhà, ${scanNumbers[1]} cà phê”.', 16, chatInk),
        ],
        if (!read || count > 4) ...[
          gap(8),
          Wrap(spacing: 8, crossAxisAlignment: WrapCrossAlignment.center, children: [
            if (!read && canRead)
              FilledButton.icon(
                onPressed: busy ? null : () => run(() => visionEnabled ? startScanChat(retry: true) : enableVision()),
                icon: const Icon(LucideIcons.scanText, size: 19),
                label: const Text('Cho Cú đọc ảnh'),
              )
            else if (!read && !canRead)
              TextButton(onPressed: composerFocus.requestFocus, child: Text(count == 1 ? 'Trả lời' : 'Trả lời cả nhóm')),
            pause,
          ]),
        ],
      ]),
    );
  }
}
