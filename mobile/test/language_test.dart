import 'package:app/main.dart';
import 'package:app/language.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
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
