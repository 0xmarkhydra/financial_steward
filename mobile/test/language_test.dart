import 'package:app/book.dart';
import 'package:app/main.dart';
import 'package:app/language.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'chat_ui_test.dart' show AIChatApp, AIChatHome, NoDevice;

void main() {
  testWidgets('Picks a language on the login screen and remembers it', (t) async {
    SharedPreferences.setMockInitialValues({});
    addTearDown(() => chosenLanguage = null);
    t.view.physicalSize = const Size(390, 844);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.reset);
    t.binding.platformDispatcher.localesTestValue = const [Locale('en')];
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    expect(find.text('Sign in'), findsOneWidget);

    await t.tap(find.byTooltip('Change language'));
    await t.pumpAndSettle();
    await t.tap(find.text('Tiếng Việt'));
    await t.pumpAndSettle();
    expect(find.text('Đăng nhập'), findsOneWidget);
    expect(voiceLanguage, 'vi-VN');
    expect(
      Localizations.localeOf(t.element(find.text('Đăng nhập'))).languageCode,
      'vi',
    );

    chosenLanguage = null;
    await loadLanguage();
    expect(chosenLanguage, 'vi');
  });

  testWidgets('Ignores an unknown saved language', (t) async {
    SharedPreferences.setMockInitialValues({'cu.language': 'fr'});
    addTearDown(() => chosenLanguage = null);
    await loadLanguage();
    expect(chosenLanguage, isNull);
  });

  testWidgets('Changes the language from settings', (t) async {
    SharedPreferences.setMockInitialValues({});
    addTearDown(() => chosenLanguage = null);
    t.view.physicalSize = const Size(390, 1600);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.reset);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    await t.ensureVisible(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.tap(find.text('Khám phá bằng dữ liệu mẫu'));
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Cài đặt').first);
    await t.pumpAndSettle();
    await t.tap(find.text('Ngôn ngữ'));
    await t.pumpAndSettle();
    await t.tap(find.text('English'));
    await t.pumpAndSettle();
    expect(find.byTooltip('Settings'), findsWidgets);
  });

  testWidgets('Follows supported system languages in order while open', (
    t,
  ) async {
    t.view.physicalSize = const Size(390, 844);
    t.view.devicePixelRatio = 1;
    addTearDown(t.view.reset);
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    for (final (code, label, speech) in [
      ('en', 'Sign in', 'en-US'),
      ('ru', 'Войти', 'ru-RU'),
      ('zh', '登录', 'zh-CN'),
      ('vi', 'Đăng nhập', 'vi-VN'),
      ('fr', 'Đăng nhập', 'vi-VN'),
    ]) {
      t.binding.platformDispatcher.localesTestValue = [
        const Locale('de'),
        if (code == 'zh')
          const Locale.fromSubtags(languageCode: 'zh', scriptCode: 'Hans')
        else
          Locale(code),
        if (code != 'fr') const Locale('vi'),
      ];
      await t.pumpAndSettle();
      expect(find.text(label), findsOneWidget);
      expect(voiceLanguage, speech);
      expect(
        Localizations.localeOf(t.element(find.text(label))).languageCode,
        appLanguage,
      );
    }
  });

  for (final (code, pay, debt, close) in [
    ('en', 'To pay', 'Current debt', 'Close'),
    ('zh', '待付', '当前欠款', '关闭'),
    ('ru', 'К оплате', 'Текущий долг', 'Закрыть'),
  ]) {
    testWidgets('Overview card and its details are fully translated: $code', (t) async {
      addTearDown(() => chosenLanguage = null);
      addTearDown(t.view.reset);
      t.view.devicePixelRatio = 1;
      final accents = RegExp('[ăâđêôơưĂÂĐÊÔƠƯạảấầẩẫậắằẳẵặẹẻẽếềểễệỉịọỏốồổỗộớờởỡợụủứừửữựỳỵỷỹ]');
      void translated() {
        expect(t.takeException(), isNull);
        final left = t.widgetList<Text>(find.byType(Text)).map((x) => x.data ?? '')
            .where((x) => x != 'Cú Quản Gia' && accents.hasMatch(x.replaceAll('₫', '')));
        expect(left, isEmpty);
      }
      for (final size in const [Size(320, 580), Size(390, 844)]) {
        t.view.physicalSize = size;
        SharedPreferences.setMockInitialValues({});
        chosenLanguage = code;
        final book = Book(web: false, apiUrl: 'https://api.example.test', deviceSession: NoDevice(),
            client: MockClient((_) async => http.Response('{}', 200)));
        await t.pumpWidget(AIChatApp(book));
        await t.pumpAndSettle();
        final h = t.state<AIChatHome>(find.byType(AIChatApp));
        final now = book.today;
        h.update(() {
          h.active = true;
          h.day = now;
          book.token = 'test';
          book.userId = 'user';
          book.data = {
            'cashOpening': {'date': iso(now), 'amount': 1000000},
            'debts': [{'id': 'a', 'name': 'Loan A', 'kind': 'bank', 'original': 9000000, 'balance': 9000000,
              'createdAt': '2026-01-01', 'dueDay': DateTime(now.year, now.month + 1, 0).day, 'minimum': 1500000}],
          };
        });
        h.go(0);
        await t.pumpAndSettle();
        final more = tr('', 'Show more figures', '显示更多数据', 'Показать больше');
        await t.tap(find.byTooltip(more));
        await t.pumpAndSettle();
        expect(find.text(pay), findsWidgets);
        translated();
        await t.ensureVisible(find.text(debt));
        await t.pumpAndSettle();
        await t.tap(find.text(debt));
        await t.pumpAndSettle();
        expect(find.text('Loan A'), findsOneWidget);
        translated();
        await t.tap(find.byTooltip(close));
        await t.pumpAndSettle();
        await t.pumpWidget(const SizedBox());
      }
    });
  }
}
