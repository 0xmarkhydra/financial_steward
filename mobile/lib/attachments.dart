part of 'main.dart';

typedef ChatFile = ({String name, String text, Uint8List? image});

// Queue and retry keep the sanitized upload. Original bytes stay on this device.
final _photoOriginals = Expando<Uint8List>();
final _photoUploads = Expando<List<Uint8List>>();
final _cachedPhotoMessages = Expando<String>();

Uint8List? encodeChatJpeg((Uint8List, int, int, int) input) {
  final (rgba, width, height, limit) = input;
  final image = img.Image.fromBytes(width: width, height: height, bytes: rgba.buffer,
      bytesOffset: rgba.offsetInBytes, numChannels: 4);
  // JPEG has no transparency; without this, clear areas turn black.
  for (final p in image) {
    if (p.a == 255) continue;
    final a = p.a / 255;
    p.setRgb(p.r + 255 * (1 - a), p.g + 255 * (1 - a), p.b + 255 * (1 - a));
  }
  for (final quality in [82, 68]) {
    final data = img.encodeJpg(image, quality: quality);
    if (data.length <= limit) return data;
  }
  return null;
}

Future<void> _compareFromLibrary(BuildContext context, FutureOr<bool> Function() current) async {
  final file = await ImagePicker().pickImage(source: ImageSource.gallery, requestFullMetadata: false);
  if (file == null || !context.mounted) return;
  const maxBytes = 10 << 20;
  final bytes = await file.length() <= maxBytes ? await file.readAsBytes() : null;
  if (!await current() || !context.mounted || ModalRoute.of(context)?.isCurrent != true) return;
  if (bytes == null || bytes.length > maxBytes) {
    throw tr('Chọn ảnh tối đa 10 MB.', 'Choose a photo up to 10 MB.', '请选择不超过 10 MB 的照片。', 'Выберите фото до 10 МБ.');
  }
  if (bytes.isEmpty) throw const FormatException();
  final image = MemoryImage(bytes);
  try {
    await Navigator.of(context).push(MaterialPageRoute<void>(
      fullscreenDialog: true,
      builder: (_) => _ChatPhotoViewer([
        Image(image: image, fit: BoxFit.contain, errorBuilder: (_, _, _) =>
            Center(child: Text(_comparisonError(), style: const TextStyle(color: Colors.white)))),
      ], 0, title: tr('Ảnh đối chiếu', 'Comparison photo', '对照照片', 'Фото для сверки')),
    ));
  } finally {
    await image.evict();
  }
}

String _comparisonError() => tr('Không mở được ảnh. Chọn ảnh khác nhé.', 'Can’t open this photo. Try another.', '无法打开照片，请换一张。', 'Не удалось открыть фото. Выберите другое.');

class _ChatPhotoViewer extends StatefulWidget {
  const _ChatPhotoViewer(this.photos, this.initial, {this.compare = false, this.title});
  final List<Widget> photos;
  final int initial;
  final bool compare;
  final String? title;

  @override
  State<_ChatPhotoViewer> createState() => _ChatPhotoViewerState();
}

class _ChatPhotoViewerState extends State<_ChatPhotoViewer> {
  late int index = widget.initial;
  late final pages = PageController(initialPage: index);
  final zoom = TransformationController();
  bool zoomed = false;
  bool picking = false;
  String? pickError;
  Offset tap = Offset.zero;

  @override
  void initState() {
    super.initState();
    zoom.addListener(() {
      final enlarged = zoom.value.getMaxScaleOnAxis() > 1.001;
      if (zoomed != enlarged) setState(() => zoomed = enlarged);
    });
  }

  @override
  void dispose() {
    pages.dispose();
    zoom.dispose();
    super.dispose();
  }

  void toggleZoom(Offset point) {
    zoom.value = zoomed ? Matrix4.identity() : (Matrix4.diagonal3Values(2.5, 2.5, 1)
      ..setTranslationRaw(-1.5 * point.dx, -1.5 * point.dy, 0));
  }

  void turn(int delta) {
    zoom.value = Matrix4.identity();
    pages.animateToPage(index + delta, duration: const Duration(milliseconds: 220), curve: Curves.easeOut);
  }

  Future<void> comparePhoto() async {
    setState(() { picking = true; pickError = null; });
    try {
      await _compareFromLibrary(context, () => mounted);
    } catch (e) {
      pickError = e is String ? e : _comparisonError();
    } finally {
      if (mounted) setState(() => picking = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final count = widget.photos.length;
    Widget control(IconData icon, String label, VoidCallback? action) => IconButton(
      tooltip: label, onPressed: action, color: Colors.white, disabledColor: Colors.white30,
      constraints: const BoxConstraints.tightFor(width: 48, height: 48), icon: Icon(icon),
    );
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle.light,
      child: Material(
        color: Colors.black,
        child: SafeArea(child: LayoutBuilder(builder: (context, box) => Column(children: [
          Row(children: [
            control(LucideIcons.x, tr('Đóng', 'Close', '关闭', 'Закрыть'), () => Navigator.pop(context)),
            if (count > 1) control(LucideIcons.chevronLeft, tr('Ảnh trước', 'Previous photo', '上一张', 'Предыдущее фото'), index > 0 ? () => turn(-1) : null),
            Expanded(child: Semantics(liveRegion: true, child: Text(
              widget.title ?? '${tr("Ảnh", "Photo", "照片", "Фото")} ${index + 1} / $count',
              textAlign: TextAlign.center,
              style: const TextStyle(color: Colors.white, fontSize: 17, fontWeight: FontWeight.w600),
            ))),
            if (count > 1) control(LucideIcons.chevronRight, tr('Ảnh sau', 'Next photo', '下一张', 'Следующее фото'), index < count - 1 ? () => turn(1) : null),
            control(zoomed ? LucideIcons.minus : LucideIcons.plus,
              zoomed ? tr('Thu nhỏ', 'Zoom out', '缩小', 'Уменьшить') : tr('Phóng to', 'Zoom in', '放大', 'Увеличить'),
              () => toggleZoom(Offset(box.maxWidth / 2, (box.maxHeight - (widget.compare ? 96 : 48)) / 2))),
          ]),
          Expanded(child: GestureDetector(
            onDoubleTapDown: (details) => tap = details.localPosition,
            onDoubleTap: () => toggleZoom(tap),
            child: InteractiveViewer(
              transformationController: zoom, maxScale: 6,
              child: PageView(
                controller: pages,
                physics: zoomed ? const NeverScrollableScrollPhysics() : null,
                onPageChanged: (i) => setState(() => index = i),
                children: widget.photos,
              ),
            ),
          )),
          if (pickError case final error?)
            Semantics(liveRegion: true, child: Text(error, textAlign: TextAlign.center, style: const TextStyle(color: Colors.white))),
          if (widget.compare)
            TextButton.icon(
              onPressed: picking ? null : comparePhoto,
              style: TextButton.styleFrom(foregroundColor: Colors.white, disabledForegroundColor: Colors.white60),
              icon: const Icon(LucideIcons.image),
              label: Text(tr('Đối chiếu trong thư viện', 'Compare with library photo', '从相册选择照片对照', 'Сверить с фото из галереи')),
            ),
        ]))),
      ),
    );
  }
}

extension Attachments on Home {
  void viewChatPhotos(List<Widget> photos, int initial, {bool compare = false}) {
    if (!mounted || !active || deviceLocked || obscured || hide || initial < 0 || initial >= photos.length) return;
    composerFocus.unfocus();
    Navigator.of(page).push(MaterialPageRoute<void>(
      fullscreenDialog: true, builder: (_) => _ChatPhotoViewer(photos, initial, compare: compare),
    ));
  }

  void _viewImages(List<Uint8List> images, int initial, {bool compare = false}) {
    final id = _cachedPhotoMessages[images], owner = b.userId, thread = conversationId;
    Widget full(Uint8List bytes) => Image.memory(bytes, fit: BoxFit.contain,
      errorBuilder: (_, _, _) => Center(child: Text(tr('Không mở được ảnh', 'Photo unavailable', '无法打开照片', 'Фото недоступно'),
        style: const TextStyle(color: Colors.white))));
    viewChatPhotos([
      for (final (i, bytes) in images.indexed)
        if (id == null) full(bytes)
        else Builder(builder: (_) => FutureBuilder<List<Uint8List>>(
          future: restoreReceiptImages(owner, thread, id, images, only: i),
          builder: (_, snapshot) => full(snapshot.data?[i] ?? bytes),
        )),
    ], initial, compare: compare);
  }

  void _viewAttachedPhoto(int index) => _viewImages(
    chatFiles.map((file) => file.image).whereType<Uint8List>().map((image) => _photoOriginals[image] ?? image).toList(),
    chatFiles.take(index).where((file) => file.image != null).length,
  );

  String queueLabel(int index) {
    final item = queuedMessages._items[index];
    final photos = item.files.where((f) => f.image != null).length;
    return [if (photos > 0) '$photos ảnh', if (item.text.isNotEmpty) item.text].join(' · ');
  }

  void fileMenu() {
    composerFocus.unfocus();
    final generation = b.sessionGeneration, epoch = aiEpoch;
    bool current() =>
        mounted && active && tab == 2 && !deviceLocked && !obscured &&
        generation == b.sessionGeneration && epoch == aiEpoch;
    VoidCallback? pending;
    void pick(VoidCallback open) {
      if (!current()) return;
      if (kIsWeb) {
        open();
      } else {
        pending = open;
      }
    }

    sheet(tr('Thêm vào trò chuyện', 'Add to chat', '添加到聊天', 'Добавить в чат'), [
      action(
        tr('Chọn ảnh', 'Choose photos', '选择照片', 'Выбрать фото'),
        LucideIcons.image,
        () => pick(() => readFile(null, true)),
      ),
      action(
        tr('Dán ảnh', 'Paste image', '粘贴图片', 'Вставить фото'),
        LucideIcons.clipboardPaste,
        () => pick(() => readFile(clipboardImage)),
      ),
      action(
        tr('Chọn tệp', 'Choose file', '选择文件', 'Выбрать файл'),
        LucideIcons.paperclip,
        () => pick(() => readFile()),
        'Excel, CSV, PDF, Word, TXT · 10 MB · Email ngân hàng (.eml) · 1 MB',
      ),
      // Bank emails and transfer screenshots are read as đồng only.
      if (!b.demo && !hasCents)
        action(tr('Dán email ngân hàng', 'Paste bank email', '粘贴银行邮件', 'Вставить письмо банка'), LucideIcons.clipboardPaste,
            () => pick(bankEmailSheet), tr('Đọc trên máy · Không truy cập hộp thư', 'On device · No inbox access', '本地读取 · 不访问邮箱', 'На устройстве · Без доступа к почте')),
      if (b.supportsPhotoScan && !b.demo && !hasCents)
        action(
          receipts['cursor'] == null
              ? tr('Nhận diện ảnh thanh toán', 'Scan payment photos', '识别付款截图', 'Сканировать платежи')
              : tr('Quét lại ảnh hôm nay', 'Rescan today’s photos', '重新扫描今天的照片', 'Повторить сканирование за сегодня'),
          LucideIcons.scanText,
          receipts['cursor'] == null ? photoSettings : reviewToday,
          tr('Đọc ảnh chụp màn hình ngay trên máy', 'Read screenshots on device', '在设备上读取截图', 'Снимки обрабатываются на устройстве'),
        ),
      action(tr('Thêm giao dịch', 'Add transaction', '添加交易', 'Добавить операцию'), LucideIcons.plus, () => startEntry(b.today)),
    ]).then((_) async {
      if (pending == null) return;
      await WidgetsBinding.instance.endOfFrame;
      if (current()) pending!();
    });
  }

  Future<void> waitForFileReturn() async {
    if (!mounted || !obscured && !deviceLocked) return;
    final wait = fileReturn ??= Completer<void>();
    await wait.future.timeout(const Duration(minutes: 2), onTimeout: () {});
    if (fileReturn == wait) fileReturn = null;
  }

  Future<void> readFile([
    Future<Uint8List?> Function()? paste,
    bool imageOnly = false,
  ]) async {
    if (loadingFile || dictating || deviceLocked || obscured) return;
    final generation = b.sessionGeneration, epoch = aiEpoch;
    bool current() =>
        mounted &&
        generation == b.sessionGeneration &&
        epoch == aiEpoch &&
        active &&
        tab == 2 &&
        !deviceLocked &&
        !obscured;
    Future<bool> ready() async {
      await waitForFileReturn();
      return current();
    }

    update(() => loadingFile = true);
    try {
      const maxSize = 10 << 20;
      const allowed = [
        'eml',
        'pdf',
        'docx',
        'xlsx',
        'csv',
        'tsv',
        'txt',
        'md',
      ];
      final before = chatFiles.toList();
      final selected = before.map((f) => f.image).whereType<Uint8List>();
      const maxPhotos = 8;
      final slots = maxPhotos - selected.length;
      const limitError = 'Mỗi lượt gửi tối đa $maxPhotos ảnh.';
      if ((imageOnly || paste != null) && slots <= 0) throw limitError;
      final List<XFile> picked;
      if (paste != null) {
        final data = await paste();
        if (data == null) throw 'Không tìm thấy ảnh. Sao chép ảnh rồi thử lại.';
        picked = [XFile.fromData(data, name: 'Ảnh đã dán.png')];
      } else if (imageOnly) {
        // The multi-photo picker does not accept a limit of one.
        final single = slots == 1
            ? await ImagePicker().pickImage(source: ImageSource.gallery, requestFullMetadata: false)
            : null;
        picked = slots == 1 ? [if (single != null) single] : await ImagePicker().pickMultiImage(
          limit: slots,
          requestFullMetadata: false,
        );
        if (picked.isEmpty) return;
      } else {
        final f = await openFile(
          acceptedTypeGroups: const [
            XTypeGroup(
              label: 'Tài liệu và email ngân hàng',
              extensions: allowed,
              mimeTypes: ['message/rfc822'],
              uniformTypeIdentifiers: [
                'public.email-message',
                'com.apple.mail.email',
                'com.adobe.pdf',
                'org.openxmlformats.wordprocessingml.document',
                'org.openxmlformats.spreadsheetml.sheet',
                'public.text',
                'public.comma-separated-values-text',
              ],
            ),
          ],
        );
        if (f == null) return;
        picked = [f];
      }
      final name = paste == null ? picked.first.name : 'Ảnh đã dán.png';
      final ext = name.split('.').last.toLowerCase();
      if (!imageOnly && paste == null && !allowed.contains(ext)) {
        throw 'Chọn PDF, DOCX, XLSX, CSV, TXT hoặc EML. Để gửi ảnh, dùng Chọn ảnh.';
      }
      Future<Uint8List> read(XFile file) async {
        if (await file.length() > maxSize) throw 'Tệp vượt quá 10 MB.';
        final bytes = await file.readAsBytes();
        if (bytes.isEmpty || bytes.length > maxSize) {
          throw 'Chọn tệp có dữ liệu, tối đa 10 MB.';
        }
        return bytes;
      }

      if (imageOnly || paste != null) {
        if (picked.length > slots) throw limitError;
        final originals = [for (final image in selected) _photoOriginals[image] ?? image];
        for (final file in picked) {
          originals.add(await read(file));
          if (!await ready()) return;
        }
        final uploads = await chatUploads(originals);
        if (!await ready() || !listEquals(before, chatFiles)) return;
        for (final (i, image) in uploads.indexed) {
          _photoOriginals[image] = originals[i];
        }
        var i = 0;
        final files = [
          for (final file in chatFiles)
            file.image == null ? file : (name: file.name, text: file.text, image: uploads[i++]),
          for (final file in picked)
            (name: paste == null ? file.name : name, text: '[Ảnh đính kèm]', image: uploads[i++]),
        ];
        if (documentText(files).runes.length > 24000) {
          throw 'Hãy rút gọn tài liệu trước khi thêm ảnh.';
        }
        selectFiles(files);
        return;
      }
      if (ext == 'eml') {
        if (hasCents) throw 'Cú mới đọc được email ngân hàng bằng VND. Hãy dùng tệp sao kê CSV hoặc Excel.';
        if (await picked.single.length() > 1 << 20) throw 'Email vượt quá 1 MB. Hãy dán thông báo giao dịch.';
        final notice = await readBankEmail(await read(picked.single), b.today);
        if (!await ready()) return;
        if (notice == null) throw 'Chưa đọc được một giao dịch VND rõ ràng. Thử dán phần chữ từ email ngân hàng.';
        update(() => loadingFile = false);
        bankEmailSheet(initial: notice);
        return;
      }
      final bytes = await read(picked.single);
      final content =
          (ext == 'pdf'
                  ? await extractLocal(
                    bytes,
                    true,
                  ).timeout(const Duration(seconds: 45))
                  : await compute(readOffice, (ext, bytes)))
              .replaceAll('\x00', '')
              .trim();
      if (!await ready()) return;
      if (content.isEmpty && ext != 'pdf') throw 'Tệp không có nội dung để phân tích.';
      if (content.isEmpty)
        throw !kIsWeb && defaultTargetPlatform == TargetPlatform.android
            ? 'PDF cần Android 15 trở lên và có văn bản. Bạn có thể gửi ảnh từng trang.'
            : 'Không đọc được chữ. Thử PDF văn bản không khóa, tối đa 100 trang.';
      final file = (
        name: name,
        text: String.fromCharCodes(content.runes.take(24000)),
        image: null,
      );
      final table = ['xlsx', 'csv', 'tsv'].contains(ext);
      final multiSheet = ext == 'xlsx' && RegExp(r'\nsheet[0-9]+\n').hasMatch(content);
      if (!multiSheet && content.runes.length <= 24000 &&
          documentText([...chatFiles, file]).runes.length <= 24000) {
        selectFiles([...chatFiles, file]);
        return;
      }
      final available =
          24000 -
          documentText([
            ...chatFiles,
            (name: name, text: '', image: null),
          ]).runes.length;
      if (available < 2000)
        throw 'Đã đạt giới hạn nội dung. Gỡ tệp cũ rồi thử lại.';
      if (content.runes.length > 500000)
        throw 'Hãy chia tệp thành các bảng nhỏ hơn trước khi gửi.';
      final parts = table ? tableParts(content, available, excel: ext == 'xlsx') : <String>[];
      final chars = table ? const <int>[] : content.runes.toList();
      for (var i = 0; i < chars.length;) {
        var end = math.min(i + available, chars.length);
        if (end < chars.length) {
          final line = chars.lastIndexOf(10, end - 1);
          if (line > i) end = line + 1;
        }
        parts.add(String.fromCharCodes(chars.getRange(i, end)));
        i = end;
      }
      String preview(String part) {
        final rows = part.split('\n');
        final first = table ? rows.skip(ext == 'xlsx' ? 2 : 1).firstOrNull : null;
        return String.fromCharCodes((first ?? part).trim().runes.take(64));
      }
      await sheet(name, [
        txt(
          'Chọn phần cần gửi cho Cú. Chỉ phần bạn chọn được phân tích.',
          14,
          muted,
        ),
        if (ext == 'pdf')
          txt('PDF dài có thể chỉ đọc được các trang đầu.', 13, muted),
        for (final (i, part) in parts.indexed)
          action(
            'Phần ${i + 1}/${parts.length}${ext == 'xlsx' ? ' · ${part.split('\n').first}' : ''}',
            LucideIcons.stickyNote,
            () {
              if (current())
                selectFiles([
                  ...chatFiles,
                  (name: 'Phần ${i + 1} · $name', text: part, image: null),
                ]);
            },
            preview(part),
          ),
      ]);
    } catch (e) {
      if (await ready() && mounted)
        ScaffoldMessenger.of(page).showSnackBar(
          SnackBar(
            content: Text(
              e is String
                  ? e
                  : paste != null
                  ? 'Không dán được ảnh. Thử chọn ảnh trong thư viện.'
                  : 'Không đọc được tệp. Kiểm tra định dạng hoặc mật khẩu.',
            ),
          ),
        );
    } finally {
      if (mounted) update(() => loadingFile = false);
      if (!aiBusy) resumeQueue();
    }
  }

  Future<List<Uint8List>> chatUploads(List<Uint8List> photos) async {
    var remaining = 2500 * 1024;
    final result = <Uint8List>[];
    for (final photo in photos) {
      final upload = await chatImage(photo, remaining ~/ (photos.length - result.length));
      remaining -= upload.length;
      result.add(upload);
    }
    return result;
  }

  // PNG keeps text sharp; larger screens become JPEG instead of losing resolution.
  Future<Uint8List> chatImage(Uint8List bytes, int remaining) async {
    for (final edge in [1600, 1120, 800]) {
      final codec = await ui.instantiateImageCodecWithSize(
        await ui.ImmutableBuffer.fromUint8List(bytes),
        getTargetSize: (w, h) {
          if (w * h > 50000000) throw 'Ảnh quá lớn. Hãy cắt bớt ảnh.';
          final scale = math.min(1.0, edge / math.max(w, h));
          return ui.TargetImageSize(
            width: math.max(1, (w * scale).round()),
            height: math.max(1, (h * scale).round()),
          );
        },
      );
      try {
        final frame = await codec.getNextFrame();
        try {
          final data = await frame.image.toByteData(
            format: ui.ImageByteFormat.png,
          );
          if (data != null && data.lengthInBytes <= remaining)
            return Uint8List.sublistView(data);
          final raw = await frame.image.toByteData();
          if (raw != null) {
            final jpeg = await compute(encodeChatJpeg, (
              Uint8List.sublistView(raw), frame.image.width, frame.image.height, remaining));
            if (jpeg != null) return jpeg;
          }
        } finally {
          frame.image.dispose();
        }
      } finally {
        codec.dispose();
      }
    }
    throw 'Tổng dung lượng ảnh quá lớn. Hãy gửi từng ảnh.';
  }

  Future<void> reviewFile(ChatFile file, {int? index}) async {
    final epoch = aiEpoch, generation = b.sessionGeneration;
    var edited = file.text;
    List<ChatFile> selection() {
      final files = chatFiles.toList();
      final updated = (name: file.name, text: edited.trim(), image: file.image);
      if (index == null) {
        files.add(updated);
      } else {
        files[index] = updated;
      }
      return files;
    }

    composerFocus.unfocus();
    await sheet(file.name, [
      txt(
        'Chỉ phần bên dưới được gửi cho AI khi bạn gửi tin nhắn. Tệp gốc ở lại trên máy.',
        14,
        muted,
      ),

      gap(),
      StatefulBuilder(
        builder:
            (context, refresh) => Column(
              children: [
                TextFormField(
                  initialValue: edited,
                  minLines: 3,
                  maxLines: 7,
                  maxLength: 24000,
                  onChanged: (s) => refresh(() => edited = s),
                  decoration: const InputDecoration(
                    labelText: 'Nội dung gửi kèm',
                    hintText: 'Nhập hoặc dán phần chữ muốn chia sẻ',
                  ),
                ),
                gap(),
                if (edited.trim().isEmpty ||
                    documentText(selection()).runes.length > 24000)
                  txt(
                    edited.trim().isEmpty
                        ? 'Nhập nội dung để gửi.'
                        : 'Tổng nội dung các tệp tối đa 24.000 ký tự.',
                    13,
                    muted,
                  )
                else
                  button(index == null ? 'Dùng để phân tích' : 'Cập nhật', () {
                    if (edited.trim().isEmpty ||
                        documentText(selection()).runes.length > 24000 ||
                        generation != b.sessionGeneration ||
                        epoch != aiEpoch ||
                        deviceLocked ||
                        obscured)
                      return;
                    close();
                    selectFiles(selection());
                  }),
              ],
            ),
      ),
    ]);
  }

  String documentText(List<ChatFile> files) =>
      files.length == 1
          ? files.first.text
          : [
            for (final (i, f) in files.indexed) 'Tệp ${i + 1}:\n${f.text}',
          ].join('\n\n');

  void selectFiles(List<ChatFile> files) {
    update(() {
      clearEntry();
      chatFiles.addAll(files);
    });
    composerFocus.unfocus();
  }

  bool get photosOnly => chatFiles.isNotEmpty && chatFiles.every((f) => f.image != null);

  String get recordPhoto => tr('Ghi sổ giao dịch trong ảnh.', 'Record these transactions', '保存这些交易', 'Запиши расходы');

  Widget photoStrip() => Padding(
    padding: const EdgeInsets.fromLTRB(16, 0, 16, 6),
    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Row(children: [
        Expanded(child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(children: [
            for (final (i, file) in chatFiles.indexed)
              Container(
                margin: const EdgeInsets.only(right: 8),
                padding: const EdgeInsets.all(3),
                decoration: BoxDecoration(
                  border: Border.all(color: chatLine),
                  borderRadius: BorderRadius.circular(16),
                ),
                child: Row(children: [
                  Semantics(
                    button: true,
                    label: '${tr("Xem ảnh", "Preview photo", "预览图片", "Просмотр фото")} ${i + 1}',
                    child: InkWell(
                      onTap: () => _viewAttachedPhoto(i),
                      child: ClipRRect(
                        borderRadius: BorderRadius.circular(12),
                        child: Image.memory(file.image!, width: 52, height: 52, fit: BoxFit.cover, cacheWidth: 192),
                      ),
                    ),
                  ),
                  IconButton(
                    tooltip: tr('Gỡ ảnh', 'Remove photo', '移除图片', 'Убрать фото'),
                    constraints: const BoxConstraints.tightFor(width: 48, height: 48),
                    onPressed: () => selectFiles(chatFiles.toList()..removeAt(i)),
                    icon: Icon(LucideIcons.x, color: chatMuted, size: 19),
                  ),
                ]),
              ),
          ]),
        )),
      ]),
    ]),
  );

  Widget sentPhotoGrid(List<Uint8List> images) => LayoutBuilder(
    builder: (_, constraints) {
      final width = math.min(constraints.maxWidth, 220.0);
      final side = images.length == 1 ? width : (width - 4) / 2;
      return SizedBox(
        width: width,
        child: Wrap(spacing: 4, runSpacing: 4, children: [
          for (final (i, bytes) in images.indexed)
            Semantics(
              button: true,
              label: '${tr("Xem ảnh", "Preview photo", "预览图片", "Просмотр фото")} ${i + 1}',
              child: GestureDetector(
                onTap: () => _viewImages(images, i, compare: b.supportsPhotoScan),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(12),
                  child: Stack(children: [
                    Image.memory(bytes, width: side, height: side,
                      cacheWidth: images.length == 1 ? 640 : 320, fit: BoxFit.cover,
                      excludeFromSemantics: true),
                    if (images.length > 1) Positioned(top: 5, left: 5, child: ExcludeSemantics(
                      child: CircleAvatar(radius: 12, backgroundColor: Colors.black87,
                        child: Text('${i + 1}', style: const TextStyle(color: Colors.white, fontSize: 13, fontWeight: FontWeight.bold))),
                    )),
                  ]),
                ),
              ),
            ),
        ]),
      );
    },
  );

  Widget documentWelcome() => Center(
    child: SingleChildScrollView(
      padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 6),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(LucideIcons.lightbulb, size: 19, color: green),
              const SizedBox(width: 6),
              Flexible(
                child: txt('Bạn muốn Cú làm gì?', 18, chatInk, FontWeight.w700),
              ),
            ],
          ),
          gap(10),
          Wrap(
            alignment: WrapAlignment.center,
            spacing: 8,
            children: [
              for (final label in [
                if (chatFiles.length > 1) 'So sánh các tệp',
                'Tổng hợp chi tiêu',
                'Tìm khoản bất thường',
              ])
                ActionChip(
                  avatar: Icon(
                    label == 'So sánh các tệp'
                        ? LucideIcons.arrowLeftRight
                        : LucideIcons.arrowUpLeft,
                    size: 16,
                  ),
                  label: Text(label),
                  onPressed: () {
                    message.text = label;
                    composerFocus.requestFocus();
                  },
                ),
            ],
          ),
        ],
      ),
    ),
  );

  Widget fileRow(int i, {bool inSheet = false}) {
    final count = chatFiles.length;
    final f = chatFiles[i];
    final ext = f.name.split('.').last.toLowerCase();
    final (icon, color) = switch (ext) {
      'xlsx' || 'csv' || 'tsv' => (LucideIcons.table2, incomeColor),
      'pdf' => (LucideIcons.fileText, red),
      _ => (LucideIcons.fileText, green),
    };
    return Row(
      children: [
        Expanded(
          child: TextButton(
            style: TextButton.styleFrom(
              padding: const EdgeInsets.only(left: 14),
              minimumSize: const Size(48, 48),
            ),
            onPressed:
                aiBusy
                    ? null
                    : () {
                      if (inSheet) close();
                      if (f.image != null) {
                        _viewAttachedPhoto(i);
                      } else {
                        reviewFile(f, index: i);
                      }
                    },
            child: Row(
              children: [
                if (f.image != null)
                  ClipRRect(
                    borderRadius: BorderRadius.circular(8),
                    child: Image.memory(
                      f.image!,
                      width: 36,
                      height: 36,
                      fit: BoxFit.cover,
                    ),
                  )
                else
                  Icon(icon, size: 21, color: color),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    '${count > 1 ? "${i + 1}. " : ""}${f.name}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(fontSize: 14, color: chatInk),
                  ),
                ),
              ],
            ),
          ),
        ),
        IconButton(
          tooltip: 'Ngừng phân tích tệp',
          icon: Icon(LucideIcons.x, color: chatMuted, size: 19),
          onPressed:
              aiBusy
                  ? null
                  : () {
                    if (inSheet) close();
                    selectFiles(chatFiles.toList()..removeAt(i));
                  },
        ),
      ],
    );
  }

  Widget fileStrip(bool compact) {
    if (loadingFile)
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
        child: Align(alignment: Alignment.centerLeft, child: owlPulse('Đang đọc tệp trên máy…', writing: true)),
      );
    if (chatFiles.isEmpty) return const SizedBox.shrink();
    if (photosOnly) return photoStrip();
    final count = chatFiles.length;
    final table = count == 1 && RegExp(r'\.(xlsx|csv|tsv)$', caseSensitive: false).hasMatch(chatFiles.single.name);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14),
      child: Column(
        children: [
          if (!compact || chatFiles.any((f) => f.image != null)) ...[
            Text(
              table ? 'Phân tích gửi bảng cho AI. Ghi mới chỉ gửi các dòng mới đủ rõ.' : 'Mỗi câu hỏi gửi kèm ảnh và chữ đã chọn cho AI.',
              textAlign: TextAlign.center,
              style: TextStyle(color: chatMuted, fontSize: 12, height: 1.4),
            ),
            gap(8),
          ],
          if (!compact)
            ValueListenableBuilder<TextEditingValue>(
              valueListenable: message,
              builder:
                  (_, value, child) =>
                      value.text.trim().isEmpty
                          ? child!
                          : const SizedBox.shrink(),
              child: Row(
                children: [
                  Expanded(
                    child: TextButton.icon(
                      icon: table ? null : const Icon(LucideIcons.textSearch, size: 18),
                      label: const Text('Phân tích'),
                      onPressed:
                          aiBusy
                              ? null
                              : () => ask(
                                'Phân tích nội dung. Nếu có giao dịch, liệt kê ngày, mục đích, số tiền và tổng thu chi. Không ghi sổ.',
                              ),
                    ),
                  ),
                  if (table)
                    Expanded(
                      child: TextButton(
                        onPressed: aiBusy ? null : () => ask('Đối chiếu sao kê với sổ'),
                        child: const Text('Đối chiếu'),
                      ),
                    ),
                  Expanded(
                    child: FilledButton.icon(
                      icon: table ? null : const Icon(LucideIcons.table2, size: 18),
                      label: Text(table ? 'Ghi mới' : 'Ghi sổ'),
                      onPressed:
                          aiBusy
                              ? null
                              : () => ask(table ? 'Chỉ ghi dòng mới' : 'Ghi sổ các giao dịch trong tệp.'),
                    ),
                  ),
                ],
              ),
            ),
          box(
            Row(
              children: [
                Expanded(
                  child:
                      count > (compact ? 1 : 2)
                          ? TextButton.icon(
                            onPressed:
                                aiBusy
                                    ? null
                                    : () {
                                      composerFocus.unfocus();
                                      sheet('Tệp đang phân tích', [
                                        for (var i = 0; i < count; i++)
                                          fileRow(i, inSheet: true),
                                      ]);
                                    },
                            icon: const Icon(LucideIcons.files),
                            label: Text('$count tệp đang chọn'),
                          )
                          : Column(
                            children: [
                              for (var i = 0; i < count; i++) fileRow(i),
                            ],
                          ),
                ),
                SizedBox(
                  height: 28,
                  child: VerticalDivider(width: 1, color: chatLine),
                ),
                IconButton(
                  tooltip: 'Thêm tệp để so sánh',
                  icon: Icon(LucideIcons.filePlus, color: green, size: 21),
                  onPressed: aiBusy ? null : fileMenu,
                ),
              ],
            ),
            pad: 0,
          ),
        ],
      ),
    );
  }
}
