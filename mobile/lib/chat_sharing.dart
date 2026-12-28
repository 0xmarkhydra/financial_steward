part of 'main.dart';

extension ChatSharing on Home {
  static final _feedbackPrivate = RegExp(
    r'bearer\s+\S+|[\w.+-]+@[\w.-]+\.[a-z]+|https?://\S+|data:[^,]+;base64(?:,\S*)?|cu-[0-9a-f]{32}|(?:^|\s)[0-9a-f]{32}(?=\s|$)|[a-z0-9_-]{40,}|(?:\d[ .-]?){9,}|(?:otp|mã xác thực|ma xac thuc|mã xác minh|ma xac minh|mã đăng nhập|ma dang nhap|mã đặt lại mật khẩu|mã khôi phục|mã bảo mật|mã pin|ma pin|cvv|cvc)\s*(?:(?:của tôi|cua toi|của bạn|cua ban)\s*)?(?:là|la)?\s*[:=]?\s*\d(?:[ -]?\d){2,}|(?:otp|mật khẩu|mat khau|password|mã pin|ma pin|api[ _.-]?key|mã xác thực|ma xac thuc|mã xác minh|ma xac minh|mã đăng nhập|ma dang nhap|mã đặt lại mật khẩu|mã khôi phục|mã bảo mật|cvv|cvc)\s*(?:(?:của tôi|cua toi|của bạn|cua ban)\s*)?(?:(?:là|la)\s+|[:=]\s*)\S+|(?:otp|mật khẩu|mat khau|password|mã pin|ma pin|api[ _.-]?key|mã xác thực|ma xac thuc|mã xác minh|ma xac minh|mã đăng nhập|ma dang nhap|mã đặt lại mật khẩu|mã khôi phục|mã bảo mật|cvv|cvc)\s+(?!(?:không|khong|chưa|chua)(?:\s|$))\S+',
    caseSensitive: false,
  );

  void sendProductFeedback({int? through}) {
    final generation = b.sessionGeneration, owner = b.userId;
    bool current() =>
        mounted &&
        active &&
        !hide &&
        !deviceLocked &&
        !obscured &&
        b.isReminderSession(generation, owner);
    if (!current()) return;
    composerFocus.unfocus();
    final end = math.min(through ?? chat.length - 1, chat.length - 1);
    final first = math.max(0, end - 5);
    final transcript = [
      for (var i = first; i <= end; i++)
        String.fromCharCodes(
          chat[i].replaceAll(_feedbackPrivate, '[đã ẩn]').runes.take(1500),
        ),
    ].join('\n\n');
    var message = '', failure = '';
    var sending = false, sent = false, diagnostics = false;
    final field = GlobalKey<FormFieldState<String>>();
    int? recording;
    sheet(tr('Gửi góp ý', 'Send feedback', '发送反馈', 'Отправить отзыв'), [
      StatefulBuilder(
        builder: (context, refresh) {
          bool live() =>
              context.mounted &&
              ModalRoute.isCurrentOf(context) == true &&
              current();
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (sent) ...[
                txt(tr('Đã gửi góp ý. Cảm ơn bạn!', 'Thanks for your feedback!', '感谢你的反馈！', 'Спасибо за отзыв!'), 16, ink, FontWeight.w600),
                gap(),
                FilledButton(onPressed: close, child: Text(tr('Xong', 'Done', '完成', 'Готово'))),
              ] else ...[
                txt(
                  transcript.isEmpty
                      ? tr('Chỉ đội hỗ trợ của Cú nhận góp ý này.', 'Only the Cú support team will see this.', '仅 Cú 支持团队可见。', 'Отзыв увидит только поддержка Cú.')
                      : tr('Kèm tối đa 6 tin nhắn để đội hỗ trợ hiểu lỗi. Không kèm tệp.', 'Support will also receive up to 6 messages, without files.', '支持团队还会收到最多 6 条消息，不含附件。', 'Поддержка также получит до 6 сообщений без файлов.'),
                  14,
                  muted,
                ),
                gap(),
                TextFormField(
                  key: field,
                  readOnly: recording != null && dictating,
                  enabled: !sending,
                  minLines: 3,
                  maxLines: 5,
                  maxLength: 1000,
                  decoration: InputDecoration(
                    labelText: tr('Nội dung góp ý', 'Feedback', '反馈内容', 'Отзыв'),
                    hintText: tr('Bạn muốn Cú cải thiện điều gì?', 'What could Cú improve?', '你希望 Cú 改进什么？', 'Что улучшить в Cú?'),
                    suffixIcon: IconButton(
                      tooltip: tr('Nói góp ý', 'Dictate feedback', '语音反馈', 'Диктовать отзыв'),
                      onPressed: sending ? null : () async {
                        if (!live()) return;
                        if (recording == voiceEpoch && dictating) {
                          try { await speech.stop(); } catch (_) { if (mounted) update(stopVoice); }
                          return;
                        }
                        if (dictating || holdResult != null) return;
                        final prefix = message.trimRight();
                        final start = dictate(feedback: true);
                        final epoch = voiceEpoch;
                        final pending = holdResult;
                        if (pending == null) return;
                        recording = epoch;
                        refresh(() {});
                        await start;
                        final words = await pending.future.timeout(const Duration(seconds: 50), onTimeout: () => '');
                        if (mounted && epoch == voiceEpoch) update(stopVoice);
                        if (!live()) return;
                        recording = null;
                        final text = '$prefix $words'.trim();
                        if (words.isNotEmpty && text.characters.length <= 1000) {
                          message = text;
                          failure = "";
                          field.currentState?.didChange(text);
                        } else {
                          refresh(() => failure = words.isEmpty ? 'Chưa nghe rõ. Hãy thử lại.' : 'Góp ý vượt 1.000 ký tự.');
                        }
                        refresh(() {});
                      },
                      icon: Icon(recording != null && dictating ? LucideIcons.square : LucideIcons.mic),
                    ),
                  ),
                  onChanged:
                      (value) => refresh(() {
                        message = value;
                        failure = '';
                      }),
                ),
                CheckboxListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(tr('Đính kèm sổ tài chính', 'Attach financial records', '附上财务记录', 'Приложить финансовые данные')),
                  subtitle: Text(tr('Hỗ trợ xem bản sao toàn bộ sổ trong 7 ngày. Thu hồi ở Liên kết đã chia sẻ.', 'Support can view a copy of your entire ledger for 7 days. Revoke under Shared links.', '支持团队可查看完整账本副本7天，可在共享链接撤回。', 'Поддержка увидит копию всей книги на 7 дней. Отзыв в общих ссылках.')),
                  value: diagnostics,
                  onChanged: sending ? null : (v) => refresh(() => diagnostics = v == true),
                ),
                if (failure.isNotEmpty) txt(failure, 14, red),
                gap(8),
                FilledButton(
                  onPressed:
                      sending || sent || recording != null || message.trim().isEmpty
                          ? null
                          : () async {
                            if (!live() || sending || sent) return;
                            refresh(() {
                              sending = true;
                              failure = '';
                            });
                            try {
                              final result = await b.api(
                                'ai/shares?owner=$owner',
                                method: 'POST',
                                body: {
                                  'feedbackOnly': true,
                                  if (diagnostics) 'diagnostics': true,
                                  'sendFeedback': true,
                                  'feedback': message.trim(),
                                  if (transcript.isNotEmpty)
                                    'transcript': transcript,
                                  'platform':
                                      kIsWeb
                                          ? 'Web'
                                          : defaultTargetPlatform.name,
                                },
                              );
                              if (result['sent'] != true)
                                throw const FormatException();
                              if (live()) refresh(() => sent = true);
                            } catch (e) {
                              if (live())
                                refresh(
                                  () =>
                                      failure =
                                          e is SessionApiError && appLanguage == "vi"
                                              ? e.message
                                              : tr('Chưa xác nhận được đã gửi. Vui lòng thử lại.', 'Delivery unconfirmed. Please try again.', '未能确认发送，请重试。', 'Отправка не подтверждена. Повторите попытку.'),
                                );
                            } finally {
                              if (live()) refresh(() => sending = false);
                            }
                          },
                  child: Text(sending ? tr('Đang gửi…', 'Sending…', '发送中…', 'Отправка…') : tr('Gửi', 'Send', '发送', 'Отправить')),
                ),
              ],
            ],
          );
        },
      ),
    ]).whenComplete(() {
      if (mounted && recording == voiceEpoch) update(stopVoice);
    });
  }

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
    var transcript = preview(start), warning = '', url = '';
    var sending = false, edited = false, copied = false;
    final platform = kIsWeb ? 'Web' : defaultTargetPlatform.name;
    sheet('Chia sẻ hội thoại', [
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
                  'Dán link vào agent có quyền đọc web hoặc gửi cho hỗ trợ.',
                  14,
                  muted,
                ),
                gap(),
                box(SelectableText(url, style: TextStyle(color: ink))),
                gap(),
                FilledButton.icon(
                  icon: const Icon(LucideIcons.copy, size: 18),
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
              if (warning.isNotEmpty) txt(warning, 14, red),
              FilledButton(
                onPressed:
                    sending
                        ? null
                        : () async {
                          if (!live()) return;
                          if (transcript.trim().isEmpty) {
                            refresh(
                              () => warning = 'Chọn đoạn chat để chia sẻ nhé.',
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
                                'platform': platform,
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

  void manageShares() => load(() async {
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
            icon: Icon(LucideIcons.trash2, color: red),
            onPressed: () async {
              if (!current()) return;
              final yes = await showDialog<bool>(
                context: page,
                builder:
                    (c) => AlertDialog(
                      title: const Text('Thu hồi chia sẻ?'),
                      content: const Text(
                        'Người nhận sẽ không truy cập được dữ liệu đã chia sẻ nữa. Hội thoại gốc vẫn còn.',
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
