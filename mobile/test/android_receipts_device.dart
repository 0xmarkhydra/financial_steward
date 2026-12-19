// Run with flutter run -t test/android_receipts_device.dart on an offline,
// disposable emulator. Select Pictures/Screenshots containing Screenshot_Cu.png.
import 'package:app/main.dart' show transferDraft;
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

void main() async {
  WidgetsFlutterBinding.ensureInitialized();
  const channel = MethodChannel('cloud.financialsteward.app/receipts');
  runApp(const MaterialApp(home: Scaffold(body: Text('Chọn thư mục Screenshots'))));
  final tree = await channel.invokeMethod<String>('enable');
  if (tree == null) throw StateError('No folder selected');
  final scope = {'tree': tree};
  await channel.invokeMethod<bool>('grant', scope);
  try {
    final rows = await channel.invokeListMethod('cleanup', scope);
    final key = rows!.singleWhere((r) => r['name'] == 'Screenshot_Cu.png')['id'];
    if (rows.any((r) => !(r['name'] as String).startsWith('Screenshot_Cu'))) {
      throw StateError('Use an isolated test folder');
    }
    final seen = <String>{};
    var cursor = 0.0;
    while (true) {
      final scan = await channel.invokeMapMethod('scan', {...scope, 'value': cursor});
      for (final image in scan!['texts']) {
        if (!seen.add(image['asset']) ||
            transferDraft(image['text'], DateTime.now())?['amount'] != 250000) {
          throw StateError('Duplicate or incorrect draft');
        }
      }
      debugPrint("CU_ANDROID_BATCH ${scan['scanned']}");
      if (scan['more'] != true) break;
      if (scan['cursor'] <= cursor) throw StateError('No progress');
      cursor = scan['cursor'];
    }
    if (seen.length != rows.length) throw StateError('Skipped photos');
    final args = {...scope, 'value': [key]};
    final batch = await channel.invokeMapMethod('retryScan', args);
    final image = (batch!['texts'] as List).single;
    final draft = transferDraft(image['text'], DateTime.now());
    if (draft?['amount'] != 250000 || image['clear'] != false) {
      throw StateError('Incorrect receipt');
    }
    final preview = await channel.invokeMethod<Uint8List>('thumbnail', {...scope, 'value': key});
    if (preview == null || preview.isEmpty) throw StateError('Missing preview');
    debugPrint('CU_ANDROID_SCAN_OK');
    // Only request the system dialog for this synthetic file. Tap Cancel.
    if (await channel.invokeMethod<bool>('delete', args) != false) {
      throw StateError('Expected system cancellation');
    }
  } finally {
    await channel.invokeMethod<void>('disable', scope);
  }
  if (await channel.invokeListMethod('cleanup', scope) != null) throw StateError('Grant retained');
  debugPrint('CU_ANDROID_OCR_OK');
}
