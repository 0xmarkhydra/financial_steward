import 'dart:async';
import 'dart:ui';
import 'package:flutter_test/flutter_test.dart';

Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  final binding = TestWidgetsFlutterBinding.ensureInitialized();
  setUp(() {
    binding.platformDispatcher.localesTestValue = const [Locale('vi')];
    addTearDown(binding.platformDispatcher.clearLocalesTestValue);
  });
  await testMain();
}
