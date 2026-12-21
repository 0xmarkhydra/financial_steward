part of 'main.dart';

extension CategorySpending on Home {
  Widget categoryBar(
    String label,
    int amount,
    int positive,
    int index,
    VoidCallback open,
  ) {
    final color =
        [
          green,
          const Color(0xff7384eb),
          const Color(0xffe69b4f),
          const Color(0xffbe79bb),
        ][index % 4];
    final share =
        positive > 0 && amount > 0 ? (amount / positive).clamp(0.0, 1.0) : 0.0;
    return tap(
      Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Column(
          children: [
            Row(
              children: [
                Expanded(child: txt(label, 14, ink, FontWeight.w600)),
                if (share > 0) txt(share < .005 ? '<1%  ' : '${(share * 100).round()}%  ', 12, muted),
                Flexible(
                  child: fit(cash(amount), 14, amount < 0 ? incomeColor : ink),
                ),
                Icon(Icons.chevron_right, size: 18, color: muted),
              ],
            ),
            gap(6),
            ClipRRect(
              borderRadius: BorderRadius.circular(6),
              child: LinearProgressIndicator(
                value: share,
                minHeight: 6,
                color: color,
                backgroundColor: color.withAlpha(25),
              ),
            ),
          ],
        ),
      ),
      open,
    );
  }

  Widget categoryOverview(Iterable<Event> paid) {
    final entries = paid.where((e) => e.spent != 0).toList();
    final byGroup = <String, List<Event>>{};
    final roots = expenseRoots(b.categoryDefaults, b.data['preferences'] ?? <String, dynamic>{});
    final pending = tr('Chưa phân loại', 'Uncategorized', '未分类', 'Без категории');
    for (final e in entries) {
      final label = e.spendingCategory!;
      final key = spendingPath(label).first;
      final root = roots[label.split('>').first.trim().toLowerCase()] ??
          roots[key] ?? (b.categoryDefaults.isEmpty ? key : pending);
      (byGroup[root] ??= []).add(e);
    }
    final groups = [
      for (final g in byGroup.entries)
        (
          name: g.key[0].toUpperCase() + g.key.substring(1),
          rows: g.value,
          net: total(g.value.map((e) => e.spent)),
        ),
    ]..sort((a, b) => b.net.compareTo(a.net));
    final positive = total(groups.map((g) => math.max(0, g.net)));
    var all = false;
    return box(
      StatefulBuilder(
        builder:
            (context, refresh) => Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                row(
                  txt(tr('Chi theo hạng mục', 'Spending by category', '分类支出', 'Расходы по категориям'), 16, ink, FontWeight.w700),
                  txt('Tháng ${day.month}/${day.year}', 12, muted),
                ),
                gap(6),
                for (final (i, g)
                    in groups.take(all ? groups.length : 3).indexed)
                  categoryBar(
                    g.name,
                    g.net,
                    positive,
                    i,
                    () => categoryDays(g.name, g.rows),
                  ),
                if (groups.length > 3)
                  TextButton(
                    onPressed: () => refresh(() => all = !all),
                    child: Text(
                      all ? 'Thu gọn' : 'Xem cả ${groups.length} nhóm',
                    ),
                  ),
                if (groups.any((g) => g.net < 0))
                  txt(tr('Tỷ lệ tính trên các nhóm có chi ròng dương.', 'Only categories with positive net spending count.', '仅统计净支出为正的类别。', 'Учитываются только категории с положительным чистым расходом.'), 12, muted),
              ],
            ),
      ),
    );
  }

  void categoryDays(String name, Iterable<Event> source) {
    if (hide || deviceLocked || obscured) return;
    final rows =
        source.where((e) => e.done && e.spent != 0).toList()
          ..sort((a, b) => b.day.compareTo(a.day));
    final totals = <String, int>{};
    for (final e in rows) {
      totals[e.day] = (totals[e.day] ?? 0) + e.spent;
    }
    showModalBottomSheet<void>(
      context: page,
      showDragHandle: true,
      useSafeArea: true,
      isScrollControlled: true,
      backgroundColor: card,
      constraints: const BoxConstraints(maxWidth: 640),
      builder:
          (context) => SafeArea(
            child: SizedBox(
              height: MediaQuery.sizeOf(context).height * .78,
              child: Column(
                children: [
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Row(
                          children: [
                            Expanded(child: title(name)),
                            IconButton(
                              tooltip: tr('Đóng', 'Close', '关闭', 'Закрыть'),
                              onPressed: () => Navigator.pop(context),
                              icon: const Icon(Icons.close_rounded),
                            ),
                          ],
                        ),
                        row(
                          txt(
                            '${rows.length} khoản · ${totals.length} ngày',
                            13,
                            muted,
                          ),
                          fit(cash(total(totals.values)), 20, ink),
                        ),
                        gap(),
                      ],
                    ),
                  ),
                  if (rows.isEmpty)
                    txt(tr('Chưa có khoản chi trong khoảng này.', 'No spending in this period.', '此期间暂无支出。', 'За этот период расходов нет.'), 14, muted),
                  Expanded(
                    child: ListView.builder(
                      padding: const EdgeInsets.symmetric(horizontal: 18),
                      itemCount: rows.length,
                      itemBuilder: (context, i) {
                        final e = rows[i];
                        return Column(
                          children: [
                            if (i == 0 || rows[i - 1].day != e.day)
                              Container(
                                margin: const EdgeInsets.only(
                                  top: 12,
                                  bottom: 4,
                                ),
                                padding: const EdgeInsets.all(12),
                                decoration: BoxDecoration(
                                  color: green.withAlpha(16),
                                  borderRadius: BorderRadius.circular(12),
                                ),
                                child: row(
                                  txt(
                                    localDate(e.day),
                                    14,
                                    ink,
                                    FontWeight.w700,
                                  ),
                                  fit(cash(totals[e.day]!), 14, ink),
                                ),
                              ),
                            ListTile(
                              contentPadding: EdgeInsets.zero,
                              leading: transactionIcon(e),
                              title: Text(
                                e.transfer ? 'Phí chuyển tiền' : e.name,
                              ),
                              subtitle:
                                  e.raw['wallet'] == null
                                      ? null
                                      : Text(e.raw['wallet']),
                              trailing: Text(
                                signed(-e.spent),
                                style: TextStyle(
                                  color: e.spent < 0 ? incomeColor : ink,
                                  fontWeight: FontWeight.w600,
                                ),
                              ),
                              onTap: () {
                                Navigator.pop(context);
                                showEvent(e);
                              },
                            ),
                          ],
                        );
                      },
                    ),
                  ),
                ],
              ),
            ),
          ),
    );
  }

  void openSpending(J report, [String? child]) {
    final from = report['from'] as String, to = report['date'] as String;
    final parent = report['category'] as String? ?? '';
    categoryDays(
      child ?? report['title'],
      events.where((e) {
        if (e.spent == 0 ||
            e.day.compareTo(from) < 0 ||
            e.day.compareTo(to) > 0)
          return false;
        if (b.demo && child != null) return e.spendingCategory == child;
        final path = spendingPath(e.spendingCategory!);
        var depth = 0;
        if (parent.isNotEmpty) {
          if (!inCategory(e.spendingCategory, parent)) return false;
          final wanted = spendingPath(parent);
          depth =
              parent.contains('>')
                  ? wanted.length
                  : path.indexOf(wanted.last) + 1;
        }
        return child == null ||
            (depth < path.length ? path[depth] : 'chưa chia nhóm') ==
                child.toLowerCase();
      }),
    );
  }
}
