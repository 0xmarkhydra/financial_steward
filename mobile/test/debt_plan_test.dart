import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  J book() => {
    'debts': <J>[{'id': 'loan', 'name': 'Shinhan – khoản vay 2023', 'lender': 'Shinhan', 'balance': 100},
      {'id': 'card', 'name': 'Shinhan – thẻ tín dụng (tạm tính)', 'lender': 'Shinhan', 'balance': 1}],
    'cashPlans': <J>[
      {'id': 'dec', 'title': 'Shinhan – trả góp khoản vay 2023 (kỳ 29/12)', 'direction': 'out', 'amount': 2335187, 'dueDate': '2026-12-29', 'status': 'planned'},
      {'id': 'jan', 'title': 'Shinhan – dự trù', 'direction': 'out', 'amount': 2350000, 'dueDate': '2027-01-29', 'status': 'planned'},
    ],
  };
  final paid = <String, dynamic>{'id': 'pay', 'date': '2026-12-29', 'principal': 1515428, 'interest': 834572, 'fee': 0};
  List<Object?> statuses(J d) => [for (final p in d['cashPlans']) p['status']];

  test('trả nợ đóng đúng kỳ dự trù, không đụng kỳ sau', () {
    final d = book();
    closeDebtPlan(d, d['debts'].first, paid);
    expect(statuses(d), ['completed', 'planned']);
    expect(d['cashPlans'].first['linkedTransactionId'], 'pay');
  });
  test('không đóng khi mơ hồ', () {
    for (final change in <void Function(J)>[
      (d) => d['cashPlans'].first['amount'] = 1000000,
      (d) => d['cashPlans'].first['title'] = 'Tiền nhà',
      (d) => d['cashPlans'].last['dueDate'] = '2026-12-30',
      (d) => d['cashPlans'].first['title'] = 'Shinhan kỳ 29/12',
      (d) => d['cashPlans'].first['title'] = 'Phường Shinhan – khoản vay 2023',
    ]) {
      final d = book();
      change(d);
      closeDebtPlan(d, d['debts'].first, paid);
      expect(statuses(d), ['planned', 'planned']);
    }
  });
}
