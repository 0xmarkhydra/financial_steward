import 'package:app/main.dart';
import 'package:app/book.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('totals', () {
    final b = Book()..sample();
    final data = b.events(b.today);
    expect(b.cash(b.today, data), 20075000);
    expect(b.cash(DateTime(2026, 12, 31), data, forecast: true), 28765000);
    expect(short(-3085000), '−3,085tr');
  });
  for (final width in [320, 393, 430, 1024]) {
    testWidgets('calendar $width', (t) async {
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = Size(width.toDouble(), 852);
      await t.pumpWidget(const Steward());
      await t.pumpAndSettle();
      await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
      await t.pumpAndSettle();
      expect(t.takeException(), isNull);
      expect(find.text('Điện nước'), findsNothing);
      expect(find.text('+3tr'), findsOneWidget);
      BoxDecoration decoration(String date) =>
          t.widget<Container>(find.byKey(ValueKey('day-$date'))).decoration!
              as BoxDecoration;
      expect(decoration('2026-12-11').color, isNotNull);
      expect(decoration('2026-12-12').border, isNotNull);
      expect(decoration('2026-12-13').color, isNull);
      await t.tap(find.byKey(const ValueKey('day-2026-12-11')));
      await t.pumpAndSettle();
      expect(decoration('2026-12-12').border, isNotNull);
      expect(decoration('2026-12-11').color, const Color(0xff076d64));
      await t.tap(find.text('+3tr'));
      await t.pumpAndSettle();
      expect(find.text('Ăn trưa'), findsOneWidget);
      await t.ensureVisible(find.text('Đáo thẻ'));
      await t.pumpAndSettle();
      await t.tap(find.text('Đáo thẻ'));
      await t.pumpAndSettle();
      await t.tap(find.text('Xác nhận đã trả'));
      await t.pumpAndSettle();
      expect(find.text('17.575.000 ₫'), findsWidgets);
      await t.tap(find.text('Thu chi'));
      await t.pumpAndSettle();
      await t.tap(find.text('Khoản nợ'));
      await t.pumpAndSettle();
      await t.tap(find.text('Thêm mới'));
      await t.pumpAndSettle();
      expect(find.text('Tên khoản nợ'), findsOneWidget);
      expect(t.takeException(), isNull);
    });
  }
}
