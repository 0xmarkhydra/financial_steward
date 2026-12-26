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
  test('Sao kê bỏ nhắc kỳ cũ và giữ phần còn thiếu của kỳ đang trả', () {
    final book = Book();
    addTearDown(book.dispose);
    book.data['debts'] = [{
      'id':'loan','name':'Khoản vay','balance':1500000,'original':3000000,
      'createdAt':'2026-11-01','dueDay':1,'repaymentType':'installment',
      'installments': [
        for (final date in ['2026-12-21','2027-01-01','2027-02-01'])
          {'date':date,'principal':1000000,'interest':100000,'fee':10000},
      ],
    }];
    book.data['debtReconciliations'] = [{
      'debtId':'loan','asOf':'2026-12-23','before':3000000,'after':2000000,
      'nextDueDate':'2027-01-01','nextAmount':1110000,'paidPeriods':1,'totalPeriods':3,
    }];
    book.data['payments'] = [
      {'debtId':'loan','date':'2027-01-01','principal':500000,'interest':50000,'fee':10000},
    ];
    expect(book.debtWindow(DateTime(2026,12,20)).single.value,-1110000);
    expect(book.debtWindow(DateTime(2026,12,23)),isEmpty);
    expect(book.debtWindow(DateTime(2027,1,1)).single.value,-550000);
  });
}
