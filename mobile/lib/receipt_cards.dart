part of 'main.dart';

final _receiptCommand = RegExp(
  r'^(?:(?:đổi|sửa|chỉnh)(?: (?:khoản|giao dịch) vừa rồi)? (?:thành|lại thành|là) (?:[0-9]+(?:[.,][0-9]{1,2})? *(?:k|nghìn|ngàn|(?:tr|triệu|tỷ|tỉ)[0-9]{0,3})(?: *(?:đồng|đ|₫|vnd))?|[0-9]+(?:[., ][0-9]{3})* *(?:đ|đồng|₫|vnd))|(?:xóa|xoá|hủy|huỷ) (?:khoản|giao dịch) (?:vừa rồi|vừa ghi|vừa thêm|vừa sửa|này|đó)|hoàn tác(?: xóa)?|khôi phục khoản vừa xóa)[.!]*$',
);

final _annualLine = RegExp(r'^(?:Lãi suất|Không tính lãi)[^\n%]*?(\d+(?:[,.]\d+)?)%/năm.*$', multiLine: true);

extension ReceiptConversation on Home {
  Widget loanTerms(String text, Color color) {
    text = text.replaceFirst(RegExp(r'^Không tính lãi(?= · Trả linh hoạt|$)', multiLine: true), 'Không tính lãi · 0%/năm');
    final style = TextStyle(color: color, fontSize: 14, height: 1.45);
    final rate = _annualLine.firstMatch(text);
    if (rate == null) return Text(text, style: style);
    final high = double.parse(rate[1]!.replaceAll(',', '.')) >= Panels.highRate;
    final tone = high ? red : chatInk;
    final rest = text.replaceRange(rate.start, rate.end, '').replaceAll('\n\n', '\n').trim();
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Container(
        margin: const EdgeInsets.only(bottom: 4),
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
        decoration: BoxDecoration(color: tone.withAlpha(20), borderRadius: BorderRadius.circular(10)),
        child: Text((high ? 'Lãi cao · ' : '') + rate[0]!,
            style: style.copyWith(color: tone, fontWeight: FontWeight.w700)),
      ),
      if (rest.isNotEmpty) Text(rest, style: style),
    ]);
  }

  bool handleReceiptTurn(String raw) {
    final command = raw.toLowerCase().trim().replaceAll(RegExp(r'\s+'), ' ');
    if (!_receiptCommand.hasMatch(command) || b.demo) return false;
    if (busy || aiBusy || deviceLocked || obscured) return true;
    final card = receiptCards[chat.length - 1];
    // Older servers only return transactionIds. Keep their correction flow.
    if (card == null &&
        transactionCards[chat.length - 1]?.length == 1 &&
        RegExp(r'^(đổi|sửa|chỉnh) ').hasMatch(command)) {
      return false;
    }
    final undo =
        command.startsWith('hoàn tác') || command.startsWith('khôi phục');
    message.clear();
    dictatedText = null;
    followChat.value = true;
    if (card == null ||
        card['type'] != 'transaction' ||
        card['id'] is! String ||
        card['revision'] != b.revision ||
        conversationId.isEmpty ||
        undo != (card['status'] == 'Đã xóa')) {
      update(
        () => chat.addAll([
          'Bạn · $raw',
          undo
              ? 'Chỉ có thể khôi phục ngay sau khi xóa một khoản trong chat.'
              : 'Bạn muốn thay đổi khoản nào? Cho mình biết tên và số tiền nhé.',
        ]),
      );
      return true;
    }
    unawaited(sendReceiptTurn(raw, card));
    return true;
  }

  Future<void> sendReceiptTurn(String text, J card) async {
    final epoch = aiEpoch, owner = b.userId, generation = b.sessionGeneration;
    final thread = conversationId;
    bool current() =>
        mounted &&
        epoch == aiEpoch &&
        thread == conversationId &&
        b.isReminderSession(generation, owner);
    if (RegExp(r'^(xóa|xoá|hủy|huỷ)\s').hasMatch(text.trim().toLowerCase())) {
      final ok = await showDialog<bool>(
        context: page,
        builder: (dialog) => AlertDialog(
          title: const Text('Xóa giao dịch?'),
          content: Text("${card['title']} · ${cash(numOf(card['amount']).abs())} · ${localDate(card['date'])}"),
          actions: [
            TextButton(onPressed: () => Navigator.pop(dialog), child: const Text('Hủy')),
            TextButton(
              onPressed: () => Navigator.pop(dialog, true),
              child: Text('Xác nhận xóa', style: TextStyle(color: red)),
            ),
          ],
        ),
      );
      if (ok != true || !current() || deviceLocked || obscured || busy || aiBusy ||
          b.revision != card['revision'] || !identical(card, receiptCards[chat.length - 1])) return;
    }
    update(() {
      aiBusy = true;
      chat.add('Bạn · $text');
    });
    var saved = false;
    try {
      final result = await b.chatWrite(
        'ai/receipt-turn',
        {
          'owner': owner,
          'conversationId': thread,
          'text': text,
          'transactionId': card['id'],
          'revision': card['revision'],
        },
        () => current() && !deviceLocked && !obscured,
      );
      if (!current()) return;
      final next = result['card'];
      if (result['saved'] != true ||
          next is! J ||
          next['id'] != card['id'] ||
          next['version'] != 1 ||
          next['revision'] != result['revision']) {
        throw const FormatException();
      }
      saved = true;
      await b.reload();
      if (!current()) return;
      final summary =
          "${next['status']} · ${next['title']} · ${money(numOf(next['amount']))}";
      update(() {
        linkTransactions(result);
        chat.add(summary);
        aiMessages.addAll([
          {'role': 'user', 'content': text},
          {'role': 'assistant', 'content': summary},
        ]);
      });
    } catch (e) {
      if (!current()) return;
      if (e is SessionApiError && e.status == 401) {
        await clearAndExit();
        return;
      }
      update(
        () => chat.add(
          saved
              ? 'Đã cập nhật sổ. Hãy tải lại để xem số liệu mới.'
              : 'Chưa xác nhận được kết quả. Hãy kiểm tra sổ trước khi thử lại.',
        ),
      );
    } finally {
      if (current()) update(() => aiBusy = false);
    }
  }

  Widget reportView(J report) {
    final amount = report['amount'] as num?;
    final worth = report['type'] == 'net_worth';
    final budgets = report['type'] == 'budgets';
    final rows = (report['rows'] as List?)?.whereType<J>() ?? const <J>[];
    final showBars =
        report['type'] == 'spending' && amount != null && amount > 0 && !hide;
    final more = numOf(report['more']);
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        constraints: const BoxConstraints(maxWidth: 440),
        margin: const EdgeInsets.only(bottom: 10),
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: design.surface,
          borderRadius: BorderRadius.circular(StewardDesign.radius),
          border: Border.all(color: line),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              "${hide ? report['status'].toString().split(' · ').first : report['status']} · ${localDate(report['date'])}",
              style: TextStyle(color: muted, fontSize: 13),
            ),
            const SizedBox(height: 8),
            Text(
              report['title'],
              style: TextStyle(
                color: ink,
                fontSize: 16,
                fontWeight: FontWeight.w600,
              ),
            ),
            if (amount != null)
              Text(
                cash(amount.toInt()),
                style: TextStyle(
                  fontSize: 26,
                  color: worth && !hide ? (amount < 0 ? red : incomeColor) : ink,
                  fontWeight: FontWeight.w700,
                ),
              ),
            for (final row in rows) ...[
              const SizedBox(height: 12),
              Wrap(
                alignment: WrapAlignment.spaceBetween,
                spacing: 8,
                runSpacing: 2,
                children: [
                  Text(
                    row['label'],
                    style: TextStyle(color: ink, fontSize: 14),
                  ),
                  Text(
                    budgets && !hide
                        ? '${numOf(row["amount"]) < 0 ? "Vượt" : "Còn"} ${cash(numOf(row["amount"]).abs())}'
                        : cash(numOf(row['amount'])),
                    style: TextStyle(
                      color: (worth || budgets) && !hide && numOf(row['amount']) < 0 ? red : ink,
                      fontSize: 14,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ],
              ),
              if (row['detail'] is String && !(hide && (budgets || report['type'] == 'savings')))
                Text(
                  row['detail'],
                  style: TextStyle(color: muted, fontSize: 13),
                ),
              if (showBars)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: LinearProgressIndicator(
                    value:
                        (numOf(row['amount']) / amount)
                            .clamp(0.0, 1.0)
                            .toDouble(),
                    backgroundColor: line,
                    color: design.accent,
                    borderRadius: BorderRadius.circular(4),
                  ),
                ),
            ],
            if ((worth || report['type'] == 'spendable' || report['type'] == 'savings') && report['detail'] is String)
              Padding(
                padding: const EdgeInsets.only(top: 12),
                child: Text(
                  hide ? 'Đang ẩn chi tiết tài chính' : report['detail'],
                  style: TextStyle(color: muted, fontSize: 13, height: 1.4),
                ),
              ),
            if (budgets)
              TextButton(onPressed: busy || aiBusy ? null : () {
                update(() => day = b.today);
                module('budgets');
              }, child: const Text('Xem mọi ngân sách')),
            if (report['type'] == 'savings' && !hide)
              TextButton(onPressed: busy || aiBusy ? null : savingsGoals, child: const Text('Xem mục tiêu')),
            if (more > 0)
              Padding(
                padding: const EdgeInsets.only(top: 10),
                child: Text('Còn $more mục', style: TextStyle(color: muted)),
              ),
          ],
        ),
      ),
    );
  }

  Widget withSpendWarnings(int index, Widget receipt) {
    if (importSummaries[index] case final String summary) {
      receipt = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: txt(summary, 13, muted, FontWeight.w600),
          ),
          receipt,
        ],
      );
    }
    final warnings = spendWarnings[index];
    if (warnings == null || warnings.isEmpty || hide) return receipt;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        receipt,
        for (final item in warnings)
          Padding(
            padding: const EdgeInsets.only(bottom: 12, left: 4),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(Icons.notifications_active_outlined, size: 18, color: design.accent),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    "${item['label']} ${cash(numOf(item['amount']))}",
                    style: TextStyle(color: ink, fontSize: 14, fontWeight: FontWeight.w600),
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }

  Widget receiptView(J card) {
    final key = card['id'];
    if (card['type'] == 'transfer') {
      final row = b.items('transfers').where((t) => t['id'] == key).firstOrNull;
      if (row == null) return txt('Lần chuyển này không còn trong sổ', 13, muted);
      final event = transferEvent(row);
      return compactReceipt(
        event.name, event.displayAmount, event.day, 'Đã ghi chuyển nội bộ',
        aiBusy || busy ? null : () => showEvent(event),
        debtTerms: event.value == 0 ? 'Số dư không đổi' : 'Phí ${cash(-event.value)}',
      );
    }
    if (card['type'] == 'debt') {
      final debt = b.items('debts').where((row) => row['id'] == key).firstOrNull;
      var terms = hide ? '' : card['detail'] as String? ?? '';
      final ask = !hide && debt != null && needsRate(debt);
      if (debt != null) {
        final rate = apr(debt);
        final free = debt['interestFree'] == true;
        final known = rate > 0 || free || debt['fixedPlan']?['estimatedAnnualRate'] == 0 || scheduleRate(debt) == 0;
        final old = _annualLine.firstMatch(terms);
        if (known || ask || old != null || terms.contains('Không tính lãi')) {
          final estimate = (debt['apr'] as num? ?? 0) == 0 && !free;
          final unchanged = old != null && double.tryParse(old[1]!.replaceAll(',', '.')) == rate &&
              old[0]!.contains('≈') == estimate && old[0]!.startsWith('Không tính lãi') == free;
          terms = terms.split('\n').where((line) =>
              !line.startsWith('Chưa rõ tiền lãi') &&
              !line.startsWith('Chưa rõ lãi suất') &&
              !line.startsWith('Để tính lãi suất') &&
              (known && unchanged || !_annualLine.hasMatch(line) && !line.startsWith('Không tính lãi'))).join('\n');
          if (!known && !ask) {
            terms += '\nChưa rõ lãi suất (%/năm)';
          } else if (known && !unchanged) {
            terms += free ? '\nKhông tính lãi · 0%/năm' :
                '\nLãi suất hiện tại ${estimate ? "≈ " : ""}${rateLabel(rate)}%/năm';
          }
        }
      }
      return compactReceipt(
        card['title'], numOf(card['amount']), card['date'], card['status'],
        debt == null || aiBusy || busy ? null : () => manage('debts', debt),
        debtTerms: terms.trim(),
        onRate: ask && !aiBusy && !busy ? () => askRate(debt) : null,
      );
    }
    final last = receiptCards.values.lastWhere((item) => item['id'] == key);
    if (!identical(last, card)) {
      return Padding(
        padding: const EdgeInsets.only(bottom: 8),
        child: Align(
          alignment: Alignment.centerLeft,
          child: Text(
            "${card['title']} · ${signed(numOf(card['amount']))}",
            style: TextStyle(
              color: muted,
              decoration: TextDecoration.lineThrough,
            ),
          ),
        ),
      );
    }
    if (card['status'] != 'Đã xóa') return savedTransaction(key, receipt: card);
    return compactReceipt(
      card['title'],
      numOf(card['amount']),
      card['date'],
      'Đã xóa',
      null,
    );
  }

  Widget compactReceipt(
    String title,
    int value,
    String day,
    String status,
    VoidCallback? onTap, {
    String? debtTerms,
    VoidCallback? onRate,
  }) {
    final deleted = status == 'Đã xóa';
    final tone = debtTerms != null ? ink :
        deleted
            ? muted
            : value > 0
            ? incomeColor
            : red;
    final label = debtTerms != null || deleted ? cash(value.abs()) : signed(value);
    return Align(
      alignment: Alignment.centerLeft,
      child: Container(
        constraints: const BoxConstraints(maxWidth: 360),
        margin: const EdgeInsets.only(bottom: 10),
        child: Material(
          color: design.surface,
          clipBehavior: Clip.antiAlias,
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(StewardDesign.radius),
            side: BorderSide(color: line),
          ),
          child: InkWell(
            onTap: onTap,
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Icon(
                        debtTerms != null ? Icons.check_circle_rounded : deleted
                            ? Icons.history_rounded
                            : value > 0
                            ? Icons.south_west_rounded
                            : Icons.north_east_rounded,
                        color: tone,
                        size: 19,
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          title,
                          style: TextStyle(
                            color: design.ink,
                            fontSize: 16,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  Text(
                    label,
                    style: TextStyle(
                      fontSize: 26,
                      color: tone,
                      fontWeight: FontWeight.w700,
                      letterSpacing: -.5,
                      decoration: deleted ? TextDecoration.lineThrough : null,
                      fontFeatures: const [ui.FontFeature.tabularFigures()],
                    ),
                  ),
                  const SizedBox(height: 4),
                  if (debtTerms != null && debtTerms.isNotEmpty)
                    loanTerms(debtTerms, ink),
                  if (onRate != null) ...[
                    Text('Cần số kỳ còn lại, mức trả cố định và phí.', style: TextStyle(color: muted)),
                    TextButton.icon(
                      onPressed: onRate,
                      icon: const Icon(Icons.chat_bubble_outline, size: 18),
                      label: const Text('Tính lãi và %/năm'),
                    ),
                  ],
                  Text(
                    '$status · ${localDate(day)}',
                    style: TextStyle(color: muted, fontSize: 13),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
