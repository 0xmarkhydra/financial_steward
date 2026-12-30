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

Future<List?>? _cleanup;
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
  Future<void> keepTransferPhoto(String asset, int? bubble, String owner, Object? thread, Object? message) async {
    final generation = b.sessionGeneration;
    final line = bubble != null && bubble < chat.length ? chat[bubble] : null;
    final image = await thumbnail(asset);
    if (image == null || !mounted || !b.isReminderSession(generation, owner)) return;
    if (line != null && bubble! < chat.length && chat[bubble] == line) {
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
  bool get scanPaused => receipts['paused'] == true ||
      (receipts['scanThread'] is String &&
          (receipts['scanThread'] as String).isNotEmpty &&
          receipts['scanThread'] != conversationId);

  Future<void> stopVision() => saveQueue({...receipts, 'visionProvider':null, 'scanIds':null,
    'scanThread':null, 'scanMessage':null, 'scanQuestion':null, 'pending':pendingPhotos.where((e) => e['vision'] != true).toList()});

  List<J> get scanGroup {
    final ids = receipts['scanIds'] as List?;
    final items = pendingPhotos.whereType<J>().where((e) => !visionEnabled || e['asset'] is String).toList();
    if (ids == null) return items.take(8).toList();
    final byId = {for (final item in items) item['id']:item};
    return [for (final id in ids) if (byId[id] case final item?) item];
  }

  Future<Uint8List?> receiptImage(String asset) async {
    try {
      return await _photos.invokeMethod<Uint8List>('receiptImage',photoArgs(asset));
    } on MissingPluginException {
      // ponytail: build 34 exposes only the system preview; newer builds return a full-frame JPEG.
      return thumbnail(asset);
    }
  }

  Future<void> startScanChat({bool retry = false}) async {
    final owner = b.userId, generation = b.sessionGeneration;
    final prefs = await SharedPreferences.getInstance();
    if (!mounted || !active || hide || !visionEnabled || scanPaused || receipts['cursor'] == null || !b.isReminderSession(generation, owner) ||
        prefs.getString('cu.aiSharing.v1.${b.apiUrl}.$owner') != receipts['visionProvider'] ||
        scanGroup.isEmpty || (!retry && (receipts['scanIds'] != null ||
        DateTime.now().hour < 8 || DateTime.now().hour >= 22 || composerFocus.hasFocus)) ||
        deviceLocked || obscured || aiBusy || loadingFile || viewingHistory || dictating ||
        message.text.isNotEmpty || chatFiles.isNotEmpty || entryDay != null ||
        entryScope != null || pendingExpenses != null || queuedMessages.isNotEmpty) return;
    ask('[Ảnh] Đối chiếu nhóm ảnh chuyển khoản với sổ.', autoScan:true);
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
    for (final (i, row) in rows.indexed) {
      final item = group[sources[i] - 1];
      done.add(item['id']);
      if (item['asset'] is! String) continue;
      saved.add({'asset':item['asset'], 'id':ids[i], 'date':row['date'], 'amount':row['amount'],
        'type':row['type'] ?? 'transfer', 'thread':receipts['scanThread'], 'message':receipts['scanMessage'],
        'position':sources[i]-1, 'count':group.length});
    }
    final remaining = pendingPhotos.where((item) => !done.contains(item['id'])).toList();
    await saveQueue({...receipts, 'pending':remaining, 'savedAssets':saved,
      'scanIds':null, 'scanThread':null, 'scanMessage':null, 'scanQuestion':null});
    if (remaining.isEmpty && mounted) await cleanSavedPhotos(refresh:false, automatic:true);
  }

  Future<bool> verifiedCopy(J row) async {
    if (row['thread'] is! String || row['message'] is! String || !b.supportsChatPhotos) return false;
    try {
      final images = await b.chatPhotos.read(b.userId, row['thread'], row['message']);
      if (images.length != row['count']) return false;
      final copy = images[row['position']];
      final original = await _photos.invokeMethod<Uint8List>('receiptImage', photoArgs(row['asset']));
      return copy.isNotEmpty && listEquals(copy, original);
    } catch (_) { return false; }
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
    if (todayOnly) update(() => photoStatus = null);
    final owner = b.userId, generation = b.sessionGeneration, epoch = aiEpoch;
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
      if (b.androidPhotos && state['reviewToday'] == true) todayOnly = true;
      if (pendingPhotos.length != (state['pending'] as List? ?? []).length ||
          (receipts['cursor'] == null) != (state['cursor'] == null)) {
        update(() => receipts = state);
      } else {
        receipts = state;
      }
      var scanned = 0, unreadable = 0, unmatched = 0, duplicate = 0;
      final newKeys = <String>{};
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
        final texts = batch['texts'] as List;
        final reviewed = Set<String>.from(state['reviewedAssets'] ?? []);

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
            queue.add({'id':'photo-${id()}', 'asset':asset, 'vision':true, 'date':iso(created)});
            continue;
          }
          final draft = transferDraft(
            text,
            DateTime(created.year, created.month, created.day),
            asset: image['asset'],
          );
          if (draft == null) {
            if (image['asset'] case final String asset when text.trim().isNotEmpty) reviewed.add(asset);
            unmatched++;
            continue;
          }
          reviewed.remove(image['asset']);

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
          if (b.androidPhotos && batch['more'] != true) 'reviewToday': false,
          'unavailable': unavailable.toList(),
          'cursor': todayOnly ? oldCursor : math.max(oldCursor!, cursor),
          if (!todayOnly) 'retryFrom': batch['more'] == true && !recovering
              ? retryFrom ?? previousRetry : retryFrom,
          'enabledAt': state['enabledAt'] ?? oldCursor,
          'limited': limited,
          if (!b.androidPhotos) 'reviewedAssets': reviewed.skip(math.max(0, reviewed.length - 500)).toList(),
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
        if (photoTask != null && current()) update(() => photoTask = 'Đã đọc $scanned ảnh…');
        if (recovering || batch['more'] != true) {
          if (backlog.isEmpty) break;
          recovering = true;
        }
      }
      if (current() && state['cursor'] != null) {
        final before = savedPhotos.length;
        if (!todayOnly && !visionEnabled) await recordPhotos();
        if (!retry && !todayOnly && current() && (scanned == 0 || state['enabledAt'] is num)) {
          photoRetry = Timer(const Duration(seconds: 3), () {
            if (current()) unawaited(scanPhotos(retry: true));
          });
        }
        if (!current() || epoch != aiEpoch || viewingHistory) return;
        final recorded = savedPhotos.length - before;
        if (!todayOnly && newKeys.isEmpty && recorded <= 0) return;
        final summary = [
          if (newKeys.isNotEmpty) 'Cú vừa đọc ${newKeys.length} ảnh giao dịch mới.'
          else if (todayOnly) 'Không tìm thấy giao dịch mới trong ảnh hôm nay.',
          if (recorded > 0) 'Đã ghi $recorded khoản. Bạn kiểm tra xong thì có thể xóa ảnh đã ghi sổ nhé.',
        ].join('\n');
        update(() {
          aiGeneration = generation;
          if (tab != 2) unreadCu = true;
          photoStatus = todayOnly && state['limited'] == true ? 'Cú chỉ được xem một số ảnh. Bạn có thể cấp thêm quyền trong Cài đặt.' : null;
          if (!visionEnabled || newKeys.isEmpty) tell(summary);
        });
      }
    } catch (_) {
      if (current() && todayOnly && epoch == aiEpoch) {
        update(() => tell('Cú chưa đọc được ảnh. Bạn kiểm tra quyền xem ảnh nhé.'));
      }
    } finally {
      scanning = false;
      if (current() && visionEnabled) unawaited(startScanChat());
      // Pending photos stay disabled during a scan; always enable them again.
      if (mounted) update(() {});
    }
  }

  Future<void> recordPhotos() async {
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() =>
        mounted &&
        active &&
        !deviceLocked &&
        !obscured &&
        b.isReminderSession(generation, owner);
    bool matches(J? row, J draft) => row != null &&
        row['type'] == 'expense' && row['cardId'] == null &&
        const ['id','date','amount','category'].every((key) => row[key] == draft[key]);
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
    final saved = {for (final t in b.items('transactions'))
      if (ids.contains(t['id'])) t['id']: t};
    final fresh = <J>[], done = <J>[];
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
      final shown = {for (final e in fresh) if (e['asset'] case final String asset) e['id']: await thumbnail(asset)};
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
            if (aiMessages.length > 10) aiMessages.removeRange(0, aiMessages.length - 10);
          });
        }
        for (final (i, draft) in fresh.indexed) {
          if (draft['asset'] case final String asset) {
            await keepTransferPhoto(asset, null, owner, result['conversationId'], turns[2 * i]['messageId']);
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
          final rows = {for (final t in b.items('transactions'))
            if (ids.contains(t['id'])) t['id']: t};
          if (b.revision <= revision ||
              [...done, ...fresh].any((e) => !matches(rows[e['id']], e))) {
            throw const FormatException();
          }
        } catch (_) {
          if (current()) update(() => error =
              'Chưa xác minh được khoản chi. Cú giữ ảnh để đối chiếu khi mở lại.');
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
      'savedAssets': [...savedPhotos, for (final e in done)
        if (e['asset'] != null) {
          'asset':e['asset'], 'id':e['id'], 'date':e['date'],
          'amount':e['amount'], 'type':'expense',
        }],
    });
    if (!current() || b.revision != savedRevision) return;
    if (fresh.isNotEmpty) celebrate();
    await cleanSavedPhotos(refresh: false, automatic: true);
  }

  Future<bool> confirmPhotoDeletion(
    Iterable<String> assets, {
    bool recorded = false,
  }) async {
    final owner = b.userId, generation = b.sessionGeneration;
    final ids = assets.toSet(), revision = b.revision, reviewed = receipts;
    bool safe() =>
        mounted && active && (!recorded || revision == b.revision) &&
        !deviceLocked &&
        !obscured &&
        b.isReminderSession(generation, owner) &&
        (recorded || !scanning && receipts == reviewed && !savedPhotos.any((e) => ids.contains(e['asset']))) &&
        !(receipts['unavailable'] as List? ?? []).any(ids.contains) &&
        !pendingPhotos.any((e) => ids.contains(e['asset']));
    if (ids.isEmpty || !safe() || b.androidPhotos && receipts['tree'] == null) return false;
    final ok = await showDialog<bool>(
      context: page,
      builder:
          (context) => AlertDialog(
            title: Text('Xóa ${ids.length} ảnh khỏi thư viện?'),
            content: Text(
              b.androidPhotos
                  ? '${recorded ? "Giao dịch đã được ghi sổ. " : ""}Android sẽ hỏi trước khi chuyển ảnh vào thùng rác. Ảnh có thể bị xóa trên các thiết bị đồng bộ.'
                  : '${recorded ? "Giao dịch đã được ghi sổ. " : ""}Ảnh sẽ chuyển vào “Đã xóa gần đây”. Nếu dùng Ảnh iCloud, ảnh cũng bị xóa trên các thiết bị đồng bộ.',
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(context, false),
                child: const Text('Giữ ảnh'),
              ),
              TextButton(
                onPressed: () => Navigator.pop(context, true),
                child: const Text(
                  'Xóa ảnh',
                  style: TextStyle(color: Colors.red),
                ),
              ),
            ],
          ),
    );
    if (ok != true || !safe()) return false;
    if (recorded) {
      await b.reload();
      if (!safe()) return false;
    }
    requestingPhotos = true;
    try {
      return await _photos.invokeMethod<bool>('delete', photoArgs(ids.toList())) == true;
    } finally {
      requestingPhotos = false;
    }
  }

  Future<void> deleteRecorded(List items) async {
    final ids = items.map((e) => e['asset']).whereType<String>().toSet().toList();
    if (ids.isEmpty) return;
    final owner = b.userId, generation = b.sessionGeneration;
    final revision = b.revision;
    var deleted = false;
    if (!deviceLocked && !obscured) {
      try {
        deleted = await confirmPhotoDeletion(ids, recorded: true);
      } on PlatformException {
        // Photos can reject deletion independently of ledger sync.
      } catch (_) {
        if (mounted && b.isReminderSession(generation, owner)) {
          update(() => error = 'Chưa kiểm tra được sổ. Ảnh vẫn được giữ lại.');
        }
        return;
      }
    }
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    if (!deleted && revision != b.revision) {
      update(() => error = 'Sổ đã thay đổi. Cú giữ ảnh để bạn đối chiếu lại.');
      return;
    }
    final reviewed = ids.toSet();
    await saveQueue({...receipts, 'savedAssets':[
      for (final e in savedPhotos)
        if (!reviewed.contains(e['asset'])) e
        else if (!deleted) {...e, 'kept':true},
    ]});
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    final notice = [
      'Đã ghi sổ ${items.length} giao dịch.',
      if (deleted)
        'Đã chuyển ${ids.length} ảnh vào ${b.androidPhotos ? 'thùng rác' : '“Đã xóa gần đây”'}.'
      else
        'Chưa xóa ${ids.length} ảnh. Ảnh vẫn trong thư viện.',
      if (pendingPhotos.isNotEmpty)
        'Còn ${pendingPhotos.length} ảnh chờ xử lý, Cú giữ lại.',
    ].join(' ');
    update(() => tell(notice));
    if (tab != 2 && !deviceLocked && !obscured) {
      ScaffoldMessenger.of(page).showSnackBar(SnackBar(content: Text(notice)));
    }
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
        else if (photoReady case final open?)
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

  void cleanPhotos() {
    if (tab != 2) go(2);
    unawaited(runPhotoJob('Đang tìm ảnh chụp màn hình…', cleanScreens));
  }

  Future<void> enableVision() async {
    final owner = b.userId, generation = b.sessionGeneration;
    final prefs = await SharedPreferences.getInstance();
    if (!mounted || !b.isReminderSession(generation, owner)) return;
    final provider = prefs.getString('cu.aiSharing.v1.${b.apiUrl}.$owner') ?? await aiSharing(settings:true);
    if (provider == null || !mounted || !b.isReminderSession(generation, owner)) return;
    final ok = await showDialog<bool>(context:page, builder:(c) => AlertDialog(
      scrollable: true,
      title:const Text('Tự gửi ảnh giao dịch?'),
      content:Text('Cú sẽ gửi toàn bộ ảnh chuyển khoản đang chờ và ảnh mới được nhận diện đến $provider, kể cả thông tin ngân hàng trên ảnh. Bộ lọc có thể chọn nhầm. Bạn có thể tắt bất kỳ lúc nào.'),
      actions:[TextButton(onPressed:()=>Navigator.pop(c,false),child:const Text('Để sau')),
        FilledButton(onPressed:()=>Navigator.pop(c,true),child:const Text('Bật gửi tự động'))]));
    if (ok != true || !mounted || !b.isReminderSession(generation, owner)) return;
    await saveQueue({...receipts,'visionProvider':provider, 'paused':false});
    if (mounted && b.isReminderSession(generation,owner)) unawaited(startScanChat(retry: true));
  }

  void photoSettings() => sheet(b.androidPhotos ? 'Ảnh trên Android' : 'Ảnh trên iPhone', [
    txt(
      'Khi mở ứng dụng, Cú lọc ảnh giao dịch trên máy. Bật gửi tự động để Cú đọc cả nhóm trong chat từ 8h đến 22h. Luôn hỏi trước khi xóa ảnh.',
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
      () async {
        var review = false;
        await run(() async {
        final generation = b.sessionGeneration, owner = b.userId;
        final enable = receipts['cursor'] == null;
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
          if (b.androidPhotos) ...{'tree': tree, 'reviewToday': enable},
          if (!enable) ...{'visionProvider':null, 'scanIds':null, 'scanThread':null, 'scanMessage':null, 'scanQuestion':null,
            'pending':pendingPhotos.where((e) => e['vision'] != true).toList()},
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
      },
    ),
    if (receipts['cursor'] != null)
      action(
        'Quét lại ảnh hôm nay',
        LucideIcons.refreshCw,
        reviewToday,
        'Chỉ thêm bản nháp chưa thấy. Không tự ghi hoặc xóa ảnh.',
      ),
    if (savedPhotos.isNotEmpty && (!b.androidPhotos || receipts['tree'] != null))
      action('Dọn ${savedPhotos.length} ảnh đã ghi', LucideIcons.trash2,
          () => run(() => cleanSavedPhotos()), 'Đối chiếu lại với sổ trước khi hỏi xóa.'),
    if (photoStatus == null && receipts['report'] is String) txt(receipts['report'], 13, muted),
    if ((receipts['recipientHistory'] as Map?)?.isNotEmpty == true)
      action('Quên gợi ý theo người nhận', LucideIcons.eraser,
        () => run(() => saveQueue({...receipts, 'recipientHistory': {}, 'recipientSecret': b.requestKey()})),
        'Chỉ xóa trí nhớ trên máy này. Giữ nguyên giao dịch trong sổ.'),
  ]);

  Future<void> cleanScreens(bool Function() stopped) async {
    final owner = b.userId, generation = b.sessionGeneration;
    // Build 34 cannot cancel this search, so a second tap joins the running one.
    final items = await (_cleanup ??= _photos.invokeListMethod('cleanup', photoArgs()).whenComplete(() => _cleanup = null));
    if (stopped() || !mounted || !b.isReminderSession(generation, owner) || deviceLocked) {
      return;
    }
    if (items == null) throw 'Hãy cấp lại quyền đọc ảnh.';
    final protected = {
      ...?receipts['unavailable'] as List?,
      for (final e in pendingPhotos) e['asset'],
      for (final e in savedPhotos) e['asset'],
    };
    final cutoff = receipts['cursor'] == null ? null : receipts['retryFrom'] ?? receipts['cursor'];
    // A cursor only proves that visible assets were queried, not that this
    // asset was accessible. Do not preselect newly granted or unscanned photos.
    final enabledAt = receipts['enabledAt'] as num?;
    final reviewed = Set<String>.from(receipts['reviewedAssets'] ?? []);
    final rows = items.where((e) => !protected.contains(e['id']) &&
        (cutoff == null || e['date'] is num && e['date'] > 0 && e['date'] <= cutoff) &&
        (b.androidPhotos || enabledAt == null || e['date'] is num && e['date'] <= enabledAt ||
            reviewed.contains(e['id']))).toList();
    final selected = rows.map((e) => e['id'] as String).toSet();
    void open() => unawaited(sheet('Dọn ảnh', [
      txt(
        rows.isEmpty
            ? 'Không có ảnh màn hình cần dọn.'
            : b.androidPhotos ? 'Có thể gồm ảnh yêu thích. Bỏ chọn ảnh cần giữ trước khi chuyển vào thùng rác.'
            : 'Đã chọn cả ảnh mới và ảnh yêu thích. Bỏ chọn ảnh cần giữ. Xóa sẽ đồng bộ nếu dùng Ảnh iCloud.',
        14,
        muted,
      ),
      if (items.length > rows.length) txt(
        'Đã giữ lại ${items.length - rows.length} ảnh chưa quét xong, đang chờ hoặc đã lưu riêng.',
        14,
        muted,
      ),
      if (rows.isNotEmpty)
        StatefulBuilder(
          builder:
              (context, refresh) => Column(
                children: [
                  CheckboxListTile(
                    title: Text('Tất cả ${rows.length} ảnh'),
                    value: selected.length == rows.length,
                    onChanged:
                        (all) => refresh(() {
                          selected.clear();
                          if (all == true)
                            selected.addAll(rows.map((e) => e['id'] as String));
                        }),
                  ),
                  SizedBox(
                    height: MediaQuery.sizeOf(context).height * 0.42,
                    child: ListView.builder(
                      itemCount: rows.length,
                      itemBuilder: (context, index) {
                        final item = rows[index];
                        final String asset = item['id'];
                        return ListTile(
                          leading: SizedBox(
                            width: 48,
                            child: receiptPreview(asset, width: 144),
                          ),
                          title: Text(
                            item['name'],
                            overflow: TextOverflow.ellipsis,
                          ),
                          subtitle: Text(
                            iso(
                              DateTime.fromMillisecondsSinceEpoch(
                                (item['date'] * 1000).round(),
                              ),
                            ),
                          ),
                          onTap:
                              () => showDialog<void>(
                                context: context,
                                builder:
                                    (_) => Dialog(
                                      child: InteractiveViewer(
                                        child: receiptPreview(asset),
                                      ),
                                    ),
                              ),
                          trailing: Checkbox(
                            value: selected.contains(asset),
                            onChanged:
                                (v) => refresh(() {
                                  if (v == true) {
                                    selected.add(asset);
                                  } else {
                                    selected.remove(asset);
                                  }
                                }),
                          ),
                        );
                      },
                    ),
                  ),
                  if (selected.isNotEmpty)
                    button('Xóa ${selected.length} ảnh đã chọn', () async {
                      if (!b.isReminderSession(generation, owner) ||
                          deviceLocked) {
                        return;
                      }
                      close();
                      try {
                        final ok = await confirmPhotoDeletion(selected);
                        if (mounted && b.isReminderSession(generation, owner)) {
                          ScaffoldMessenger.of(page).showSnackBar(
                            SnackBar(
                              content: Text(
                                ok == true
                                    ? b.androidPhotos ? 'Đã chuyển ảnh vào thùng rác.' : 'Đã chuyển ảnh vào Đã xóa gần đây.'
                                    : 'Chưa xóa ảnh.',
                              ),
                            ),
                          );
                        }
                      } on PlatformException {
                        update(() => error = 'Không xóa được ảnh.');
                      }
                    }),
                ],
              ),
        ),
    ]));
    // Never cover what the user moved on to while the search was running.
    if (tab == 2 && ModalRoute.of(page)?.isCurrent == true && MediaQuery.viewInsetsOf(page).bottom == 0) {
      open();
    } else {
      update(() {
        photoStatus = rows.isEmpty ? 'Không có ảnh màn hình cần dọn.' : 'Tìm thấy ${rows.length} ảnh có thể dọn.';
        photoReady = rows.isEmpty ? null : () {
          if (!deviceLocked && b.isReminderSession(generation, owner)) open();
        };
      });
    }
  }

  List<J> get savedPhotos => (receipts['savedAssets'] as List? ?? []).whereType<J>().toList();

  Future<void> dismissPhoto(J item, {J? result}) async {
    final pending = pendingPhotos.where((e) => e['id'] != item['id']).toList();
    final changed = scanGroup.any((e) => e['id'] == item['id']);
    final record = result?['record'];
    final row = record is J ? record['personal'] ?? record : null;
    final saved = savedPhotos;
    if (item['asset'] != null && row is J && row['id'] is String) {
      saved.add({
        'asset':item['asset'], 'id':row['id'], 'date':item['date'],
        'amount':item['amount'], 'type':row['type'] ?? 'transfer',
      });
    }
    final history = Map<String, dynamic>.from(receipts['recipientHistory'] ?? {});
    if (item['recipient'] case final String key when row is J && row['type'] == 'expense' && row['id'] is String) {
      history[key] = [row['id'], ...List.from(history[key] ?? []).where((id) => id != row['id']).take(7)];
      if (history.length > 500) history.remove(history.keys.first);
    }
    await saveQueue({...receipts, if (changed) ...{'scanIds':null, 'scanQuestion':null, 'scanThread':null, 'scanMessage':null},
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

  Future<void> cleanSavedPhotos({bool refresh = true, bool automatic = false}) async {
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() => mounted && active && !deviceLocked && !obscured &&
        b.isReminderSession(generation, owner);
    if (!current()) return;
    if (b.androidPhotos && receipts['tree'] == null) return;
    if (refresh) await b.reload();
    if (!current()) return;
    final saved = savedPhotos;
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
    };
    final blocked = {for (final e in saved) if (!matches.contains((e['id'],e['date'],e['type'],e['amount']))) e['asset']};
    final verified = saved.where((e) => !blocked.contains(e['asset']) &&
        matches.contains((e['id'],e['date'],e['type'],e['amount']))).toList();
    final revision = b.revision;
    if (verified.length != saved.length) {
      await saveQueue({...receipts, 'savedAssets':verified});
    }
    if (!current() || b.revision != revision) return;
    if (verified.length != saved.length) {
      update(() => tell('Cú giữ lại ${saved.length - verified.length} ảnh không còn khớp với sổ.'));
    }
    final review = automatic ? verified.where((e) => e['kept'] != true).toList() : verified;
    final safe = <J>[];
    for (final item in review) {
      if (!current() || revision != b.revision) return;
      if (!item.containsKey('thread') || await verifiedCopy(item)) safe.add(item);
    }
    if (!current() || revision != b.revision) return;
    if (safe.length != review.length) update(() => tell('Chưa xác minh được bản sao trong chat. Cú giữ ảnh gốc.'));
    if (safe.isNotEmpty) await deleteRecorded(safe);
  }

  Widget receiptPreview(String asset, {int? width}) => FutureBuilder<Uint8List?>(
    future: thumbnail(asset),
    builder:
        (_, snapshot) =>
            snapshot.data == null
                ? const Icon(LucideIcons.image)
                : Image.memory(snapshot.data!, gaplessPlayback: true, cacheWidth: width),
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
      check(r, amount);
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

  Widget photoButton(String asset, String tooltip) => IconButton(
    tooltip: tooltip,
    onPressed: () => showDialog<void>(
      context: page,
      builder: (_) => Dialog(child: InteractiveViewer(child: receiptPreview(asset))),
    ),
    icon: SizedBox(width: 36, height: 48, child: receiptPreview(asset)),
  );

  Widget photoQuestion() {
    final group = scanGroup;
    if (group.isEmpty) return const SizedBox.shrink();
    if (scanPaused) {
      return TextButton.icon(
        icon: const Icon(LucideIcons.image, size: 18),
        label: Text('Tiếp tục với ${pendingPhotos.length} ảnh chuyển khoản'),
        onPressed: busy ? null : () => run(() => saveQueue({...receipts,
          'paused': false,
          if (receipts['scanThread'] != null) 'scanThread': conversationId,
        })),
      );
    }
    final count = group.length;
    final read = visionEnabled && receipts['scanThread'] != null && receipts['scanIds'] != null;
    return Material(
      key: const ValueKey('pending-photo-group'),
      color: dark ? const Color(0xff192a4b) : const Color(0xfff4f7fb),
      borderRadius: BorderRadius.circular(18),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 14, 14, 6),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          txt(count == pendingPhotos.length ? '$count ảnh chuyển khoản' : '$count ảnh đầu · Còn ${pendingPhotos.length - count} ảnh sau', 16, chatInk, FontWeight.w700),
          gap(4),
          for (final (index, item) in group.indexed) ...[
            if (index > 0) Divider(height: 1, color: chatLine),
            Row(children: [
              CircleAvatar(
                radius: 13,
                backgroundColor: dark ? const Color(0xff443774) : const Color(0xffe8e2ff),
                child: txt('${index + 1}', 14, dark ? Colors.white : const Color(0xff4d2eb7), FontWeight.w700),
              ),
              if (item['asset'] case final String asset)
                photoButton(asset, 'Xem ảnh ${index + 1}')
              else
                const SizedBox(width: 12),
              Expanded(child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 8),
                child: Wrap(alignment: WrapAlignment.spaceBetween, spacing: 6, crossAxisAlignment: WrapCrossAlignment.center, children: [
                  if (item['amount'] is int) txt(money(item['amount']), 16, chatInk, FontWeight.w700),
                  txt([dm(DateTime.parse(item['date'])), if (item['time'] != null) item['time']].join(' · '), 13, chatMuted),
                ]),
              )),
            ]),
          ],
          gap(4),
          if (!read && receipts['scanQuestion'] == null) txt(count == 1 ? 'Khoản này dùng cho việc gì vậy?' : 'Những khoản này dùng cho việc gì? Bạn kể một lượt nhé.', 15, chatInk),
          if (count > 1 && !read && !visionEnabled && receipts['cursor'] != null)
            txt('Ví dụ: “1 tiền nhà, 2 cà phê”. Ảnh vẫn trên máy.', 13, chatMuted),
          Wrap(spacing: 6, crossAxisAlignment: WrapCrossAlignment.center, children: [
            if (receipts['cursor'] != null && !read && group.every((e) => e['asset'] is String))
              FilledButton(
                onPressed: busy ? null : () => run(() => visionEnabled ? startScanChat(retry: true) : enableVision()),
                child: const Text('Cho Cú đọc ảnh'),
              )
            else
              FilledButton(
                onPressed: busy ? null : () => composerFocus.requestFocus(),
                child: Text(count == 1 ? 'Trả lời' : 'Trả lời cả nhóm'),
              ),
            TextButton(
              onPressed: busy ? null : () => run(() => saveQueue({...receipts, 'paused': true})),
              child: const Text('Để sau'),
            ),
          ]),
        ]),
      ),
    );
  }
}
