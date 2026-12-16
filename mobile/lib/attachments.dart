part of 'main.dart';

typedef ChatFile = ({String name, String text, bool image});

extension Attachments on Home {
  void fileMenu() {
    composerFocus.unfocus();
    sheet('Thêm vào trò chuyện', [
      action(
        'Ảnh hoặc tài liệu',
        Icons.attach_file,
        () => readFile(),
        'Ảnh, PDF, Word, Excel, CSV, TXT · tối đa 10 MB',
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
      await reviewFile(
        (name: name, text: text, image: image),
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
    String? local,
    bool cut = false,
  }) async {
    final epoch = aiEpoch, generation = b.sessionGeneration;
    var edited = file.text;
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
                if (edited.trim().isEmpty || edited.runes.length > 24000)
                  txt(
                    edited.trim().isEmpty
                        ? 'Chọn phần chữ ở trên rồi dán vào ô này.'
                        : 'Rút gọn còn 24.000 ký tự.',
                    13,
                    muted,
                  )
                else
                  button('Đính kèm', () {
                    if (edited.trim().isEmpty ||
                        edited.runes.length > 24000 ||
                        generation != b.sessionGeneration ||
                        epoch != aiEpoch ||
                        deviceLocked ||
                        obscured ||
                        aiBusy)
                      return;
                    close();
                    update(() {
                      clearEntry();
                      attachment = (
                        name: file.name,
                        text: edited.trim(),
                        image: file.image,
                      );
                    });
                  }),
              ],
            ),
      ),
    ]);
  }

  Widget fileStrip() {
    final f = attachment;
    if (loadingFile)
      return const LinearProgressIndicator(
        semanticsLabel: 'Đang đọc tệp trên máy',
      );
    if (f == null) return const SizedBox.shrink();
    return Row(
      children: [
        const SizedBox(width: 16),
        Expanded(
          child: TextButton.icon(
            onPressed: () => reviewFile(f),
            icon: Icon(
              f.image ? Icons.image_outlined : Icons.description_outlined,
            ),
            label: Text(f.name, maxLines: 1, overflow: TextOverflow.ellipsis),
          ),
        ),
        IconButton(
          tooltip: 'Bỏ đính kèm',
          onPressed: () => update(() => attachment = null),
          icon: const Icon(Icons.close),
        ),
      ],
    );
  }
}
