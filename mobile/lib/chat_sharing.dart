part of 'main.dart';

extension ChatSharing on Home {
  void shareConversation(int end) {
    final generation = b.sessionGeneration,
        owner = b.userId,
        thread = conversationId;
    bool current() =>
        mounted &&
        active &&
        !hide &&
        !deviceLocked &&
        !obscured &&
        b.isReminderSession(generation, owner);
    if (!current()) return;
    composerFocus.unfocus();
    final lines = [
      for (var i = 0; i <= end; i++)
        [
          if (usedTools[i] != null) 'Thao tác: ${usedTools[i]}',
          chat[i].startsWith('Bạn · ') ? chat[i] : 'Cú · ${chat[i]}',
        ].join('\n'),
    ];
    final private = RegExp(
      r'bearer\s+\S+|[\w.+-]+@[\w.-]+\.[a-z]+|[a-z0-9_-]{40,}|[0-9]{9,}|(?:otp|mật khẩu|password|mã pin|cvv)\s*[:=]?\s*\S+',
      caseSensitive: false,
    );
    String preview(int start) =>
        lines.skip(start).join('\n\n').replaceAll(private, '[đã ẩn]');
    var start = math.max(0, lines.length - 6);
    var transcript = preview(start),
        feedback = '',
        expected = '',
        warning = '',
        url = '';
    var sending = false, edited = false, copied = false;
    final platform = kIsWeb ? 'Web' : defaultTargetPlatform.name;
    sheet('Chia sẻ & phản hồi', [
      StatefulBuilder(
        builder: (context, refresh) {
          bool live() =>
              context.mounted &&
              ModalRoute.isCurrentOf(context) == true &&
              current();
          if (url.isNotEmpty) {
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                txt('Liên kết có hiệu lực 7 ngày', 16, ink, FontWeight.w700),
                gap(8),
                txt(
                  feedback.trim().isNotEmpty || expected.trim().isNotEmpty
                      ? 'Đã gửi phản hồi cho đội Cú. Bạn có thể dán link vào agent có quyền đọc web.'
                      : 'Dán link vào agent có quyền đọc web hoặc gửi cho hỗ trợ.',
                  14,
                  muted,
                ),
                gap(),
                box(SelectableText(url, style: TextStyle(color: ink))),
                gap(),
                FilledButton.icon(
                  icon: const Icon(Icons.copy_rounded, size: 18),
                  label: Text(copied ? 'Đã sao chép' : 'Sao chép liên kết'),
                  onPressed: () async {
                    if (!live()) return;
                    try {
                      await Clipboard.setData(ClipboardData(text: url));
                      if (live()) {
                        refresh(() {
                          copied = true;
                          warning = '';
                        });
                      }
                    } catch (_) {
                      if (live()) {
                        refresh(
                          () =>
                              warning =
                                  'Chọn và sao chép địa chỉ phía trên nhé.',
                        );
                      }
                    }
                  },
                ),
                if (warning.isNotEmpty) txt(warning, 14, red),
                TextButton(
                  onPressed: () {
                    close();
                    manageShares();
                  },
                  child: const Text('Quản lý liên kết'),
                ),
              ],
            );
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              txt(
                'Ai có link đều đọc được bản này trong 7 ngày. Xóa thông tin riêng tư trước khi chia sẻ.',
                14,
                muted,
              ),
              gap(),
              TextFormField(
                enabled: !sending,
                maxLines: 3,
                minLines: 1,
                maxLength: 1000,
                decoration: const InputDecoration(
                  labelText: 'Cú gặp lỗi gì?',
                  hintText: 'Ví dụ: Cú vẫn tính lãi dù mình nói không lãi',
                ),
                onChanged: (v) => feedback = v,
              ),
              TextFormField(
                enabled: !sending,
                maxLines: 3,
                minLines: 1,
                maxLength: 1000,
                decoration: const InputDecoration(
                  labelText: 'Bạn mong đợi điều gì?',
                ),
                onChanged: (v) => expected = v,
              ),
              if (lines.isNotEmpty) ...[
                if (lines.length > 6)
                  SwitchListTile.adaptive(
                    contentPadding: EdgeInsets.zero,
                    title: Text('Tất cả ${lines.length} tin đến đây'),
                    subtitle: Text(
                      edited
                          ? 'Đang dùng bản bạn đã sửa'
                          : start > 0
                          ? 'Đang chọn 6 tin cuối'
                          : 'Bao gồm các tin trước đó',
                    ),
                    value: start == 0,
                    onChanged:
                        edited || sending
                            ? null
                            : (all) => refresh(() {
                              start = all ? 0 : lines.length - 6;
                              transcript = preview(start);
                            }),
                  ),
                TextFormField(
                  key: ValueKey(start),
                  initialValue: transcript,
                  enabled: !sending,
                  minLines: 3,
                  maxLines: 8,
                  decoration: const InputDecoration(
                    labelText: 'Đoạn chat · có thể sửa',
                    border: OutlineInputBorder(),
                  ),
                  onChanged: (v) {
                    transcript = v;
                    if (!edited) refresh(() => edited = true);
                  },
                ),
              ],
              gap(8),
              txt(
                '$platform · Chỉ văn bản, không kèm tệp hay tin nhắn mới. Thu hồi trong Cài đặt › Liên kết đã chia sẻ.',
                13,
                muted,
              ),
              gap(),
              txt('Nếu bạn điền lỗi hoặc mong đợi, đội Cú và agent hỗ trợ sẽ nhận cả phản hồi và đoạn chat này.', 14, ink, FontWeight.w600),
              gap(8),
              if (warning.isNotEmpty) txt(warning, 14, red),
              FilledButton(
                onPressed:
                    sending
                        ? null
                        : () async {
                          if (!live()) return;
                          if (feedback.trim().isEmpty &&
                              transcript.trim().isEmpty && expected.trim().isEmpty) {
                            refresh(
                              () =>
                                  warning =
                                      'Nhập phản hồi hoặc chọn đoạn chat nhé.',
                            );
                            return;
                          }
                          refresh(() {
                            sending = true;
                            warning = '';
                          });
                          try {
                            final result = await b.api(
                              'ai/shares?owner=$owner',
                              method: 'POST',
                              body: {
                                'conversationId': thread,
                                'sendFeedback': feedback.trim().isNotEmpty || expected.trim().isNotEmpty,
                                'platform': platform,
                                'feedback': feedback.trim(),
                                'expected': expected.trim(),
                                'transcript': transcript.trim(),
                              },
                            );
                            final key = result['token'];
                            if (key is! String ||
                                !RegExp(r'^[A-Za-z0-9_-]{43}$').hasMatch(key)) {
                              throw const FormatException();
                            }
                            if (live()) {
                              refresh(
                                () => url = '${b.apiUrl}/api/v1/shared/$key',
                              );
                            }
                          } catch (e) {
                            if (live()) {
                              refresh(
                                () =>
                                    warning =
                                        e is SessionApiError
                                            ? e.message
                                            : 'Chưa nhận được link. Kiểm tra Liên kết đã chia sẻ trước khi thử lại.',
                              );
                            }
                          } finally {
                            if (context.mounted) refresh(() => sending = false);
                          }
                        },
                child: Text(sending ? 'Đang tạo…' : 'Tạo liên kết'),
              ),
            ],
          );
        },
      ),
    ]);
  }

  void manageShares() => run(() async {
    final generation = b.sessionGeneration, owner = b.userId;
    bool current() =>
        mounted &&
        active &&
        !hide &&
        !deviceLocked &&
        !obscured &&
        b.isReminderSession(generation, owner);
    if (!current()) return;
    final response = await b.api('ai/shares?owner=$owner');
    if (!current()) return;
    final links = (response['shares'] as List).cast<J>();
    String date(String iso) =>
        DateTime.parse(iso).toLocal().toString().substring(0, 16);
    sheet('Liên kết đã chia sẻ', [
      if (links.isEmpty) txt('Không có liên kết nào còn hiệu lực.', 14, muted),
      for (final link in links)
        ListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(
            link['feedback'] == '' ? 'Đoạn chat' : link['feedback'],
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
          subtitle: Text(
            'Tạo ${date(link["createdAt"])}\nHết hạn ${date(link["expiresAt"])}',
          ),
          trailing: IconButton(
            tooltip: 'Thu hồi',
            icon: Icon(Icons.delete_outline, color: red),
            onPressed: () async {
              if (!current()) return;
              final yes = await showDialog<bool>(
                context: page,
                builder:
                    (c) => AlertDialog(
                      title: const Text('Thu hồi liên kết?'),
                      content: const Text(
                        'Người nhận sẽ không mở được link này nữa. Hội thoại gốc vẫn còn.',
                      ),
                      actions: [
                        TextButton(
                          onPressed: () => Navigator.pop(c),
                          child: const Text('Hủy'),
                        ),
                        TextButton(
                          onPressed: () => Navigator.pop(c, true),
                          child: const Text('Thu hồi'),
                        ),
                      ],
                    ),
              );
              if (yes != true || !current() || busy) return;
              close();
              await run(() async {
                await b.api(
                  'ai/shares/${link["id"]}?owner=$owner',
                  method: 'DELETE',
                );
              });
              if (current() && error.isEmpty) manageShares();
            },
          ),
        ),
    ]);
  });
}
