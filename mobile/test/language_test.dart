import 'package:app/main.dart';
import 'package:app/language.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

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
}
