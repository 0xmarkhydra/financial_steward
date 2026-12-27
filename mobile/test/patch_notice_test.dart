import 'package:flutter/widgets.dart';
import 'package:app/main.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:shorebird_code_push/shorebird_code_push.dart';

class Engine implements ShorebirdUpdater {
  int current = 130;
  int? next;
  bool fail = false;
  @override
  bool get isAvailable => true;
  @override
  Future<Patch?> readCurrentPatch() async => Patch(number: current);
  @override
  Future<Patch?> readNextPatch() async =>
      next == null ? null : Patch(number: next!);
  @override
  Future<UpdateStatus> checkForUpdate({UpdateTrack? track}) async =>
      UpdateStatus.outdated;
  @override
  Future<void> update({UpdateTrack? track}) async {
    if (fail) throw Exception('offline');
    next = 131;
  }
}

void main() {
  testWidgets('Only announce real patches, once per version', (t) async {
    SharedPreferences.setMockInitialValues({'cu.lastShownPatch': 130});
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    final h = t.state<Home>(find.byType(Steward));
    final engine = Engine()..fail = true;
    h.updater = engine;
    await h.refreshPatch(checkNetwork: true);
    await t.pump();
    expect(h.showPatch, isFalse);
    h.update(() => h.active = true);
    engine.fail = false;
    await h.refreshPatch(checkNetwork: true);
    await t.pumpAndSettle();
    expect(find.textContaining('Bản #131 đã tải xong'), findsOneWidget);
    await t.tap(find.text('Đã hiểu'));
    await h.refreshPatch();
    await t.pumpAndSettle();
    expect(h.showPatch, isFalse);
    await t.pumpWidget(const SizedBox.shrink());
    await t.pumpWidget(const Steward());
    await t.pumpAndSettle();
    final restarted = t.state<Home>(find.byType(Steward));
    restarted.updater = engine..current = 131;
    await restarted.refreshPatch();
    await t.pump();
    expect(find.textContaining('Cú đã cập nhật lên bản #131'), findsOneWidget);
    await t.pump(const Duration(seconds: 7));
    await restarted.refreshPatch();
    expect(restarted.showPatch, isFalse);
    await t.pumpWidget(const SizedBox.shrink());
  });
}
