import 'dart:convert';
import 'package:app/book.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Giao thừa: nhắc đúng phần còn thiếu của kỳ tháng 1, không nhắc khi đã đủ', () {
    final b = Book();
    addTearDown(b.dispose);
    b.data['debts'] = [{
      'id':'bank','name':'Shinhan','balance':50000000,'minimum':2000000,
      'createdAt':'2026-12-12','dueDay':1,'repaymentType':'installment',
      'fixedPlan':{'firstDueDate':'2027-01-01','months':30,'lastPayment':2000000}
    }];
    final payment = <String,dynamic>{'debtId':'bank','period':'2027-01',
      'date':'2026-12-30','principal':500000,'interest':200000};
    b.data['payments'] = [payment];
    final now = DateTime.utc(2026,12,31,8);
    expect(b.checkIn(now), contains('Shinhan đến hạn ngày mai · ${money(1300000)}'));
    payment['principal'] = 1800000;
    expect(b.checkIn(now), isNot(contains('Shinhan')));
  });
  testWidgets('Mục tiêu: không chen vào nháp, không lặp khi đổi khung giờ', (t) async {
    SharedPreferences.setMockInitialValues({});
    FlutterSecureStorage.setMockInitialValues({});
    var requests = 0;
    final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
      client: MockClient((r) async {
        expect(r.url.queryParameters['owner'], 'user');
        requests++;
        return http.Response(jsonEncode({'revision': 3, 'notice': {
          'type':'savings','title':'Bike','date':'2026-12-31','status':'Today','detail':'Ready?'
        }}), 200);
      }));
    await t.pumpWidget(AIChatApp(book));
    await t.pumpAndSettle();
    final h = t.state<AIChatHome>(find.byType(AIChatApp));
    h.update(() {
      h.active = true;
      h.tab = 2;
      book.token = 'test';
      book.userId = 'user';
      book.revision = 3;
      book.data['savingsGoals'] = [{'name':'Bike','target':100000,'dueDate':'2027-01-01'}];
    });
    await t.pumpAndSettle();
    final noon = DateTime.utc(2026,12,31,12);
    h.message.text = 'draft';
    await h.offerCheckIn(at: noon);
    expect(requests, 0);
    h.message.clear();
    await Future.wait([h.offerCheckIn(at: noon), h.offerCheckIn(at: noon)]);
    await t.pumpAndSettle();
    expect(find.text('Xem mục tiêu'), findsOneWidget);
    expect(h.checkInPrompt, contains('Bike'));
    await h.offerCheckIn(at: noon.add(const Duration(hours: 7)));
    expect(requests, 1);
    expect(book.revision, 3);
  });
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
