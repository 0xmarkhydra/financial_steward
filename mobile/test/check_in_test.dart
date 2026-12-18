import 'package:app/book.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Cú ưu tiên hạn gần, cảnh báo ngân sách và chỉ cộng chi hôm nay', () {
    final b = Book()..sample();
    addTearDown(b.dispose);
    b.data['cashPlans'] = [
      {'title':'Tiền nhà','amount':5000000,'dueDate':'2026-12-13','direction':'out','status':'planned'},
    ];
    b.data['transactions'] = [
      {'type':'expense','date':'2026-12-11','amount':2400000,'category':'Ăn uống'},
      {'type':'expense','date':'2026-12-12','amount':40000,'category':'Ăn uống'},
      {'type':'income','date':'2026-12-12','amount':500000,'category':'Lương'},
    ];
    String? at(int h) => b.checkIn(DateTime(2026,12,12,h));
    expect(at(7), isNull);
    expect(at(8), contains('Tiền nhà'));
    expect(at(13), contains(money(2440000)));
    expect(at(20), contains(money(40000)));
    expect(at(22), isNull);
  });
}
