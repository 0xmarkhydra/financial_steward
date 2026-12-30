import 'package:app/book.dart';
import 'package:app/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('Daily cash flow never includes opening or other dates', (t) async {
    t.view.devicePixelRatio = 1;
    t.view.physicalSize = const Size(393, 852);
    addTearDown(t.view.resetPhysicalSize);
    addTearDown(t.view.resetDevicePixelRatio);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    h.b.data = {
      'cashOpening': {'date': '2026-12-01', 'amount': 10000000},
      'transactions': [
        {'id': 'actual', 'date': '2026-12-11', 'amount': 100000, 'type': 'expense', 'category': 'Ăn'},
      ],
      'cashPlans': [
        {'id': 'earlier', 'title': 'Earlier', 'dueDate': '2026-12-20', 'amount': 3000000, 'direction': 'out', 'status': 'planned'},
        {'id': 'fee', 'title': 'Fee', 'dueDate': '2026-12-21', 'amount': 670000, 'direction': 'out', 'status': 'planned'},
        {'id': 'loan', 'title': 'Loan', 'dueDate': '2026-12-21', 'amount': 1900000, 'direction': 'out', 'status': 'planned'},
        {'id': 'later', 'title': 'Later', 'dueDate': '2026-12-22', 'amount': 140000, 'direction': 'out', 'status': 'planned'},
      ],
    };

    Future<void> checkDay(int day, String label, int amount) async {
      h.select(DateTime(2026, 12, day));
      await t.pumpAndSettle();
      final row = find.ancestor(of: find.text(label), matching: find.byType(Row)).first;
      expect(find.descendant(of: row, matching: find.text(money(amount))), findsOneWidget);
      await t.tap(find.byTooltip('Đóng'));
      await t.pumpAndSettle();
    }

    await checkDay(21, 'Dự kiến trong ngày', -2570000);
    await checkDay(20, 'Dự kiến trong ngày', -3000000);
    await checkDay(22, 'Dự kiến trong ngày', -140000);
    await checkDay(11, 'Dòng tiền trong ngày', -100000);
    await checkDay(23, 'Dòng tiền trong ngày', 0);
    expect(t.takeException(), isNull);
  });
}
