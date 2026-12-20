import 'package:flutter/widgets.dart';

const supportedLanguages = [
  Locale('vi'),
  Locale('en'),
  Locale('zh'),
  Locale('ru'),
];

Locale resolveLanguage(List<Locale>? preferences, Iterable<Locale> supported) {
  for (final preference in preferences ?? const <Locale>[]) {
    for (final locale in supported) {
      if (locale.languageCode == preference.languageCode) return locale;
    }
  }
  return supported.first;
}

String get appLanguage =>
    resolveLanguage(
      WidgetsBinding.instance.platformDispatcher.locales,
      supportedLanguages,
    ).languageCode;

String get voiceLanguage => switch (appLanguage) {
  'zh' => 'zh-CN',
  'en' => 'en-US',
  'ru' => 'ru-RU',
  _ => 'vi-VN',
};

String tr(String vi, String en, String zh, String ru) => switch (appLanguage) {
  'zh' => zh,
  'en' => en,
  'ru' => ru,
  _ => vi,
};
