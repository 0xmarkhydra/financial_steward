import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Phí ngoài lịch không trừ vào gốc kỳ vay không lãi', () {
    final book = Book();
    addTearDown(book.dispose);
    book.data['debts'] = [
      {
        'id': 'loan', 'name': 'Vay', 'kind': 'personal',
        'original': 3000000, 'balance': 2500000, 'minimum': 2000000,
        'createdAt': '2026-12-01', 'dueDay': 31, 'interestFree': true,
        'repaymentType': 'installment',
      },
    ];
    book.data['payments'] = [
      {
        'id': 'p', 'debtId': 'loan', 'date': '2026-12-12',
        'principal': 500000, 'fee': 50000, 'interest': 0,
      },
    ];
    final rows = book.debtWindow(DateTime(2026, 12, 29), days: 3);
    expect(rows.single.value, -1500000);
    final now = DateTime(2026, 12, 29);
    expect(book.events(DateTime(2027, 1), asOf: now)
        .singleWhere((e) => !e.done).value, -1000000);
    expect(book.events(DateTime(2027, 2), asOf: now).where((e) => !e.done), isEmpty);
    expect(book.items('debts').single['balance'], 2500000);
    // The January projection must not turn December into an actual payment.
    expect(book.events(DateTime(2027, 1), asOf: DateTime(2027, 1, 2))
        .singleWhere((e) => !e.done).value, -2000000);
  });
  test('Sao kê thay kỳ dự phòng, không nhắc lại kỳ đã hoàn tất', () {
    final book = Book();
    addTearDown(book.dispose);
    book.data['debts'] = [{'id':'loan','name':'Vay','kind':'installment','original':30000000,'balance':29501270,'minimum':1900000,'createdAt':'2026-11-20','dueDay':1,'repaymentType':'installment'}];
    book.data['debtReconciliations'] = [{'debtId':'loan','asOf':'2026-12-23','before':30000000,'after':29501270,'nextDueDate':'2027-01-01','nextAmount':1823731,'paidPeriods':1,'totalPeriods':30}];
    final rows = book.debtWindow(DateTime(2026,12,29), days:3, lookback:30);
    expect(rows.single.day, '2027-01-01');
    expect(rows.single.value, -1823731);
    expect(book.events(DateTime(2029, 5), asOf: DateTime(2026, 12, 29)).single.value, -1900000);
    expect(book.events(DateTime(2029, 6), asOf: DateTime(2026, 12, 29)), isEmpty);
  });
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
