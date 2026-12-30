/// A book keeps one currency. Every amount in the book is a whole number of its
/// smallest unit: đồng for VND, cents for the others.
const ledgerCurrencies = {'VND': '₫', 'USD': '\$', 'EUR': '€', 'CNY': '¥', 'RUB': '₽'};

/// Set by [Book.data] whenever a book is loaded.
String ledgerCurrency = 'VND';
bool get hasCents => ledgerCurrency != 'VND';
String get currencySymbol => ledgerCurrencies[ledgerCurrency]!;

String digits(int x) => x.abs().toString().replaceAllMapped(
  RegExp(r'(\d)(?=(\d{3})+$)'),
  (m) => '${m[1]}.',
);

String money(int n) {
  final sign = n < 0 ? '−' : '';
  if (!hasCents) return '$sign${digits(n)} ₫';
  final cents = n.abs() % 100;
  final text = digits(n.abs() ~/ 100).replaceAll('.', ',') +
      (cents == 0 ? '' : '.${cents.toString().padLeft(2, '0')}');
  return ledgerCurrency == 'RUB' ? '$sign$text ₽' : '$sign$currencySymbol$text';
}

String short(int n) {
  final x = n.abs() / (hasCents ? 100 : 1);
  final unit = x >= 1000000000 ? 1000000000 : x >= 1000000 ? 1000000 : x >= 1000 ? 1000 : 1;
  var amount = (x / unit)
      .toStringAsFixed(hasCents ? 2 : 3)
      .replaceAll(RegExp(r'\.?0+$'), '');
  if (!hasCents) amount = amount.replaceAll('.', ',');
  final names = hasCents
      ? const {1000000000: 'B', 1000000: 'M', 1000: 'k', 1: ''}
      : const {1000000000: 'tỷ', 1000000: 'tr', 1000: 'k', 1: ''};
  return '${n < 0 ? "−" : "+"}$amount${names[unit]}';
}

/// Text for an amount field, without the symbol.
String amountText(int n) {
  if (!hasCents) return digits(n);
  final cents = n.abs() % 100;
  return '${n.abs() ~/ 100}${cents == 0 ? '' : '.${cents.toString().padLeft(2, '0')}'}';
}

/// Reads an amount field back into smallest units.
int? parseAmount(String text) {
  if (!hasCents) return int.tryParse(text.replaceAll('.', ''));
  final m = RegExp(r'^(\d{1,12})(?:[.,](\d{0,2}))?$').firstMatch(text.trim());
  return m == null ? null : int.parse(m[1]!) * 100 + int.parse((m[2] ?? '').padRight(2, '0'));
}

final maskedAmount = RegExp(r'[$€¥]\d[\d.,]*|\d[\d.,]* ?[₫₽]');

const _scales = {
  'k': 1000, 'nghìn': 1000, 'ngàn': 1000, 'thousand': 1000, 'тыс': 1000, '千': 1000,
  '万': 10000,
  'tr': 1000000, 'triệu': 1000000, 'million': 1000000, 'mln': 1000000, 'млн': 1000000,
  'tỷ': 1000000000, 'tỉ': 1000000000,
};
const _names = {
  'USD': r'us\$|usd|\$|đô la mỹ|đô mỹ|đô la|đô|dollars?|bucks|долларов|доллара|доллар|美元',
  'EUR': r'eur|€|euros?|евро|欧元',
  'CNY': r'cny|rmb|¥|￥|nhân dân tệ|tệ|yuan|юаней|юаня|юань|人民币|元|块',
  'RUB': r'rub|₽|rúp|rubles?|roubles?|рублей|рубля|рубль|руб\.?|卢布',
};
final _notMoneyAfter = RegExp(
  r'^(?:[/:%]|-\d|\s?(?:%|phần trăm|percent|проц|tháng|ngày|năm|tuần|giờ|phút|kỳ|lần|người|kg|gram|g|ml|lít|km|m2|cái|chiếc|suất|ly|cốc|tô|months?|days?|years?|weeks?|hours?|people|times)(?![\p{L}\d]))',
  unicode: true,
);
final _notMoneyBefore = RegExp(
  r'(?:[/:#]|\d-|(?:^|[^\p{L}])(?:ngày|tháng|năm|quý|tuần|kỳ|lúc|khoản|số|thứ|mục|lần|tầng|phòng|trong|mã|dòng|đuôi|year|month|day|in|at|no|number|option|item)\s?)$',
  unicode: true,
);
final _segmentEnd = RegExp(r'^(?:\s(?:hôm nay|hôm qua|nhé|nha|rồi|today|yesterday|сегодня|вчера))?[.!\s]*(?:[,;\n]|$)');

/// Amounts a person named in a book with cents. Mirrors currency.go on the
/// server, which reads the same message.
List<({int start, int end, int value})> centAmounts(String text) {
  final names = _names[ledgerCurrency];
  if (names == null) return const [];
  final group = ledgerCurrency == 'RUB' ? r'[., \u00a0\u202f]' : '[.,]';
  final pattern = RegExp(
    '(?<![\\p{L}\\d.,_@])(?:($names)\\s?)?(\\d+(?:$group\\d{3})*(?:[.,]\\d+)?)(?!\\d)'
    '(?:\\s?(${_scales.keys.join('|')})\\.?(?![\\p{L}\\d]))?(?:\\s?($names)(?![\\p{Script=Latin}\\p{Script=Cyrillic}\\d]))?',
    unicode: true,
    caseSensitive: false,
  );
  final found = <({int start, int end, int value})>[], small = <({int start, int end, int value})>[];
  for (final m in pattern.allMatches(text)) {
    final named = m[1] != null || m[4] != null;
    final before = text.substring(0, m.start), after = text.substring(m.end);
    if (!named && (_notMoneyBefore.hasMatch(before) || _notMoneyAfter.hasMatch(after))) continue;
    if (RegExp(r'^\p{L}', unicode: true).hasMatch(after) && !(m[4] != null)) continue;
    var number = m[2]!.replaceAll(RegExp(r'[ \u00a0\u202f]'), ''), fraction = '';
    final plain = !number.contains(RegExp('[.,]'));
    final at = number.lastIndexOf(RegExp('[.,]'));
    if (at >= 0) {
      final tail = number.substring(at + 1), mark = number[at];
      final other = number.replaceAll(mark, '').contains(RegExp('[.,]'));
      if (mark.allMatches(number).length == 1 && (tail.length <= 2 || other)) {
        number = number.substring(0, at);
        fraction = tail;
      } else if (tail.length != 3 || m[3] != null) {
        continue;
      }
    }
    if (fraction.length > 2) continue;
    final units = double.tryParse('${number.replaceAll(RegExp('[.,]'), '')}.${fraction}0');
    if (units == null) continue;
    final value = (units * (_scales[m[3]?.toLowerCase()] ?? 1) * 100).round();
    if (value > 9000000000000000) continue;
    final amount = (start: m.start, end: m.end, value: value);
    if (!named && plain && m[3] == null) {
      if (number.length > 9 || number.startsWith('0')) continue;
      if (number.length < 4) {
        if (before.contains(RegExp(r'\p{L}', unicode: true)) && _segmentEnd.hasMatch(after)) small.add(amount);
        continue;
      }
    }
    found.add(amount);
  }
  // "Ăn trưa 12" names a price only when nothing else in the message does.
  return found.isEmpty && !text.contains(RegExp('[?？]')) ? small : found;
}
