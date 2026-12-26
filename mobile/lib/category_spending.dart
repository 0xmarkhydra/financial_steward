part of 'main.dart';

const _categorySymbols = {
  'ăn uống': LucideIcons.utensils,
  'cafe': LucideIcons.coffee,
  'cà phê': LucideIcons.coffee,
  'ăn tiệm': LucideIcons.utensilsCrossed,
  'đi chợ/siêu thị': LucideIcons.shoppingCart,
  'ăn sáng': LucideIcons.croissant,
  'ăn trưa': LucideIcons.sandwich,
  'ăn tối': LucideIcons.soup,
  'đồ uống': LucideIcons.cupSoda,
  'ăn vặt': LucideIcons.popcorn,
  'dịch vụ sinh hoạt': LucideIcons.lightbulb,
  'internet': LucideIcons.globe,
  'nước': LucideIcons.droplet,
  'điện': LucideIcons.zap,
  'điện thoại di động': LucideIcons.smartphone,
  'gas': LucideIcons.flame,
  'thuê người giúp việc': LucideIcons.brushCleaning,
  'truyền hình': LucideIcons.tv,
  'điện thoại cố định': LucideIcons.phone,
  'đi lại': LucideIcons.car,
  'xăng xe': LucideIcons.fuel,
  'xăng': LucideIcons.fuel,
  'bảo hiểm xe': LucideIcons.shieldCheck,
  'gửi xe': LucideIcons.squareParking,
  'rửa xe': LucideIcons.bubbles,
  'sửa chữa, bảo dưỡng': LucideIcons.wrench,
  'taxi/thuê xe': LucideIcons.carTaxiFront,
  'taxi': LucideIcons.carTaxiFront,
  'trang phục': LucideIcons.shirt,
  'quần áo': LucideIcons.shoppingBag,
  'giày dép': LucideIcons.footprints,
  'phụ kiện khác': LucideIcons.glasses,
  'hưởng thụ': LucideIcons.treePalm,
  'vui chơi giải trí': LucideIcons.gamepad2,
  'du lịch': LucideIcons.plane,
  'làm đẹp': LucideIcons.sparkles,
  'mỹ phẩm': LucideIcons.brush,
  'phim ảnh ca nhạc': LucideIcons.clapperboard,
  'con cái': LucideIcons.baby,
  'học phí': LucideIcons.graduationCap,
  'sách vở': LucideIcons.bookMarked,
  'sữa': LucideIcons.milk,
  'tiền tiêu vặt': LucideIcons.coins,
  'đồ chơi': LucideIcons.toyBrick,
  'hiếu hỉ': LucideIcons.flower2,
  'biếu tặng': LucideIcons.gift,
  'cưới xin': LucideIcons.gem,
  'ma chay': LucideIcons.flower,
  'thăm hỏi': LucideIcons.handHeart,
  'ngân hàng': LucideIcons.landmark,
  'phí chuyển khoản': LucideIcons.creditCard,
  'phí chuyển tiền': LucideIcons.creditCard,
  'thanh toán trả góp': LucideIcons.calendarClock,
  'nhà cửa': LucideIcons.house,
  'nhà ở': LucideIcons.house,
  'mua sắm đồ đạc': LucideIcons.sofa,
  'sửa chữa nhà cửa': LucideIcons.hammer,
  'thuê nhà': LucideIcons.keyRound,
  'phát triển bản thân': LucideIcons.sprout,
  'giao lưu, quan hệ': LucideIcons.handshake,
  'học hành': LucideIcons.bookOpen,
  'sức khỏe': LucideIcons.stethoscope,
  'khám chữa bệnh': LucideIcons.hospital,
  'thuốc men': LucideIcons.pill,
  'thể thao': LucideIcons.dumbbell,
  'tiền ra': LucideIcons.arrowUpRight,
  'lương': LucideIcons.banknote,
  'lãi tiết kiệm': LucideIcons.piggyBank,
  'thưởng': LucideIcons.medal,
  'tiền lãi': LucideIcons.trendingUp,
  'tiền vào': LucideIcons.arrowDownLeft,
  'được cho/tặng': LucideIcons.gift,
  'khác': LucideIcons.puzzle,
  'cho vay': LucideIcons.handCoins,
  'đi vay': LucideIcons.wallet,
  'thu nợ': LucideIcons.banknoteArrowDown,
  'trả nợ': LucideIcons.banknoteArrowUp,
  'công việc': LucideIcons.briefcaseBusiness,
  'lương nhân viên': LucideIcons.users,
  'công cụ ai': LucideIcons.bot,
  'người yêu': LucideIcons.heart,
  'đầu tư': LucideIcons.chartColumn,
  'crypto': LucideIcons.bitcoin,
  'chưa phân loại': LucideIcons.tag,
};

IconData categorySymbol(String path) {
  for (final part in path.toLowerCase().split('>').reversed) {
    if (part.trim().startsWith('tiền ăn ')) return LucideIcons.sandwich;
    final symbol = _categorySymbols[part.trim()];
    if (symbol != null) return symbol;
  }
  return LucideIcons.tag;
}

extension CategorySpending on Home {
  Color categoryColor(String name) => switch (name.split('>').first.trim().toLowerCase()) {
      'lương' || 'tiền vào' || 'thưởng' || 'lãi tiết kiệm' || 'tiền lãi' ||
      'được cho/tặng' || 'thu nợ' || 'đầu tư' => incomeColor,
      'tiền ra' || 'trả nợ' => red,
      'ăn uống' || 'dịch vụ sinh hoạt' || 'đi lại' =>
        dark ? const Color(0xffffc277) : const Color(0xffa4540b),
      'con cái' || 'hiếu hỉ' || 'người yêu' || 'hưởng thụ' || 'trang phục' =>
        dark ? const Color(0xffd3b2ff) : const Color(0xff7540bb),
      'khác' || 'chưa phân loại' => muted,
      _ => design.accent,
    };

  Widget categoryBadge(String name, {double size = 32}) {
    final color = categoryColor(name);
    return ExcludeSemantics(child: Container(
      width: size, height: size, alignment: Alignment.center,
      decoration: BoxDecoration(
        color: color.withAlpha(dark ? 38 : 23),
        borderRadius: BorderRadius.circular(size * .33),
      ),
      child: Icon(categorySymbol(name), color: color, size: size * .56),
    ));
  }

  Widget categoryBar(
    String label,
    int amount,
    int positive,
    VoidCallback open,
  ) {
    final color = categoryColor(label);
    final share =
        positive > 0 && amount > 0 ? (amount / positive).clamp(0.0, 1.0) : 0.0;
    return tap(
      Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Column(
          children: [
            Row(
              children: [
                categoryBadge(label, size: 28),
                const SizedBox(width: 8),
                Expanded(child: txt(label, 14, ink, FontWeight.w600)),
                if (share > 0) txt(share < .005 ? '<1%  ' : '${(share * 100).round()}%  ', 12, muted),
                Flexible(
                  child: fit(cash(amount), 14, amount < 0 ? incomeColor : ink),
                ),
                Icon(LucideIcons.chevronRight, size: 18, color: muted),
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
                for (final g in groups.take(all ? groups.length : 3))
                  categoryBar(
                    g.name,
                    g.net,
                    positive,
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
                            categoryBadge(name),
                            const SizedBox(width: 8),
                            Expanded(child: title(name)),
                            IconButton(
                              tooltip: tr('Đóng', 'Close', '关闭', 'Закрыть'),
                              onPressed: () => Navigator.pop(context),
                              icon: const Icon(LucideIcons.x),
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
