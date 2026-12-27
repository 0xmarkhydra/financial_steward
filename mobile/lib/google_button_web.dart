import 'package:flutter/widgets.dart';
import 'package:google_sign_in_web/web_only.dart' as google;

// The key redraws Google's own button when the language changes.
Widget renderButton(String language) => KeyedSubtree(
  key: ValueKey(language),
  child: google.renderButton(
    configuration: google.GSIButtonConfiguration(
      locale: language == 'zh' ? 'zh_CN' : language,
    ),
  ),
);
