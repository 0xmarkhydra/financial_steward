import 'package:flutter/material.dart';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:url_launcher/url_launcher.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'book.dart';
part 'forms.dart';

void main() => runApp(const Steward());

class Steward extends StatefulWidget {
  const Steward({super.key});
  @override
  State<Steward> createState() => Home();
}

class Home extends State<Steward> {
  final b = Book();
  int tab = 0, filter = 0;
  bool dark = false, week = false, hide = false, busy = false;
  bool register = false, restoring = false, restoreFailed = false;
  bool active = const bool.fromEnvironment('DEMO');
  String query = '', error = '';
  final mail = TextEditingController(),
      password = TextEditingController(),
      message = TextEditingController();
  final chat = <String>[];
  late DateTime day;
  late BuildContext page;
  late List<Event> events;
  @override
  void initState() {
    super.initState();
    b.sample();
    day = b.today;
    if (!active && b.canRestore) {
      restoring = true;
      restoreSession();
    }
  }

  Future<void> restoreSession() async {
    update(() {
      restoring = true;
      restoreFailed = false;
      error = '';
    });
    try {
      final restored = await b.restoreSession();
      update(() {
        active = restored;
        day = b.today;
      });
    } catch (_) {
      update(() {
        restoreFailed = true;
        error =
            'Không thể kiểm tra phiên. Kết nối lại rồi thử lại; phiên chưa bị xóa.';
      });
    } finally {
      update(() => restoring = false);
    }
  }

  @override
  void dispose() {
    b.dispose();
    mail.dispose();
    password.dispose();
    message.dispose();
    super.dispose();
  }

  Color get card => dark ? const Color(0xff142238) : Colors.white;
  Color get green => Color(dark ? 0xff74e4c8 : 0xff007760);
  Color get red => Color(dark ? 0xffff9d85 : 0xffc84e36);
  Color get ink => Color(dark ? 0xfff0f6ff : 0xff142f35);
  Color get muted => Color(dark ? 0xffaabad0 : 0xff5d7277);
  Color get bg => Color(dark ? 0xff0b1628 : 0xfff3f6f5);
  Color get line => muted.withAlpha(34);
  String cash(int? n) =>
      hide
          ? '••••'
          : n == null
          ? 'Chưa thiết lập'
          : money(n);
  String signed(int n) => hide ? '••••' : '${n > 0 ? "+" : ""}${money(n)}';
  List<Event> get month =>
      events.where((x) => x.day.startsWith(iso(day).substring(0, 7))).toList();
  List<Event> on(DateTime t) => events.where((x) => x.day == iso(t)).toList();
  int sum(Iterable<Event> a, [int s = 0]) =>
      total(a.where((x) => s == 0 || x.value * s > 0).map((x) => x.value));
  Widget txt(
    String x, [
    double size = 14,
    Color? c,
    FontWeight w = FontWeight.w500,
  ]) => Text(
    x,
    style: TextStyle(
      fontSize: size,
      color: c ?? ink,
      fontWeight: w,
      height: 1.26,
      letterSpacing: -.24,
    ),
  );
  Widget fit(String x, [double size = 14, Color? c]) =>
      FittedBox(fit: BoxFit.scaleDown, child: txt(x, size, c, FontWeight.w700));
  Widget box(Widget child, {double pad = 14, Color? color}) => Container(
    padding: EdgeInsets.all(pad),
    decoration: BoxDecoration(
      color: color ?? card,
      borderRadius: BorderRadius.circular(22),
      border: Border.all(color: color == null ? line : Colors.transparent),
    ),
    child: child,
  );
  Widget row(Widget a, Widget z) => Row(
    mainAxisAlignment: MainAxisAlignment.spaceBetween,
    children: [Flexible(child: a), z],
  );
  Widget tap(Widget x, VoidCallback action) => Semantics(
    button: true,
    child: GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: action,
      child: x,
    ),
  );
  Widget gap([double n = 12]) => SizedBox(height: n);
  Widget title(String name) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 10),
    child: txt(name, 20, ink, FontWeight.bold),
  );
  Widget button(String label, VoidCallback fn) => SizedBox(
    width: double.infinity,
    child: FilledButton(onPressed: fn, child: Text(label)),
  );
  void update(VoidCallback fn) {
    if (mounted) setState(fn);
  }

  Future<void> openLegacy() async {
    if (!kIsWeb) return;
    try {
      if (await launchUrl(
        Uri.base.resolve('/legacy/'),
        webOnlyWindowName: '_self',
      ))
        return;
    } catch (_) {
      // Keep the failure visible rather than silently ignoring navigation.
    }
    update(
      () =>
          error =
              'Không thể mở bản tương thích. Truy cập /legacy/ trên trình duyệt.',
    );
  }

  void go(int i, [int f = 0]) => update(() {
    tab = i;
    filter = f;
    query = '';
  });
  void select(DateTime d) => update(() {
    day = d;
    week = true;
    tab = 0;
  });
  Future<void> run(Future<void> Function() fn) async {
    if (busy) return;
    update(() {
      busy = true;
      error = '';
    });
    try {
      await fn();
    } catch (e) {
      if (e is SessionApiError && e.status == 401 && active && !b.demo) {
        exitAccount();
      }
      error =
          e is SessionApiError
              ? e.message
              : e is String
              ? e
              : 'Không thể kết nối. Kiểm tra mạng và đồng bộ trước khi thử lại.';
    } finally {
      update(() {
        busy = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    events = b.events(day);
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'Quản gia',
      locale: const Locale('vi'),
      supportedLocales: const [Locale('vi')],
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      theme: ThemeData(
        fontFamily: "Roboto",
        useMaterial3: true,
        brightness: dark ? Brightness.dark : Brightness.light,
        scaffoldBackgroundColor: bg,
        colorSchemeSeed: const Color(0xff006e63),
        dividerColor: line,
        navigationBarTheme: NavigationBarThemeData(
          labelTextStyle: WidgetStatePropertyAll(
            TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: ink),
          ),
        ),
        listTileTheme: ListTileThemeData(
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(16),
          ),
          iconColor: muted,
        ),
        inputDecorationTheme: InputDecorationTheme(
          filled: true,
          fillColor: line,
          border: OutlineInputBorder(
            borderRadius: BorderRadius.circular(15),
            borderSide: BorderSide.none,
          ),
        ),
        filledButtonTheme: FilledButtonThemeData(
          style: FilledButton.styleFrom(
            backgroundColor: const Color(0xff06776a),
            foregroundColor: Colors.white,
            minimumSize: const Size(45, 48),
          ),
        ),
      ),
      home: Builder(
        builder: (ctx) {
          page = ctx;
          return Scaffold(
            body: SafeArea(
              child: Center(
                child: ConstrainedBox(
                  constraints: BoxConstraints(
                    maxWidth: active && tab == 0 ? 1120 : 760,
                  ),
                  child: AbsorbPointer(
                    absorbing: busy,
                    child: Column(
                      children: [
                        if (busy) const LinearProgressIndicator(),
                        if (error.isNotEmpty)
                          box(
                            row(
                              txt(error, 13, red),
                              IconButton(
                                onPressed: () => update(() => error = ''),
                                icon: const Icon(Icons.close),
                              ),
                            ),
                          ),
                        Expanded(
                          child:
                              restoring
                                  ? const Center(
                                    child: CircularProgressIndicator(),
                                  )
                                  : restoreFailed
                                  ? Center(
                                    child: Padding(
                                      padding: const EdgeInsets.all(24),
                                      child: Column(
                                        mainAxisSize: MainAxisSize.min,
                                        children: [
                                          txt(
                                            'Chưa thể khôi phục phiên đăng nhập',
                                            16,
                                          ),
                                          gap(),
                                          button('Thử lại', restoreSession),
                                        ],
                                      ),
                                    ),
                                  )
                                  : !active
                                  ? login()
                                  : [calendar, ledger, assistant][tab](),
                        ),
                        if (active)
                          Padding(
                            padding: const EdgeInsets.fromLTRB(12, 4, 12, 7),
                            child: ClipRRect(
                              borderRadius: BorderRadius.circular(34),
                              child: NavigationBar(
                                height: 62,
                                backgroundColor: card,
                                indicatorColor: green.withAlpha(32),
                                selectedIndex: tab,
                                onDestinationSelected: go,
                                destinations: const [
                                  NavigationDestination(
                                    icon: Icon(Icons.calendar_month_outlined),
                                    label: 'Lịch tài chính',
                                  ),
                                  NavigationDestination(
                                    icon: Icon(
                                      Icons.account_balance_wallet_outlined,
                                    ),
                                    label: 'Thu chi',
                                  ),
                                  NavigationDestination(
                                    icon: Icon(Icons.auto_awesome_outlined),
                                    label: 'Quản gia AI',
                                  ),
                                ],
                              ),
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget circle(IconData icon, VoidCallback fn, {bool white = false}) =>
      IconButton.filled(
        onPressed: fn,
        style: IconButton.styleFrom(
          backgroundColor: white ? Colors.white : Colors.white.withAlpha(40),
          foregroundColor: white ? const Color(0xff144440) : Colors.white,
        ),
        icon: Icon(icon, size: 22),
      );
  Widget hero() {
    final due = month.where((x) => !x.done);
    final end = DateTime(day.year, day.month + 1, 0);
    Widget metric(int sign) => Expanded(
      child: tap(
        Row(
          children: [
            CircleAvatar(
              radius: 15,
              backgroundColor: Colors.white12,
              child: Icon(
                sign > 0 ? Icons.south_west : Icons.north_east,
                color:
                    sign > 0
                        ? const Color(0xff97fddc)
                        : const Color(0xffffc29a),
                size: 17,
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  txt(
                    sign > 0 ? 'Còn phải thu' : 'Còn phải trả',
                    12,
                    Colors.white,
                  ),
                  fit(cash(sum(due, sign).abs()), 15, Colors.white),
                ],
              ),
            ),
          ],
        ),
        () => go(1, sign > 0 ? 1 : 2),
      ),
    );
    return Container(
      margin: const EdgeInsets.fromLTRB(12, 8, 12, 12),
      padding: const EdgeInsets.fromLTRB(18, 12, 18, 16),
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(28),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors:
              dark
                  ? const [Color(0xff163d44), Color(0xff102339)]
                  : const [Color(0xff10453f), Color(0xff086b5b)],
        ),
        boxShadow: [
          BoxShadow(
            color: const Color(0xff103f3a).withAlpha(32),
            blurRadius: 18,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        mainAxisAlignment: MainAxisAlignment.start,
        children: [
          row(
            tap(
              FittedBox(
                fit: BoxFit.scaleDown,
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    const Icon(Icons.sailing_rounded, color: Color(0xffbaf6e2)),
                    const SizedBox(width: 7),
                    txt('Quản gia', 19, Colors.white, FontWeight.bold),
                    const Icon(
                      Icons.keyboard_arrow_down,
                      color: Colors.white,
                      size: 18,
                    ),
                  ],
                ),
              ),
              settings,
            ),
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                circle(Icons.notifications_none_rounded, reminders),
                circle(Icons.add, () => entry(), white: true),
              ],
            ),
          ),
          gap(12),
          tap(
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                txt('Số dư hiện tại  ', 13, Colors.white),
                Icon(
                  hide
                      ? Icons.visibility_off_outlined
                      : Icons.visibility_outlined,
                  size: 16,
                  color: Colors.white,
                ),
              ],
            ),
            () => update(() => hide = !hide),
          ),
          FractionallySizedBox(
            widthFactor: 1,
            alignment: Alignment.centerLeft,
            child: Align(
              alignment: Alignment.centerLeft,
              child: fit(cash(b.cash(b.today, events)), 32, Colors.white),
            ),
          ),
          FractionallySizedBox(
            widthFactor: 1,
            child: Align(
              alignment: Alignment.centerLeft,
              child: fit(
                'Dự kiến cuối tháng  ${cash(b.cash(end, events, forecast: true))}',
                12,
                Colors.white,
              ),
            ),
          ),
          gap(14),
          box(
            Row(
              children: [
                metric(1),
                Container(
                  height: 30,
                  width: 1,
                  color: Colors.white24,
                  margin: const EdgeInsets.symmetric(horizontal: 10),
                ),
                metric(-1),
              ],
            ),
            pad: 11,
            color: Colors.white.withAlpha(31),
          ),
        ],
      ),
    );
  }

  Widget calendar() => LayoutBuilder(
    builder: (c, size) {
      final wide = size.maxWidth >= 720;
      final width = wide ? size.maxWidth * .53 : size.maxWidth;
      final height = ((size.maxHeight - 430) / 5).clamp(58.0, 76.0);
      final first = week ? day : DateTime(day.year, day.month);
      final start = DateTime(
        first.year,
        first.month,
        first.day - first.weekday + 1,
      );
      final cells =
          week
              ? 7
              : ((first.weekday -
                              1 +
                              DateTime(day.year, day.month + 1, 0).day) /
                          7)
                      .ceil() *
                  7;
      final panel = Column(
        children: [
          hero(),
          Container(
            margin: const EdgeInsets.fromLTRB(12, 0, 12, 12),
            padding: const EdgeInsets.fromLTRB(8, 8, 8, 4),
            decoration: BoxDecoration(
              color: card,
              borderRadius: BorderRadius.circular(24),
              border: Border.all(color: line),
            ),
            child: Column(
              children: [
                Row(
                  children: [
                    IconButton(
                      tooltip: 'Kỳ trước',
                      onPressed: () => movePeriod(-1),
                      icon: const Icon(Icons.chevron_left),
                    ),
                    Expanded(child: monthButton()),
                    IconButton(
                      tooltip: 'Kỳ sau',
                      onPressed: () => movePeriod(1),
                      icon: const Icon(Icons.chevron_right),
                    ),
                  ],
                ),
                Align(
                  alignment: Alignment.center,
                  child: SegmentedButton<bool>(
                    showSelectedIcon: false,
                    style: const ButtonStyle(
                      side: WidgetStatePropertyAll(BorderSide.none),
                      visualDensity: VisualDensity.compact,
                    ),
                    segments: const [
                      ButtonSegment(value: false, label: Text('Tháng')),
                      ButtonSegment(value: true, label: Text('Tuần')),
                    ],
                    selected: {week},
                    onSelectionChanged: (v) => update(() => week = v.first),
                  ),
                ),
                gap(12),
                Row(
                  children: [
                    for (final wd in ['T2', 'T3', 'T4', 'T5', 'T6', 'T7', 'CN'])
                      Expanded(
                        child: Center(
                          child: txt(wd, 12, wd == 'CN' ? red : muted),
                        ),
                      ),
                  ],
                ),
                gap(6),
                GestureDetector(
                  onHorizontalDragEnd: (e) {
                    final v = e.primaryVelocity ?? 0;
                    if (v.abs() < 80) return;
                    movePeriod(v < 0 ? 1 : -1);
                  },
                  child: Column(
                    children: [
                      for (int r = 0; r < cells; r += 7)
                        Container(
                          height: height,
                          decoration: BoxDecoration(
                            border: Border(top: BorderSide(color: line)),
                          ),
                          child: Row(
                            children: [
                              for (int i = 0; i < 7; i++)
                                Expanded(
                                  child: tile(
                                    DateTime(
                                      start.year,
                                      start.month,
                                      start.day + r + i,
                                    ),
                                  ),
                                ),
                            ],
                          ),
                        ),
                    ],
                  ),
                ),
                if (!week)
                  Padding(
                    padding: const EdgeInsets.only(top: 6),
                    child: Wrap(
                      spacing: 12,
                      runSpacing: 4,
                      alignment: WrapAlignment.center,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Container(
                              width: 10,
                              height: 10,
                              decoration: BoxDecoration(
                                color: muted.withAlpha(25),
                                borderRadius: BorderRadius.circular(3),
                              ),
                            ),
                            const SizedBox(width: 4),
                            txt('Đã qua', 11, muted),
                          ],
                        ),
                        Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Container(
                              width: 10,
                              height: 10,
                              decoration: BoxDecoration(
                                border: Border.all(color: green, width: 1.5),
                                borderRadius: BorderRadius.circular(3),
                              ),
                            ),
                            const SizedBox(width: 4),
                            txt('Hôm nay', 11, green),
                          ],
                        ),
                        Row(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Container(
                              width: 10,
                              height: 10,
                              decoration: BoxDecoration(
                                color: const Color(0xff076d64),
                                borderRadius: BorderRadius.circular(3),
                              ),
                            ),
                            const SizedBox(width: 4),
                            txt('Đang chọn', 11, muted),
                          ],
                        ),
                      ],
                    ),
                  ),
                SizedBox(
                  height: 34,
                  child: row(
                    FittedBox(
                      fit: BoxFit.scaleDown,
                      child: Row(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          txt('+ Thu   ', 12, green),
                          txt('− Chi    ', 12, red),
                          txt('k = nghìn · tr = triệu', 10, muted),
                        ],
                      ),
                    ),
                    TextButton(
                      onPressed: () => update(() => day = b.today),
                      child: Text('Về hôm nay · ${dm(b.today)}'),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      );
      final a = on(day);
      Widget stat(String label, int v, Color col) => Expanded(
        child: Column(
          children: [txt(label, 11, muted), gap(4), fit(cash(v), 13, col)],
        ),
      );
      final detail = Padding(
        padding: const EdgeInsets.symmetric(horizontal: 12),
        child: box(
          Column(
            children: [
              row(
                fit(
                  '${day == b.today ? "Hôm nay, " : ""}${dm(day)}  ·  ${a.length} khoản',
                  16,
                ),
                tap(
                  txt(week ? 'Cả tháng' : 'Chi tiết ›', 13, green),
                  () => update(() => week = !week),
                ),
              ),
              gap(),
              Row(
                children: [
                  stat('Thu', sum(a, 1), green),
                  stat('Chi', -sum(a, -1), red),
                  stat('Chênh lệch', sum(a), ink),
                ],
              ),
              if (week || wide) ...[
                gap(7),
                if (a.isEmpty) button('Thêm giao dịch', () => entry()),
                ...a.map(transaction),
                gap(6),
                row(
                  txt('Dự kiến cuối ngày', 12, muted),
                  fit(cash(b.cash(day, events, forecast: true))),
                ),
              ],
            ],
          ),
        ),
      );
      return ListView(
        key: ValueKey((week, day.month)),
        children:
            wide
                ? [
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      SizedBox(width: width, child: panel),
                      Expanded(child: detail),
                    ],
                  ),
                ]
                : [panel, detail, gap()],
      );
    },
  );
  Widget tile(DateTime d) {
    final selected = DateUtils.isSameDay(day, d);
    final today = DateUtils.isSameDay(b.today, d);
    final past = DateUtils.dateOnly(d).isBefore(DateUtils.dateOnly(b.today));
    final ghost = !week && d.month != day.month;
    final a = on(d);
    final dateColor =
        selected
            ? Colors.white
            : ghost
            ? muted.withAlpha(135)
            : today
            ? green
            : past
            ? muted
            : ink;
    final status =
        today
            ? 'Hôm nay'
            : past
            ? 'Đã qua'
            : 'Sắp tới';
    Widget amount(int n, Color color) => SizedBox(
      height: 16,
      child: n == 0 ? null : fit(hide ? '•••' : short(n), 12, color),
    );
    return Semantics(
      label: '${dm(d)}, $status',
      selected: selected,
      child: tap(
        Container(
          key: ValueKey('day-${iso(d)}'),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(12),
            color:
                selected
                    ? const Color(0xff076d64)
                    : !ghost && past
                    ? muted.withAlpha(dark ? 19 : 13)
                    : !ghost && today
                    ? green.withAlpha(22)
                    : null,
            border:
                !ghost && today
                    ? Border.all(
                      color: selected ? const Color(0xffb2ffdf) : green,
                      width: 1.5,
                    )
                    : null,
          ),
          padding: const EdgeInsets.symmetric(horizontal: 2),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              SizedBox(
                height: 20,
                child: Center(
                  child:
                      today && !ghost
                          ? FittedBox(
                            fit: BoxFit.scaleDown,
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                txt('${d.day}', 14, dateColor, FontWeight.w700),
                                const SizedBox(width: 3),
                                Container(
                                  width: 5,
                                  height: 5,
                                  decoration: BoxDecoration(
                                    color:
                                        selected
                                            ? const Color(0xffb2ffdf)
                                            : green,
                                    shape: BoxShape.circle,
                                  ),
                                ),
                              ],
                            ),
                          )
                          : txt('${d.day}', 14, dateColor, FontWeight.w600),
                ),
              ),
              amount(
                ghost ? 0 : sum(a, 1),
                selected ? const Color(0xffb2ffdf) : green,
              ),
              amount(
                ghost ? 0 : sum(a, -1),
                selected ? const Color(0xffffd3b2) : red,
              ),
            ],
          ),
        ),
        () => select(d),
      ),
    );
  }

  void movePeriod(int n) => update(() {
    day =
        week
            ? DateTime(day.year, day.month, day.day + 7 * n)
            : DateTime(day.year, day.month + n, 1);
  });

  Widget monthButton() => TextButton(
    onPressed: () async {
      final d = await pick(day);
      if (d != null) update(() => day = d);
    },
    child: fit('Tháng ${day.month}  ${day.year}', 18),
  );
  Widget transaction(Event e) {
    final positive = e.value > 0;
    final color = positive ? green : red;
    return tap(
      Container(
        padding: const EdgeInsets.symmetric(vertical: 9),
        decoration: BoxDecoration(border: Border(top: BorderSide(color: line))),
        child: Row(
          children: [
            CircleAvatar(
              radius: 17,
              backgroundColor: color.withAlpha(23),
              child: Icon(
                positive
                    ? Icons.south_west
                    : e.name.contains('thẻ')
                    ? Icons.credit_card
                    : Icons.north_east,
                size: 18,
                color: color,
              ),
            ),
            const SizedBox(width: 9),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    e.name,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                  txt(
                    '${e.day.substring(8)}/${e.day.substring(5, 7)} · ${e.done
                        ? "Đã xong"
                        : positive
                        ? "Chờ thu"
                        : "Cần trả"}',
                    11,
                    muted,
                  ),
                ],
              ),
            ),
            Flexible(
              child: Align(
                alignment: Alignment.centerRight,
                child: fit(signed(e.value), 14, color),
              ),
            ),
            Icon(Icons.chevron_right, size: 16, color: muted),
          ],
        ),
      ),
      () => showEvent(e),
    );
  }

  Widget ledger() {
    final a =
        month
            .where(
              (x) =>
                  [
                    true,
                    !x.done && x.value > 0,
                    !x.done && x.value < 0,
                    x.done,
                  ][filter] &&
                  x.name.toLowerCase().contains(query.toLowerCase()),
            )
            .toList();
    final paid = month.where((e) => e.done);
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        row(
          title('Thu chi'),
          IconButton.filled(
            onPressed: () => entry(),
            icon: const Icon(Icons.add),
          ),
        ),
        box(
          Column(
            children: [
              row(
                monthButton(),
                IconButton(
                  onPressed: () => update(() => hide = !hide),
                  icon: Icon(hide ? Icons.visibility_off : Icons.visibility),
                ),
              ),
              row(txt('Đã thu', 13, muted), fit(cash(sum(paid, 1)), 16, green)),
              gap(6),
              row(txt('Đã chi', 13, muted), fit(cash(-sum(paid, -1)), 16, red)),
              gap(),
              row(txt('Chênh lệch'), fit(signed(sum(paid)), 19)),
            ],
          ),
        ),
        gap(),
        modules(),
        gap(),
        TextField(
          onChanged: (v) => update(() => query = v),
          decoration: const InputDecoration(
            prefixIcon: Icon(Icons.search),
            hintText: 'Tìm giao dịch',
          ),
        ),
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Row(
            children: [
              for (int i = 0; i < 4; i++)
                Padding(
                  padding: const EdgeInsets.only(right: 5),
                  child: ChoiceChip(
                    showCheckmark: false,
                    label: Text(['Tất cả', 'Chờ thu', 'Cần trả', 'Đã xong'][i]),
                    selected: filter == i,
                    onSelected: (_) => update(() => filter = i),
                  ),
                ),
            ],
          ),
        ),
        gap(),
        box(
          Column(
            children: [
              row(txt('${a.length} giao dịch'), fit(signed(sum(a)))),
              gap(),
              if (a.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 22),
                  child: Column(
                    children: [
                      Icon(Icons.receipt_long_outlined, size: 34, color: muted),
                      gap(8),
                      txt('Không có giao dịch phù hợp', 14, muted),
                    ],
                  ),
                ),
              ...a.map(transaction),
            ],
          ),
        ),
      ],
    );
  }

  Widget assistant() => Column(
    children: [
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: 18),
        child: row(
          title('Quản gia AI'),
          IconButton(
            onPressed: () => update(chat.clear),
            icon: const Icon(Icons.refresh),
          ),
        ),
      ),
      Expanded(
        child: ListView(
          reverse: true,
          padding: const EdgeInsets.all(15),
          children: [
            Wrap(
              spacing: 6,
              children: [
                for (final q in [
                  'Lịch đáo thẻ',
                  'Cần thu',
                  'Cuối tháng',
                  'Ăn trưa 85k',
                ])
                  ActionChip(label: Text(q), onPressed: () => ask(q)),
              ],
            ),
            for (final x in chat.reversed)
              Padding(
                padding: const EdgeInsets.only(bottom: 9),
                child: Align(
                  alignment:
                      x.startsWith('Bạn ·')
                          ? Alignment.centerRight
                          : Alignment.centerLeft,
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 480),
                    child: box(
                      Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          txt(
                            x.startsWith('Bạn ·') ? 'Bạn' : 'Quản gia',
                            11,
                            muted,
                            FontWeight.w700,
                          ),
                          gap(5),
                          txt(x.startsWith('Bạn ·') ? x.substring(6) : x),
                        ],
                      ),
                      color: x.startsWith('Bạn ·') ? green.withAlpha(28) : card,
                    ),
                  ),
                ),
              ),
            box(
              Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  fit('Hôm nay, ${dm(b.today)}', 18),
                  gap(),
                  txt('Các khoản đang chờ', 13, muted),
                  gap(),
                  ...on(b.today).where((x) => !x.done).map(transaction),
                  button('Xem trên lịch', () => select(b.today)),
                ],
              ),
            ),
            Center(
              child: txt('Trợ lý mô phỏng · Xác nhận trước khi lưu', 12, muted),
            ),
            gap(),
          ],
        ),
      ),
      Padding(
        padding: const EdgeInsets.all(12),
        child: TextField(
          controller: message,
          onSubmitted: ask,
          decoration: InputDecoration(
            hintText: 'Hỏi hoặc ghi thu chi…',
            suffixIcon: IconButton(
              onPressed: () => ask(message.text),
              icon: const Icon(Icons.send_rounded),
            ),
          ),
        ),
      ),
    ],
  );
  void ask(String input) {
    message.clear();
    final s = input.trim().toLowerCase();
    if (s.isEmpty) return;
    final m = RegExp(
      r'^(.+?)\s+(\d+(?:[.,]\d+)?)\s*(k|tr|triệu|đ)?$',
    ).firstMatch(s);
    if (m != null) {
      entry(
        name: m[1]!,
        value:
            (double.parse(m[2]!.replaceAll(',', '.')) *
                    ({'k': 1000, 'tr': 1000000, 'triệu': 1000000}[m[3]] ?? 1))
                .round(),
        income: s.startsWith('thu '),
        date: b.today,
      );
      return;
    }
    final a = month.where(
      (x) =>
          !x.done &&
          (s.contains('thẻ')
              ? x.name.contains('thẻ')
              : s.contains('thu')
              ? x.value > 0
              : x.value < 0),
    );
    update(
      () => chat.addAll([
        'Bạn · $input',
        s.contains('cuối tháng')
            ? 'Dự kiến cuối tháng ${day.month} còn ${cash(b.cash(DateTime(day.year, day.month + 1, 0), events, forecast: true))}'
            : a.isEmpty
            ? 'Không có khoản phù hợp.'
            : a
                .map(
                  (x) =>
                      '${dm(DateTime.parse(x.day))}  ${x.name}  ${signed(x.value)}',
                )
                .join('\n'),
      ]),
    );
  }
}
