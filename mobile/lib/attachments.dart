part of 'main.dart';

typedef ChatFile = ({String name, String text, bool image});

extension Attachments on Home {
  void fileMenu() {
    composerFocus.unfocus();
    sheet('Thêm vào trò chuyện', [
      action(
        'Phân tích tệp với Cú',
        Icons.attach_file,
        () => readFile(),
        'Ảnh, PDF, Word, Excel, CSV, TXT · tối đa 10 MB/tệp',
      ),
      action(
        'Dán ảnh',
        Icons.content_paste_rounded,
        () => readFile(clipboardImage),
      ),
      action('Thêm giao dịch', Icons.add, () => startEntry(b.today)),
    ]);
  }

  Future<void> readFile([Future<Uint8List?> Function()? paste]) async {
    if (loadingFile || aiBusy || dictating || deviceLocked || obscured) return;
    final generation = b.sessionGeneration, epoch = aiEpoch;
    bool current() =>
        mounted &&
        generation == b.sessionGeneration &&
        epoch == aiEpoch &&
        active &&
        tab == 2 &&
        !deviceLocked &&
        !obscured;
    update(() => loadingFile = true);
    try {
      const maxSize = 10 << 20;
      const images = ['jpg', 'jpeg', 'png', 'webp', 'heic', 'heif'];
      const allowed = [
        ...images,
        'pdf',
        'docx',
        'xlsx',
        'csv',
        'tsv',
        'txt',
        'md',
      ];
      String name = 'Ảnh đã dán.png', ext = 'png';
      Uint8List bytes;
      if (paste != null) {
        final data = await paste();
        if (data == null) throw 'Không tìm thấy ảnh. Sao chép ảnh rồi thử lại.';
        bytes = data;
      } else {
        final f = await openFile(
          acceptedTypeGroups: const [
            XTypeGroup(
              label: 'Ảnh và tài liệu',
              extensions: allowed,
              uniformTypeIdentifiers: [
                'public.image',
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
        name = f.name;
        ext = name.split('.').last.toLowerCase();
        if (!allowed.contains(ext))
          throw 'Hãy chọn ảnh, PDF, DOCX, XLSX, CSV hoặc TXT.';
        if (await f.length() > maxSize) throw 'Tệp vượt quá 10 MB.';
        bytes = await f.readAsBytes();
      }
      if (bytes.isEmpty || bytes.length > maxSize)
        throw 'Chọn tệp có dữ liệu, tối đa 10 MB.';
      final image = images.contains(ext);
      final content =
          (image || ext == 'pdf'
                  ? await extractLocal(
                    bytes,
                    !image,
                  ).timeout(const Duration(seconds: 45))
                  : await compute(readOffice, (ext, bytes)))
              .replaceAll('\x00', '')
              .trim();
      if (!current()) return;
      if (content.isEmpty)
        throw 'Không đọc được chữ. Thử ảnh rõ hơn hoặc PDF văn bản không khóa, tối đa 100 trang.';
      final receipt =
          image
              ? transferDraft(content, b.today, useFallbackDate: false)
              : null;
      final text =
          image
              ? (receipt == null
                  ? ''
                  : 'Giao dịch${receipt["date"] == null ? "" : " ngày ${localDate(receipt["date"])}"} · ${money(receipt["amount"])}')
              : String.fromCharCodes(content.runes.take(24000));
      final file = (name: name, text: text, image: image);
      if (!image &&
          content.runes.length <= 24000 &&
          documentText([...chatFiles, file]).runes.length <= 24000) {
        selectFiles([...chatFiles, file]);
        return;
      }
      await reviewFile(
        file,
        local: image ? content : null,
        cut: !image && content.runes.length > 24000,
      );
    } catch (e) {
      if (current())
        ScaffoldMessenger.of(page).showSnackBar(
          SnackBar(
            content: Text(
              e is String
                  ? e
                  : paste != null
                  ? 'Không dán được ảnh. Thử chọn ảnh từ tệp.'
                  : 'Không đọc được tệp. Kiểm tra định dạng hoặc mật khẩu.',
            ),
          ),
        );
    } finally {
      if (mounted) update(() => loadingFile = false);
    }
  }

  Future<void> reviewFile(
    ChatFile file, {
    int? index,
    String? local,
    bool cut = false,
  }) async {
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
      if (local != null) ...[
        txt('Chữ nhận diện trên máy · không gửi tự động', 13, muted),
        gap(6),
        ConstrainedBox(
          constraints: const BoxConstraints(maxHeight: 105),
          child: SingleChildScrollView(child: SelectableText(local)),
        ),
        gap(),
      ],
      txt(
        'Chỉ phần bên dưới được gửi cho AI khi bạn gửi tin nhắn. Tệp gốc ở lại trên máy.',
        14,
        muted,
      ),
      if (cut)
        txt('Chỉ lấy 24.000 ký tự đầu. Kiểm tra trước khi gửi.', 13, red),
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
                        ? 'Chọn phần chữ ở trên rồi dán vào ô này.'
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
                        obscured ||
                        aiBusy)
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

  Widget documentWelcome() => LayoutBuilder(
    builder: (context, size) {
      final multiple = chatFiles.length > 1;
      final compact = size.maxHeight < 390;
      Widget suggestions({bool inSheet = false}) => box(
        Column(
          children: [
            for (final (i, (icon, label))
                in [
                  (Icons.notes_rounded, 'Tóm tắt ý chính'),
                  (Icons.manage_search_rounded, 'Tìm điểm bất thường'),
                  multiple
                      ? (Icons.compare_arrows_rounded, 'So sánh các tệp')
                      : (Icons.table_chart_outlined, 'Lập bảng số liệu'),
                ].indexed) ...[
              if (i > 0) Divider(height: 1, color: chatLine, indent: 50),
              ListTile(
                contentPadding: const EdgeInsets.symmetric(horizontal: 16),
                minTileHeight: compact ? 48 : 52,
                horizontalTitleGap: 12,
                minLeadingWidth: 22,
                leading: Icon(icon, size: 22, color: green),
                title: txt(label, 15, chatInk, FontWeight.w500),
                trailing: Icon(
                  Icons.north_west_rounded,
                  size: 17,
                  color: chatMuted,
                ),
                onTap: () {
                  if (inSheet) close();
                  final draft = message.text.trim();
                  final text = draft.isEmpty ? label : '$draft · $label';
                  message.value = TextEditingValue(
                    text: text,
                    selection: TextSelection.collapsed(offset: text.length),
                  );
                  composerFocus.requestFocus();
                },
              ),
            ],
          ],
        ),
        pad: 0,
      );
      if (size.maxHeight < 215) {
        return Center(
          child: TextButton.icon(
            icon: const Icon(Icons.lightbulb_outline),
            onPressed: () {
              composerFocus.unfocus();
              sheet('Gợi ý phân tích', [suggestions(inSheet: true)]);
            },
            label: const Text('Xem gợi ý phân tích'),
          ),
        );
      }
      return Center(
        child: SingleChildScrollView(
          keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 400),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (!compact) ...[
                  Image.asset(
                    'assets/cu-fly.png',
                    height: (size.maxHeight * .20).clamp(84, 128),
                    excludeFromSemantics: true,
                  ),
                  gap(12),
                ],
                Text(
                  multiple
                      ? 'Cùng Cú so sánh tài liệu'
                      : 'Cùng Cú đọc tài liệu',
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontSize: 22,
                    fontWeight: FontWeight.w700,
                    letterSpacing: -.6,
                    color: chatInk,
                  ),
                ),
                if (!compact) ...[
                  gap(6),
                  Text(
                    'Chọn gợi ý hoặc đặt câu hỏi của bạn.',
                    textAlign: TextAlign.center,
                    style: TextStyle(color: chatMuted, fontSize: 14),
                  ),
                ],
                gap(compact ? 8 : 24),
                suggestions(),
              ],
            ),
          ),
        ),
      );
    },
  );

  Widget fileRow(int i, {bool inSheet = false}) {
    final count = chatFiles.length;
    final f = chatFiles[i];
    final ext = f.name.split('.').last.toLowerCase();
    final (icon, color) = switch (ext) {
      'xlsx' || 'csv' || 'tsv' => (Icons.table_chart_rounded, incomeColor),
      'pdf' => (Icons.picture_as_pdf_rounded, red),
      _ => (f.image ? Icons.image_outlined : Icons.description_rounded, green),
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
                      reviewFile(f, index: i);
                    },
            child: Row(
              children: [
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
          icon: Icon(Icons.close_rounded, color: chatMuted, size: 19),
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
      return const LinearProgressIndicator(
        semanticsLabel: 'Đang đọc tệp trên máy',
      );
    if (chatFiles.isEmpty) return const SizedBox.shrink();
    final count = chatFiles.length;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 14),
      child: Column(
        children: [
          if (!compact) ...[
            Text(
              'Mỗi câu hỏi gửi kèm phần chữ trong tệp. Cú không ghi sổ.',
              textAlign: TextAlign.center,
              style: TextStyle(color: chatMuted, fontSize: 12, height: 1.4),
            ),
            gap(8),
          ],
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
                            icon: const Icon(Icons.file_copy_outlined),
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
                  icon: Icon(Icons.note_add_outlined, color: green, size: 21),
                  onPressed: aiBusy ? null : () => readFile(),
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
