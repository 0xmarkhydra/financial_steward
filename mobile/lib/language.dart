import 'package:flutter/widgets.dart';
import 'package:shared_preferences/shared_preferences.dart';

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

const languageNames = {
  'vi': 'Tiếng Việt',
  'en': 'English',
  'zh': '中文',
  'ru': 'Русский',
};

const _languageKey = 'cu.language';

/// The language picked in the app; null follows the device.
String? chosenLanguage;

Future<void> loadLanguage() async {
  try {
    final saved = (await SharedPreferences.getInstance()).getString(_languageKey);
    if (languageNames.containsKey(saved)) chosenLanguage = saved;
  } catch (_) {
    // Storage may be disabled in private browsing.
  }
}

Future<bool> saveLanguage(String code) async {
  try {
    return await (await SharedPreferences.getInstance()).setString(_languageKey, code);
  } catch (_) {
    return false;
  }
}

String get appLanguage =>
    chosenLanguage ??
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
