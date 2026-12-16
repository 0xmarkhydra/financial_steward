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
    composerFocus.requestFocus();
  }

  Widget documentWelcome() => Center(
    child: SingleChildScrollView(
      padding: const EdgeInsets.all(18),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          assistantAvatar(size: 58),
          gap(),
          txt(
            chatFiles.length == 1
                ? 'Bạn muốn tìm hiểu gì trong tệp?'
                : 'Bạn muốn so sánh các tệp thế nào?',
            20,
            chatInk,
            FontWeight.w700,
          ),
          gap(8),
          txt(
            'Cú chỉ phân tích, không ghi giao dịch. Mỗi lần gửi, AI sẽ nhận phần chữ của các tệp đang chọn. Chạm tên tệp để xem hoặc sửa.',
            14,
            chatMuted,
          ),
          gap(16),
          Wrap(
            spacing: 8,
            runSpacing: 6,
            children: [
              for (final suggestion in [
                'Tóm tắt ý chính',
                'Tìm điểm bất thường',
                if (chatFiles.length > 1)
                  'So sánh các tệp'
                else
                  'Lập bảng số liệu',
              ])
                ActionChip(
                  label: Text(suggestion),
                  onPressed: () {
                    final draft = message.text.trim();
                    message.value = TextEditingValue(
                      text: draft.isEmpty ? suggestion : '$draft · $suggestion',
                      selection: TextSelection.collapsed(
                        offset:
                            draft.isEmpty
                                ? suggestion.length
                                : draft.length + 3 + suggestion.length,
                      ),
                    );
                    composerFocus.requestFocus();
                  },
                ),
            ],
          ),
        ],
      ),
    ),
  );

  Widget fileStrip() {
    if (loadingFile)
      return const LinearProgressIndicator(
        semanticsLabel: 'Đang đọc tệp trên máy',
      );
    if (chatFiles.isEmpty) return const SizedBox.shrink();
    return SizedBox(
      height: 54,
      child: ListView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 12),
        children: [
          for (final (i, f) in chatFiles.indexed)
            Padding(
              padding: const EdgeInsets.only(right: 6),
              child: InputChip(
                avatar: Icon(
                  f.image ? Icons.image_outlined : Icons.description_outlined,
                  size: 18,
                ),
                label: ConstrainedBox(
                  constraints: BoxConstraints(
                    maxWidth: math.min(
                      190,
                      MediaQuery.sizeOf(page).width * .48,
                    ),
                  ),
                  child: Text(
                    '${chatFiles.length > 1 ? "${i + 1}. " : ""}${f.name}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                onPressed: aiBusy ? null : () => reviewFile(f, index: i),
                deleteButtonTooltipMessage: 'Ngừng phân tích tệp',
                onDeleted:
                    aiBusy
                        ? null
                        : () => selectFiles(chatFiles.toList()..removeAt(i)),
              ),
            ),
          IconButton(
            tooltip: 'Thêm tệp để so sánh',
            icon: const Icon(Icons.note_add_outlined),
            onPressed: aiBusy ? null : () => readFile(),
          ),
        ],
      ),
    );
  }
}
