import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Dư nợ theo ngày loại bỏ đối soát và thanh toán sau ngày xem', () {
    final book = Book();
    addTearDown(book.dispose);
    book.data['debts'] = [{'id': 'loan', 'balance': 28500000}];
    book.data['payments'] = [{'id': 'p', 'debtId': 'loan', 'date': '2027-01-01', 'principal': 500000}];
    book.data['debtReconciliations'] = [
      {'id': 'r1', 'debtId': 'loan', 'asOf': '2026-12-23', 'before': 30000000, 'after': 29500000},
      {'id': 'r2', 'debtId': 'loan', 'asOf': '2027-01-02', 'before': 29000000, 'after': 28500000},
    ];
    expect(book.paymentsThrough('2026-12-22').balances['loan'], 30000000);
    expect(book.paymentsThrough('2026-12-23').balances['loan'], 29500000);
    expect(book.paymentsThrough('2027-01-01').balances['loan'], 29000000);
    expect(book.paymentsThrough('2027-01-02').balances['loan'], 28500000);
  });
}
