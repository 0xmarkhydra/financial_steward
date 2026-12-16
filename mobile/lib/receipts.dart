part of 'main.dart';

const _photos = MethodChannel('cloud.financialsteward.app/receipts');
const _vault = FlutterSecureStorage(
  iOptions: IOSOptions(
    accessibility: KeychainAccessibility.unlocked_this_device,
  ),
);

J? transferDraft(String text, DateTime today) {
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
  s = s.replaceAll(RegExp(r'\s+'), ' ');
  if (!RegExp(
        r'(chuyen (khoan|tien)|giao dich|nhan tien) thanh cong|transfer successful',
      ).hasMatch(s) ||
      RegExp(r'khong thanh cong|that bai|dang xu ly|pending').hasMatch(s)) {
    return null;
  }
  final m = RegExp(
    r'(?:^|[ :+-])(\d{1,3}(?:[., ]\d{3})+|\d{1,12})\s*(?:vnd|₫|d)(?![a-z])',
  ).firstMatch(s);
  if (m == null) return null;
  final amount = int.tryParse(m[1]!.replaceAll(RegExp(r'\D'), ''));
  if (amount == null || amount < 1 || amount > 999999999999) return null;
  var date = today;
  final d = RegExp(r'(\d{1,2})[/-](\d{1,2})[/-](20\d\d)').firstMatch(s);
  if (d != null) {
    date = DateTime(int.parse(d[3]!), int.parse(d[2]!), int.parse(d[1]!));
    if (date.month != int.parse(d[2]!) || date.day != int.parse(d[1]!)) {
      return null;
    }
  }
  final ref =
      RegExp(
        r'(?:ma giao dich|ma gd|so tham chieu|transaction id)\s*:?\s*([a-z0-9-]{6,40})',
      ).firstMatch(s)?[1];
  return {
    'key': [iso(date), amount, ref ?? s.hashCode].join(':'),
    'amount': amount,
    'date': iso(date),
    'income': s.contains('nhan tien thanh cong'),
  };
}

extension Receipts on Home {
  String receiptKey(String owner) => 'receipts.${b.apiUrl}.$owner';
  List get pendingPhotos => receipts['pending'] ?? [];
  Future<void> saveQueue(J state) async {
    final owner = b.userId, generation = b.sessionGeneration;
    await _vault.write(key: receiptKey(owner), value: jsonEncode(state));
    if (b.isReminderSession(generation, owner)) update(() => receipts = state);
  }

  Future<void> scanPhotos() async {
    if (!b.supportsNotifications ||
        b.demo ||
        !active ||
        deviceLocked ||
        obscured ||
        scanning ||
        b.userId.isEmpty) {
      return;
    }
    scanning = true;
    final owner = b.userId, generation = b.sessionGeneration;
    bool current() =>
        mounted &&
        active &&
        !deviceLocked &&
        !obscured &&
        b.isReminderSession(generation, owner);
    try {
      final stored = await _vault.read(key: receiptKey(owner));
      if (!current() || stored == null) return;
      final state = jsonDecode(stored) as J;
      update(() => receipts = state);
      if (state['cursor'] == null) return;
      final batch = await _photos.invokeMapMethod<String, dynamic>(
        'scan',
        state['cursor'],
      );
      if (!current() || receipts != state) return;
      if (batch == null) {
        await saveQueue({...state, 'cursor': null});
        update(
          () => error = 'Đã dừng quét. Hãy cấp lại quyền Ảnh để tiếp tục.',
        );
        return;
      }
      final queue = [...pendingPhotos],
          seen = List<String>.from(state['seen'] ?? []);
      for (final text in batch['texts']) {
        final draft = transferDraft(text, b.today);
        if (draft == null ||
            seen.contains(draft['key']) ||
            queue.any((e) => e['key'] == draft['key'])) {
          continue;
        }
        seen.add(draft['key']);
        queue.add({...draft, 'id': 'photo-${id()}-${queue.length}'});
      }
      await saveQueue({
        'pending': queue,
        'cursor': batch['cursor'],
        'seen': seen.reversed.take(100).toList().reversed.toList(),
      });
    } catch (_) {
      if (current()) {
        update(
          () =>
              error = 'Không đọc được ảnh trên iPhone. Thử lại trong Cài đặt.',
        );
      }
    } finally {
      scanning = false;
    }
  }

  void photoSettings() => sheet('Ảnh trên iPhone', [
    txt(
      'Cú chỉ đọc ảnh chụp màn hình mới khi mở ứng dụng. Ảnh và bản nháp ở trên iPhone. Chỉ giao dịch bạn bấm Lưu mới đồng bộ vào sổ.',
      14,
      muted,
    ),
    gap(),
    action(
      receipts['cursor'] == null
          ? 'Bật nhận diện chuyển khoản'
          : 'Tắt nhận diện chuyển khoản',
      Icons.document_scanner_outlined,
      () => run(() async {
        final generation = b.sessionGeneration, owner = b.userId;
        final enable = receipts['cursor'] == null;
        if (enable && await _photos.invokeMethod<bool>('enable') != true) {
          throw 'Hãy cho phép đọc ảnh trong Cài đặt iPhone.';
        }
        if (!b.isReminderSession(generation, owner)) return;
        await saveQueue({
          ...receipts,
          'cursor':
              enable ? DateTime.now().millisecondsSinceEpoch / 1000 : null,
        });
        if (mounted && b.isReminderSession(generation, owner)) {
          ScaffoldMessenger.of(page).showSnackBar(
            SnackBar(
              content: Text(
                enable
                    ? 'Đã bật. Ảnh chuyển khoản mới sẽ hiện trong chat.'
                    : 'Đã tắt nhận diện.',
              ),
            ),
          );
        }
      }),
    ),
    action(
      'Dọn ảnh chụp màn hình',
      Icons.cleaning_services_outlined,
      () => run(cleanScreens),
      'Kiểm tra 100 ảnh gần nhất, bỏ qua ảnh yêu thích',
    ),
  ]);

  Future<void> cleanScreens() async {
    final owner = b.userId, generation = b.sessionGeneration;
    final items = await _photos.invokeListMethod('cleanup');
    if (!mounted || !b.isReminderSession(generation, owner) || deviceLocked) {
      return;
    }
    if (items == null) throw 'Hãy cho phép dùng Ảnh trong Cài đặt iPhone.';
    final selected = <String>{};
    await sheet('Dọn ảnh', [
      txt(
        items.isEmpty
            ? 'Không thấy ảnh trùng hoặc ảnh trên 30 ngày.'
            : 'Chạm ảnh để xem lớn. Chỉ đánh dấu ảnh muốn xóa. Xóa trong Ảnh có thể đồng bộ qua iCloud.',
        14,
        muted,
      ),
      StatefulBuilder(
        builder:
            (context, refresh) => Column(
              children: [
                for (final item in items)
                  ListTile(
                    leading: Image.memory(item['image'], width: 48),
                    title: Text(
                      item['duplicate'] ? 'Bản trùng khớp' : 'Ảnh trên 30 ngày',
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
                              (ctx) => Dialog(
                                child: Stack(
                                  children: [
                                    InteractiveViewer(
                                      child: Image.memory(item['image']),
                                    ),
                                    Positioned(
                                      right: 0,
                                      child: IconButton.filled(
                                        tooltip: 'Đóng',
                                        icon: const Icon(Icons.close),
                                        onPressed: () => Navigator.pop(ctx),
                                      ),
                                    ),
                                  ],
                                ),
                              ),
                        ),
                    trailing: Checkbox(
                      value: selected.contains(item['id']),
                      onChanged:
                          (checked) => refresh(() {
                            if (checked == true) {
                              selected.add(item['id']);
                            } else {
                              selected.remove(item['id']);
                            }
                          }),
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
                      final ok = await _photos.invokeMethod<bool>(
                        'delete',
                        selected.toList(),
                      );
                      if (mounted && b.isReminderSession(generation, owner)) {
                        ScaffoldMessenger.of(page).showSnackBar(
                          SnackBar(
                            content: Text(
                              ok == true
                                  ? 'Đã chuyển ảnh vào Đã xóa gần đây.'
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
    ]);
  }

  Future<void> dismissPhoto(J item) => saveQueue({
    ...receipts,
    'pending': pendingPhotos.where((e) => e['id'] != item['id']).toList(),
  });

  Widget photoQuestion() {
    final J item = pendingPhotos.first;
    final date = DateTime.parse(item['date']);
    return box(
      Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          txt(
            'Ảnh trên iPhone · ${dm(date)} · ${pendingPhotos.length} chờ phân loại',
            12,
            muted,
          ),
          gap(6),
          txt(
            'Khoản ${cash(item['amount'])} này là gì?',
            18,
            ink,
            FontWeight.bold,
          ),
          gap(6),
          txt(
            'Chọn thu hoặc chi, ghi mục đích và kiểm tra số tiền trước khi lưu.',
            14,
            muted,
          ),
          Wrap(
            spacing: 8,
            children: [
              FilledButton(
                onPressed:
                    busy
                        ? null
                        : () => entry(
                          value: item['amount'],
                          income: item['income'],
                          date: date,
                          photo: item,
                        ),
                child: const Text('Phân loại'),
              ),
              TextButton(
                onPressed: busy ? null : () => run(() => dismissPhoto(item)),
                child: const Text('Bỏ qua'),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
