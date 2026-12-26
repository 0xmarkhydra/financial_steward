import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Đổi ngày kỳ sau không thay đổi hạn cũ hoặc bỏ kỳ đầu', () {
    final book = Book();
    addTearDown(book.dispose);
    book.data['debts'] = [
      {
        'id': 'loan', 'name': 'Vay', 'kind': 'installment',
        'original': 30000000, 'balance': 30000000,
        'minimum': 1823731, 'createdAt': '2026-11-20',
        'repaymentType': 'installment', 'dueDay': 1,
        'dueDayHistory': [
          {'fromMonth': '2026-11', 'day': 21},
          {'fromMonth': '2027-01', 'day': 1},
        ],
        'fixedPlan': {
          'firstDueDate': '2026-12-21', 'months': 30,
          'lastPayment': 1823731,
        },
      },
    ];

    expect(book.events(DateTime(2026, 12), asOf: DateTime(2026, 12, 23))
        .singleWhere((event) => !event.done).day, '2026-12-21');
    expect(book.events(DateTime(2027, 1), asOf: DateTime(2026, 12, 23))
        .singleWhere((event) => !event.done).day, '2027-01-01');
    expect(book.debtWindow(DateTime(2026, 12, 29), days: 3, lookback: 9)
        .map((event) => event.day), ['2026-12-21', '2027-01-01']);
  });

  test('Tháng trước mốc đầu và lịch cũ không có firstDueDate giữ ngày cũ', () {
    final book = Book();
    addTearDown(book.dispose);
    book.data['debts'] = [
      {
        'id': 'loan', 'name': 'Vay', 'kind': 'installment',
        'original': 30000000, 'balance': 30000000,
        'minimum': 1823731, 'createdAt': '2026-11-20',
        'repaymentType': 'installment', 'dueDay': 1,
        'dueDayHistory': [
          {'fromMonth': '2026-12', 'day': 21},
          {'fromMonth': '2027-01', 'day': 1},
        ],
        'fixedPlan': {'months': 30, 'lastPayment': 1823731},
      },
    ];
    expect(book.events(DateTime(2026, 11), asOf: DateTime(2026, 11, 22))
        .singleWhere((event) => !event.done).day, '2026-11-21');
    expect(book.events(DateTime(2027, 1), asOf: DateTime(2026, 11, 22))
        .singleWhere((event) => !event.done).day, '2027-01-01');
  });
}
