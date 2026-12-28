part of 'main.dart';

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

  String paymentName(String name) =>
      name.replaceFirst(estimatedSuffix, '');

  Widget spendingLine(J item, {bool pending = false, bool? selected}) {
    final label = item['label'].toString();
    final title = pending ? paymentName(label) : label;
    final path = title.split(' > ');
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(children: [
        if (selected != null)
          SizedBox(width: 30, child: Icon(selected ? LucideIcons.circleCheck : LucideIcons.circle,
              color: selected ? design.accent : muted, size: 21))
        else if (pending || path.first.toLowerCase() == 'ngân hàng')
          Container(
            width: 30, height: 30,
            decoration: BoxDecoration(color: design.accent.withAlpha(20), borderRadius: BorderRadius.circular(10)),
            child: Icon(pending ? LucideIcons.clock : LucideIcons.landmark,
                color: design.accent, size: 18),
          )
        else
          categoryBadge(label, size: 30),
        const SizedBox(width: 10),
        Expanded(child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(path.last, style: TextStyle(color: ink, fontSize: 14, fontWeight: FontWeight.w600)),
          if (title != label) Text('Ngày và số tiền tạm tính', style: TextStyle(color: muted, fontSize: 12)),
          if (item['detail'] is String) Text(item['detail'], style: TextStyle(color: muted, fontSize: 12))
          else if (path.length > 1) Text(path.first, style: TextStyle(color: muted, fontSize: 12)),
        ])),
        const SizedBox(width: 6),
        ConstrainedBox(
          constraints: BoxConstraints(maxWidth: math.min(160, MediaQuery.sizeOf(page).width * .32)),
          child: fit(cash(numOf(item['amount'])), 14, ink),
        ),
      ]),
    );
  }

  Widget paymentChoice(Widget line, bool selected, VoidCallback onTap) {
    return Semantics(
      button: true, selected: selected,
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: AnimatedContainer(
          duration: MediaQuery.disableAnimationsOf(page) ? Duration.zero : const Duration(milliseconds: 160),
          constraints: const BoxConstraints(minHeight: 48),
          padding: const EdgeInsets.symmetric(horizontal: 6),
          decoration: BoxDecoration(color: selected ? design.accent.withAlpha(20) : Colors.transparent,
              borderRadius: BorderRadius.circular(12)),
          child: line,
        ),
      ),
    );
  }

  Widget debtWindowView(J report, {required bool latest}) {
    if (hide) return Text('Đang ẩn chi tiết tài chính', style: TextStyle(color: muted));
    if (report['syncing'] != null) {
      if (!latest) return txt('Lịch trả chưa được đồng bộ.', 13, muted);
      if (report['syncing'] == true) return txt('Đang cập nhật lịch trả…', 14, muted);
      return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        txt('Chưa cập nhật được lịch trả. Số tiền có thể đã thay đổi.', 14, ink),
        Wrap(children: [
          TextButton.icon(onPressed: resumeCheckIn, icon: const Icon(LucideIcons.refreshCw),
              label: const Text('Đồng bộ lại')),
          TextButton(onPressed: () => update(() {
            if (reportCards[chat.length - 1] != report) return;
            reportCards.remove(chat.length - 1);
            checkInPrompt = null;
            chat.removeLast();
          }), child: const Text('Bỏ nhắc lần này')),
        ]),
      ]);
    }
    final dues = report['dues'] as List<Event>;
    final today = report['date'] as String;
    final focus = dueFocus(report);
    final answerable = latest && !aiBusy && !dictating && !viewingHistory && identical(dueCard, report);
    final selectable = latest && dues.length > 1 && !aiBusy && !dictating &&
        checkInPrompt != null && chat.lastOrNull == checkInPrompt;
    final selectedIds = ((report['selectedDues'] as List?) ?? const []).cast<String>();
    final allSelected = selectedIds.length == dues.length;
    void toggle(Event debt) => update(() {
      final ids = [...selectedIds];
      final id = debt.raw['id'].toString();
      ids.contains(id) ? ids.remove(id) : ids.add(id);
      report['selectedDues'] = ids;
    });
    void toggleAll() => update(() => report['selectedDues'] = allSelected
        ? <String>[]
        : dues.map((e) => e.raw['id'].toString()).toList());
    Widget row(Event debt) {
      final selected = selectedIds.contains(debt.raw['id'].toString());
      final line = spendingLine({'label': debt.name, 'amount': -debt.value,
        if ((debt.statementRemaining ?? 0) > -debt.value)
          'detail': 'Trả hết sao kê: ${cash(debt.statementRemaining)} (đã gồm tối thiểu). Trả ít hơn có thể phát sinh lãi.',
      },
          pending: true, selected: selectable ? selected : null);
      if (!selectable) return line;
      return paymentChoice(line, selected, () {
        if (aiBusy || chat.lastOrNull != checkInPrompt || reportCards[chat.length - 1] != report) return;
        toggle(debt);
      });
    }
    final tomorrow = iso(DateTime.parse(today).add(const Duration(days: 1)));
    final sum = -total(dues.map((e) => e.value));
    // The scheduled total already includes each outstanding minimum.
    final afterMinimum = numOf(report['afterMinimum']);
    final extra = afterMinimum + total(dues.where((e) => (e.statementRemaining ?? 0) > -e.value)
        .map((e) => e.statementRemaining! + e.value));
    final available = report['cash'] as int?;
    final protected = numOf(report['protected']);
    final accent = dues.any((e) => !e.estimated && e.day.compareTo(today) <= 0) ? red : design.accent;
    bool provisional(String day) => dues.where((e) => e.day == day).every((e) => e.estimated);
    final days = dues.map((e) => e.day).toSet();
    var remaining = available ?? 0;
    String? shortDay, reserveDay;
    for (final debt in dues) {
      remaining += debt.value;
      final day = debt.day.compareTo(today) <= 0 ? 'hôm nay' : dm(DateTime.parse(debt.day));
      if (remaining < 0) shortDay ??= day;
      if (remaining < protected) reserveDay ??= day;
    }
    final afterFull = remaining - protected - extra;
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(16),
      constraints: const BoxConstraints(maxWidth: 440),
      decoration: BoxDecoration(color: design.surface, borderRadius: BorderRadius.circular(20),
          border: Border.all(color: line)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Icon(LucideIcons.calendarCheck, size: 19, color: accent),
          const SizedBox(width: 7),
          Expanded(child: txt(dues.first.day.compareTo(today) < 0 ? 'Lịch trả cần đối chiếu' : 'Dự kiến trả đến ${dues.last.day.substring(8)}/${dues.last.day.substring(5,7)}', 14, accent, FontWeight.w600)),
        ]),
        const SizedBox(height: 5),
        txt(cash(sum), 25, ink, FontWeight.w700),
        if (selectable && dues.length > 1) ...[
          Row(children: [
            Checkbox(value: allSelected, onChanged: (_) => toggleAll()),
            const Text('Chọn tất cả'),
            const Spacer(),
            if (selectedIds.isNotEmpty)
              Text('${selectedIds.length} khoản · ${cash(-total(dues.where((e) => selectedIds.contains(e.raw['id'].toString())).map((e) => e.value)))}',
                  style: TextStyle(color: design.accent, fontWeight: FontWeight.w700)),
          ]),
          if (selectedIds.isNotEmpty)
            FilledButton.icon(
              onPressed: () => submitText('Đã trả các khoản đã chọn: ${dues.where((e) => selectedIds.contains(e.raw['id'].toString())).map((e) => paymentName(e.name)).join(', ')}'),
              icon: const Icon(LucideIcons.checkCheck),
              label: const Text('Xác nhận các khoản đã chọn'),
            ),
        ],
        if (available == null)
          txt('Chưa có số dư để kiểm tra khả năng trả.', 13, muted)
        else if (shortDay != null)
          txt('Thiếu ${cash(sum - available)} nếu chưa có tiền về. Cần bù từ $shortDay.', 13, red, FontWeight.w600)
        else if (reserveDay != null)
          txt('Nếu chưa có tiền về, từ $reserveDay sẽ chạm tiền dự phòng hoặc tiết kiệm. Tổng cần bù ${cash(protected - remaining)} để giữ nguyên hai khoản này.', 13, red, FontWeight.w600)
        else if (extra == 0)
          txt('Tạm còn ${cash(afterFull)} sau các khoản trên và tiền đã để riêng. Chưa trừ sinh hoạt và hóa đơn ngoài sổ.', 13, muted),
        if (afterMinimum > 0)
          txt('Đã đủ tối thiểu: còn ${cash(afterMinimum)} dư sao kê có thể phát sinh lãi. Không cộng vào số đến hạn.', 13, muted),
        if (available != null && extra > 0)
          txt(afterFull < 0
              ? 'Nếu trả đủ sao kê và giữ tiền đã để riêng, tổng cần bù ${cash(-afterFull)}. Chưa tính sinh hoạt và hóa đơn ngoài sổ.'
              : 'Nếu trả đủ sao kê và giữ tiền đã để riêng, tạm còn ${cash(afterFull)}. Chưa trừ sinh hoạt và hóa đơn ngoài sổ.',
              13, afterFull < 0 ? red : muted),
        for (final day in days) ...[
          Divider(height: 20, color: line),
          txt(provisional(day) ? 'Mốc dự kiến · ${dm(DateTime.parse(day))}' : dues.any((e) => e.day == day && e.estimated) ? dm(DateTime.parse(day)) : day.compareTo(today) < 0 ? 'Đã qua hạn · ${dm(DateTime.parse(day))}' : day == today ? 'Hôm nay' : day == tomorrow ? 'Ngày mai' : dm(DateTime.parse(day)),
              13, !provisional(day) && day.compareTo(today) <= 0 ? red : muted, FontWeight.w600),
          for (final debt in dues.where((e) => e.day == day)) ...[
            row(debt),
            if (expensive(debt.raw)) rateBadge(debt.raw),
          ],
        ],
        const SizedBox(height: 8),
        txt(dues.length == 1 ? 'Bạn đã thanh toán khoản này chưa?' :
            'Bạn đã trả ${paymentName(focus.name)} ngày ${dm(DateTime.parse(focus.day))} chưa?',
            15, ink, FontWeight.w600),
        if (answerable) ...[
          const SizedBox(height: 8),
          Wrap(spacing: 8, runSpacing: 4, children: [
            FilledButton(onPressed: () => submitText('Đã trả'), child: const Text('Đã trả')),
            OutlinedButton(onPressed: () => answerUnpaid('Chưa trả'), child: const Text('Chưa trả')),
            OutlinedButton(onPressed: () => submitText('Trả một phần'), child: const Text('Trả một phần')),
          ]),
        ],
      ]),
    );
  }

  bool currentMonthlyPlan(J? report, {bool allowDraft = false}) =>
      report?['type'] == 'spendable' &&
      (report?['title'] == 'Ngân sách linh hoạt cả tháng' ||
          allowDraft && report?['title'] == 'Tạm tính trước các khoản chưa ghi') &&
      conversationId.isNotEmpty && !viewingHistory &&
      report?['date'] == iso(b.today) && (report?['revision'] ?? 0) == b.revision;

  static final _monthChoice = Expando<J>();

  Widget householdMonths(J report, List<J> months) {
    // Reverse monthly changes from the final balance to include opening cash once.
    var end = numOf(report['householdNet']);
    final balances = <J, int>{};
    for (final row in months.reversed) {
      balances[row] = end;
      end -= numOf(row['amount']);
    }
    int balance(J row) => balances[row]!;
    var selected = months.reduce((a, b) => balance(a) <= balance(b) ? a : b);
    final choice = _monthChoice[report];
    if (choice != null && months.contains(choice)) selected = choice;
    Color tone(J row) => balance(row) < 0 ? red : balance(row) > 0 ? incomeColor : muted;
    return StatefulBuilder(builder: (context, select) {
      final value = balance(selected);
      final change = numOf(selected['amount']);
      final index = months.indexOf(selected);
      final savings = report['flexibleSaving'], remaining = report['flexibleBalance'];
      final compare = savings is List && remaining is List &&
          savings.length == months.length && remaining.length == months.length &&
          savings[index] is num && remaining[index] is num;
      final detail = selected['detail'];
      final movement = change < 0 ? tr('Giảm trong tháng', 'Monthly decrease', '本月减少', 'Уменьшение за месяц')
          : tr('Tăng trong tháng', 'Monthly increase', '本月增加', 'Рост за месяц');
      final status = value < 0 ? tr('Thiếu cuối tháng', 'Month-end shortfall', '月末缺口', 'Дефицит на конец месяца')
          : value > 0 ? tr('Còn cuối tháng', 'Month-end balance', '月末余额', 'Остаток на конец месяца')
          : tr('Vừa đủ', 'Balanced', '收支平衡', 'Баланс');
      return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        const SizedBox(height: 12),
        Text(tr('Chọn tháng để xem chi tiết', 'Select a month', '选择月份查看详情', 'Выберите месяц'),
            style: TextStyle(color: muted, fontSize: 13)),
        Wrap(spacing: 6, children: [
          for (final (i, row) in months.indexed)
            ChoiceChip(
              label: Text('${i + 1}', semanticsLabel: '${row["label"]}, ${cash(balance(row))}'),
              showCheckmark: false,
              avatar: Icon(balance(row) < 0 ? LucideIcons.triangleAlert : balance(row) > 0 ? LucideIcons.check : LucideIcons.minus,
                  size: 16, color: tone(row)),
              labelStyle: TextStyle(color: tone(row), fontWeight: FontWeight.w700),
              selectedColor: tone(row).withAlpha(26),
              side: BorderSide(color: row == selected ? tone(row) : line),
              selected: row == selected,
              onSelected: (_) => select(() => _monthChoice[report] = selected = row),
            ),
        ]),
        const SizedBox(height: 6),
        Text('${selected["label"]} · $status', style: TextStyle(color: ink, fontWeight: FontWeight.w600)),
        Text(cash(value.abs()), style: TextStyle(color: tone(selected), fontSize: 20, fontWeight: FontWeight.w700)),
        if (change != 0) txt('$movement: ${cash(change.abs())}', 13, muted),
        if (detail is String)
          Text(compare ? detail.split(' · Phương án khác:').first : detail,
              style: TextStyle(color: muted, fontSize: 14, height: 1.5)),
        if (compare) ...[
          Divider(color: line),
          txt(tr('Lịch góp linh hoạt', 'Flexible savings', '灵活储蓄', 'Гибкие взносы'), 13, muted),
          txt(tr('Góp', 'Save', '存入', 'Взнос') + ' ${cash(numOf(savings[index]))} · ' +
              tr('Còn cuối tháng', 'Month-end balance', '月末余额', 'Остаток на конец месяца') +
              ' ${cash(numOf(remaining[index]))}', 15, ink, FontWeight.w600),
        ],
      ]);
    });
  }

  Widget reportView(J report, {bool latest = false}) {
    final adjust = latest && !hide && !aiBusy && !dictating && canQueueText && currentMonthlyPlan(report, allowDraft: true);
    if (report['type'] == 'debtWindow') return debtWindowView(report, latest: latest);
    final amount = report['amount'] as num?;
    if (report['type'] == 'transaction_choice') {
      if (hide) return txt('Đang ẩn chi tiết tài chính', 13, muted);
      if (report['revision'] != b.revision || !latest || viewingHistory) {
        return txt('Lựa chọn cũ. Hỏi lại Cú để tra sổ mới nhất.', 14, muted);
      }
      final matches = b.items('transactions').where((t) =>
          t['refundOf'] == null && t['date'] == report['date'] &&
          t['category'].toString().toLowerCase() == report['category'].toString().toLowerCase() &&
          (t['type'] == 'expense' ? -1 : 1) * numOf(t['amount']) == amount).toList();
      if (matches.length < 2) return txt('Sổ đã thay đổi. Hãy tải lại trước khi chọn.', 14, muted);
      return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        txt('Chọn đúng giao dịch · Chưa thay đổi sổ', 14, ink, FontWeight.w600),
        if (matches.length > 5)
          SizedBox(height: 320, child: ListView.builder(
            itemCount: matches.length,
            itemBuilder: (_, i) => savedTransaction(matches[i]['id'], choice: i + 1),
          ))
        else
          for (final (index, row) in matches.indexed)
            savedTransaction(row['id'], choice: index + 1),
      ]);
    }
    final incomeReference = report['title'] == 'Thu nhập tham khảo';
    final reference = incomeReference || report['title'] == 'Sinh hoạt thiết yếu tham khảo';
    if ((reference || report['householdNet'] != null) && hide) return txt('Đang ẩn chi tiết tài chính', 13, muted);
    final worth = report['type'] == 'net_worth';
    final budgets = report['type'] == 'budgets';
    final budgetDate = budgets && !hide ? DateTime.tryParse(report['date'] ?? '') : null;
    final rows = (report['rows'] as List?)?.whereType<J>() ?? const <J>[];
    final monthly = report['title'] == 'Ngân sách linh hoạt cả tháng';
    final deficit = monthly
        ? rows.where((row) => const {'Thiếu theo kế hoạch', 'Vượt trần linh hoạt'}.contains(row['label']))
            .fold<int>(0, (sum, row) => sum + numOf(row['amount']))
        : 0;
    final cashGap = monthly && deficit == 0
        ? rows.where((row) => row['label'] == 'Thiếu so với số dư hiện có').firstOrNull
        : null;
    final shortage = deficit + numOf(cashGap?['amount']);
    final hasGap = shortage > 0 || numOf(report['householdNet']) < 0;
    final due = (report['dueToday'] as List?)?.whereType<J>().toList() ?? const <J>[];
    final detail = (report['detail'] as String? ?? '').split('Dự kiến trả hôm nay (chưa tính vào chi):');
    final splitDue = due.isNotEmpty && detail.length == 2;
    final chosen = report['dueChoice'] ?? due.firstOrNull;
    final canSelect = latest && due.length > 1 && !aiBusy && !dictating && conversationId.isNotEmpty;
    final note = splitDue ? detail.first.trim() : report['detail'];
    final barMax = reference
        ? rows.fold<num>(0, (peak, row) => math.max(peak, numOf(row['amount'])))
        : report['type'] == 'spending' ? amount ?? 0 : 0;
    final tone = incomeReference ? incomeColor : design.accent;
    final more = numOf(report['more']);
    final drill = !hide && report['from'] is String &&
        (report['type']=='spending' || report['type']=='spending_limit');
    final daily = drill && amount != null && report['type'] == 'spending_limit' && report['from'] == report['date'];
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
            if (daily)
              Wrap(
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    txt(report['title'], 14, muted),
                    txt(cash(amount.toInt()), 24, ink, FontWeight.w700),
                  ]),
                  TextButton(
                    onPressed: () => openSpending(report),
                    child: Text(tr('Chi tiết', 'Details', '明细', 'Детали')),
                  ),
                ],
              )
            else ...[
              const SizedBox(height: 8),
              Text(
                cashGap?['label'] ?? (deficit == 0 ? report['title'] : 'Cần bù trong tháng'),
                style: TextStyle(
                  color: ink,
                  fontSize: 16,
                  fontWeight: FontWeight.w600,
                ),
              ),
              if (reference && amount != null)
                fit(cash(amount.toInt()), 26, tone)
              else if (amount != null)
                Text(
                  cash(shortage == 0 ? amount.toInt() : shortage),
                  style: TextStyle(
                    fontSize: 26,
                    color: hasGap && !hide ? red : worth && !hide ? (amount < 0 ? red : incomeColor) : ink,
                    fontWeight: FontWeight.w700,
                  ),
                ),
            ],
            if (cashGap != null && amount != null)
              txt("Trần linh hoạt cả tháng: ${cash(amount.toInt())} · Chưa phải tiền có thể chi ngay", 13, muted),
            if (report['householdNet'] is num && rows.isNotEmpty &&
                report['householdHold'] is List && report['householdHold'].length == rows.length &&
                rows.every((row) => row['amount'] is num))
              householdMonths(report, rows.toList())
            else if (drill && (report['type'] == 'spending_limit' || amount == null))
              for (final row in rows) spendingLine(row)
            else if (drill && report['type'] == 'spending' && rows.length == 1)
              tap(spendingLine(rows.first), () => openSpending(report, rows.first['label']))
            else if(drill && report['type']=='spending')
              for(final item in rows)
                categoryBar(item['label'],numOf(item['amount']),numOf(amount),
                    ()=>openSpending(report,item['label']))
            else for (final row in rows)
              if (row != cashGap && !(deficit > 0 && row['label'] == 'Thiếu theo kế hoạch' && numOf(row['amount']) == deficit)) ...[
              const SizedBox(height: 12),
              Wrap(
                alignment: WrapAlignment.spaceBetween,
                crossAxisAlignment: WrapCrossAlignment.center,
                spacing: 8,
                runSpacing: 2,
                children: [
                  if (budgetDate != null && row['label'] is String)
                    TextButton.icon(
                      style: TextButton.styleFrom(padding: EdgeInsets.zero),
                      icon: const Icon(LucideIcons.calendarDays, size: 16),
                      label: Text(row['label']),
                      onPressed: () => openSpending({
                        'from': report['from'] ?? iso(DateTime(budgetDate.year, budgetDate.month)),
                        'date': report['date'], 'title': row['label'], 'category': row['label'],
                      }),
                    )
                  else if (adjust && const {'Thu nhập dự kiến', 'Sinh hoạt thiết yếu', 'Dự phòng'}.contains(row['label']))
                    TextButton.icon(
                      style: TextButton.styleFrom(padding: EdgeInsets.zero),
                      icon: const Icon(LucideIcons.pencil, size: 16),
                      label: Text(row['label']),
                      onPressed: () {
                        if (!currentMonthlyPlan(report, allowDraft: true) || !canQueueText || aiBusy || dictating) return;
                        if (message.text.isEmpty) {
                          final draft = 'Tính thử ${row["label"].toString().toLowerCase()} ';
                          message.value = TextEditingValue(text: draft,
                              selection: TextSelection.collapsed(offset: draft.length));
                        }
                        composerFocus.requestFocus();
                      },
                    )
                  else
                    Text(reference && RegExp(r'^\d{2}/\d{4}$').hasMatch(row['label'])
                        ? '${tr("Tháng", "Month", "月份", "Месяц")} ${row["label"]}' : row['label'],
                        style: TextStyle(color: ink, fontSize: 14)),
                  Text(
                    budgets && !hide
                        ? '${numOf(row["amount"]) < 0 ? "Vượt" : "Còn"} ${cash(numOf(row["amount"]).abs())}'
                        : cash(numOf(row['amount'])),
                    style: TextStyle(
                      color: !hide && ((worth || budgets || report['householdNet'] != null) && numOf(row['amount']) < 0 ||
                          report['type'] == 'purchase' && row['label'] == 'Vượt trần') ? red : ink,
                      fontSize: 14,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ],
              ),
              if (!hide && row['detail'] is String)
                Text(
                  row['detail'],
                  style: TextStyle(color: muted, fontSize: 13),
                ),
              if (!hide && barMax > 0)
                Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: LinearProgressIndicator(
                    semanticsLabel: reference
                        ? tr('So với tháng cao nhất', 'Relative to the highest month', '与最高月份相比', 'Относительно максимума за месяц')
                        : null,
                    value:
                        (numOf(row['amount']) / barMax)
                            .clamp(0.0, 1.0)
                            .toDouble(),
                    backgroundColor: line,
                    color: tone,
                    borderRadius: BorderRadius.circular(4),
                  ),
                ),
            ],
            if ((hide && splitDue) || (note is String && note.isNotEmpty))
              Padding(
                padding: const EdgeInsets.only(top: 12),
                child: Text(
                  hide ? 'Đang ẩn chi tiết tài chính' : note,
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
            if(!daily && drill)
              TextButton(onPressed:()=>openSpending(report),child:const Text('Xem toàn bộ theo ngày')),
            if (splitDue && !hide) ...[
              Divider(color: line, height: 20),
              Text('Dự kiến hôm nay · Chưa tính vào chi', style: TextStyle(color: muted, fontSize: 13)),
              for (final item in due)
                if (canSelect)
                  paymentChoice(spendingLine(item, pending: true, selected: item == chosen), item == chosen, () {
                    if (!aiBusy && reportCards[chat.length - 1] == report) update(() => report['dueChoice'] = item);
                  })
                else
                  spendingLine(item, pending: true),
              for (final text in detail.last.split('\n'))
                if (text.startsWith('Còn ')) Text(text, style: TextStyle(color: muted)),
              Text(due.length == 1 ? 'Bạn đã thanh toán khoản này chưa?' :
                  'Bạn đã trả ${paymentName(chosen['label'])} · ${cash(numOf(chosen['amount']))} chưa?',
                style: TextStyle(color: ink, fontSize: 15, fontWeight: FontWeight.w600)),
            ],
            if (more > 0 && !drill)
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
    if (hide) return receipt;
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
    if (warnings == null || warnings.isEmpty) return receipt;
    Widget notice(J item) {
      final label = item['label'] as String;
      final urgent = label.toLowerCase().contains('vượt') || label.contains('Đã dùng hết');
      final tone = urgent ? red : dark ? const Color(0xffffc474) : const Color(0xff954000);
      return Container(
        margin: const EdgeInsets.only(bottom: 8),
        padding: const EdgeInsets.all(10),
        decoration: BoxDecoration(color: tone.withAlpha(dark ? 24 : 15), borderRadius: BorderRadius.circular(12)),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Icon(urgent ? LucideIcons.triangleAlert : LucideIcons.bellRing, size: 18, color: tone),
          const SizedBox(width: 8),
          Expanded(child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            txt("$label ${cash(numOf(item['amount']))}", 14, tone, FontWeight.w700),
            if (item['detail'] case final String detail when detail.trim().isNotEmpty)
              Padding(padding: const EdgeInsets.only(top: 3), child: txt(detail, 13, ink)),
          ])),
        ]),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [receipt, ...warnings.map(notice)],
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
                        debtTerms != null ? LucideIcons.circleCheck : deleted
                            ? LucideIcons.history
                            : value > 0
                            ? LucideIcons.arrowDownLeft
                            : LucideIcons.arrowUpRight,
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
                      icon: const Icon(LucideIcons.messageCircle, size: 18),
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
