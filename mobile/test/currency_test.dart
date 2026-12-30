import 'package:app/book.dart';
import 'dart:convert';
import 'package:app/device_session.dart';
import 'package:app/main.dart';
import 'package:flutter/material.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

class App extends Steward {
  const App(this.book, {super.key});
  final Book book;
  @override
  State<Steward> createState() => AppHome();
}

class AppHome extends Home {
  @override
  Book get b => (widget as App).book;
  @override
  Future<String?> aiSharing({bool settings = false}) => Future.value('Test AI');
}

class NoDevice extends DeviceSession {
  @override
  bool get supported => false;
}

void main() {
  tearDown(() => ledgerCurrency = 'VND');

  test('đồng keeps its format', () {
    expect(money(-1250000), '−1.250.000 ₫');
    expect(short(1250000), '+1,25tr');
    expect(parseAmount('1.250'), 1250);
    expect(amountText(1250), '1.250');
  });

  test('other currencies show and read cents', () {
    for (final (code, text) in [('USD', '−\$1,250.05'), ('EUR', '−€1,250.05'), ('CNY', '−¥1,250.05'), ('RUB', '−1,250.05 ₽')]) {
      ledgerCurrency = code;
      expect(money(-125005), text);
      expect(money(-125005).replaceAll(maskedAmount, '••'), '−••');
    }
    ledgerCurrency = 'USD';
    expect(money(120000), '\$1,200');
    expect(short(-1250), '−12.5');
    expect(short(125000), '+1.25k');
    for (final (text, value) in [('12', 1200), ('12.', 1200), ('12.5', 1250), ('12,05', 1205), ('0.99', 99)]) {
      expect(parseAmount(text), value, reason: text);
    }
    expect(parseAmount('12.345'), isNull);
    expect(parseAmount('x'), isNull);
    for (final n in [1, 99, 100, 1250, 120000]) {
      expect(parseAmount(amountText(n)), n);
    }
  });

  test('reads the amounts a person types', () {
    ledgerCurrency = 'USD';
    for (final (text, values) in [
      ('ăn trưa 12.50', [1250]),
      ('ăn trưa \$12.50 hôm nay', [1250]),
      ('ăn trưa 12,5 usd', [1250]),
      ('ăn trưa 12', [1200]),
      ('ăn trưa 12, cà phê 5', [1200, 500]),
      ('thuê nhà 2k', [200000]),
      ('mua laptop 1,299.99', [129999]),
      ('nhận lương 3250', [325000]),
      ('mua 2 áo \$30', [3000]),
      ('trả 20 đô la', [2000]),
      ('mua 2 áo', <int>[]),
      ('kỳ 3', <int>[]),
      ('còn đủ cho 3 không?', <int>[]),
      ('ngày 25/12/2026 chi 9.99', [999]),
      ('ghi giao dịch ngày 2026-12-27: phở 11', [1100]),
      ('lãi 12.5%/năm', <int>[]),
      ('12 usdt', <int>[]),
    ]) {
      expect([for (final a in centAmounts(text)) a.value], values, reason: text);
    }
    ledgerCurrency = 'RUB';
    expect(centAmounts('аренда 45 000 руб.').single.value, 4500000);
    ledgerCurrency = 'CNY';
    expect(centAmounts('吃饭 3.2元').single.value, 320);
  });

  test('the loaded book decides the currency until it has amounts', () {
    final b = Book();
    b.data = {'version': 1, 'transactions': [], 'preferences': {'strategy': 'avalanche', 'currency': 'EUR'}};
    expect(ledgerCurrency, 'EUR');
    expect(b.currencyOpen, isFalse);
    b.token = 'test-session';
    expect(b.currencyOpen, isTrue);
    b.data = {...b.data, 'transactions': [{'id': 'a', 'amount': 1}]};
    expect(b.currencyOpen, isFalse);
    b.data = {};
    expect(ledgerCurrency, 'VND');
  });

  group('màn hình', () {
    late J book;
    late J action;
    late List<J> puts;

    Future<AppHome> open(WidgetTester t, {String currency = 'USD', J? proposal}) async {
      FlutterSecureStorage.setMockInitialValues({});
      t.view.devicePixelRatio = 1;
      t.view.physicalSize = const Size(393, 852);
      addTearDown(t.view.reset);
      puts = [];
      action = {'name': 'record_transaction', 'arguments': proposal, 'signature': 'test'};
      book = {'version': 1, 'transactions': <J>[], 'preferences': {'strategy': 'avalanche', 'monthlyIncome': 0, 'essentials': 0, 'reserve': 0, 'currency': currency}};
      http.Response reply(Object body) => http.Response(jsonEncode(body), 200, headers: {'content-type': 'application/json; charset=utf-8'});
      final b = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(), client: MockClient((r) async {
        if (r.url.path.endsWith('/state')) {
          if (r.method == 'PUT') {
            puts.add(jsonDecode(utf8.decode(r.bodyBytes)));
            book = puts.last['data'];
            return reply({'revision': puts.length});
          }
          return reply({'revision': puts.length + 1, 'data': book});
        }
        if (r.url.path.endsWith('/confirm')) {
          book = {...book, 'transactions': [{'id': 'new', ...proposal!}]};
          return reply({'saved': true, 'transactionIds': ['new']});
        }
        if (r.url.path.endsWith('/ai/chat')) return reply({'proposal': {'message': 'Check', 'title': '', 'dueAt': '', 'timeZone': '', 'action': action}});
        return reply({});
      }));
      await t.pumpWidget(App(b));
      await t.pumpAndSettle();
      final home = t.state<AppHome>(find.byType(App));
      home.update(() {
        home.active = true;
        home.tab = 2;
        b.token = 'test-session';
        b.userId = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
        b.data = book;
      });
      await t.pumpAndSettle();
      return home;
    }

    for (final (text, amount) in [('ăn trưa 12.50', 1250), ('ăn trưa 12', 1200), ('ăn trưa \$9.99', 999)]) {
      testWidgets('chat "$text" được ghi đúng cent', (t) async {
        final home = await open(t, proposal: {'type': 'expense', 'category': 'Ăn uống', 'amount': amount, 'date': iso(DateTime.now())});
        await t.enterText(find.byKey(const ValueKey('assistant-input')), text);
        await t.pump();
        await t.tap(find.byTooltip('Gửi tin nhắn'));
        await t.pumpAndSettle();
        expect(book['transactions'].single['amount'], amount);
        expect(home.chat.last, contains('Đã ghi sổ'));
        expect(find.textContaining('₫'), findsNothing);
        expect(find.textContaining(money(amount)), findsWidgets);
      });
    }

    testWidgets('Cú không tự ghi khi số tiền khác lời nhắn', (t) async {
      await open(t, proposal: {'type': 'expense', 'category': 'Ăn uống', 'amount': 12500, 'date': iso(DateTime.now())});
      await t.enterText(find.byKey(const ValueKey('assistant-input')), 'ăn trưa 12.50');
      await t.pump();
      await t.tap(find.byTooltip('Gửi tin nhắn'));
      await t.pumpAndSettle();
      expect(book['transactions'], isEmpty);
    });

    testWidgets('biểu mẫu nhập được số lẻ', (t) async {
      final home = await open(t);
      home.entry(name: 'Cà phê', value: 450, date: home.b.today);
      await t.pumpAndSettle();
      final field = find.widgetWithText(TextFormField, '4.50');
      expect(field, findsOneWidget);
      await t.enterText(field, '4,75');
      await t.enterText(find.widgetWithText(TextFormField, '4,75'), '4,755');
      expect(find.widgetWithText(TextFormField, '4,75'), findsOneWidget);
      await t.tap(find.text('Lưu'));
      await t.pumpAndSettle();
      expect(puts.single['data']['transactions'].single['amount'], 475);
    });

    testWidgets('chọn loại tiền trước khoản đầu tiên', (t) async {
      final home = await open(t, currency: 'VND');
      await t.tap(find.text('Loại tiền: VND'));
      await t.pumpAndSettle();
      await t.tap(find.text('Euro'));
      await t.pumpAndSettle();
      expect(puts.single['data']['preferences']['currency'], 'EUR');
      expect(ledgerCurrency, 'EUR');
      expect(find.text('Loại tiền: EUR'), findsOneWidget);
      home.update(() => home.b.data = {...home.b.data, 'transactions': [{'id': 'a', 'type': 'expense', 'category': 'Ăn uống', 'amount': 100, 'date': iso(DateTime.now())}]});
      await t.pumpAndSettle();
      expect(find.text('Loại tiền: EUR'), findsNothing);
    });
  });
}
