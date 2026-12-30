part of 'main.dart';

extension PatchNotice on Home {
  String get patchText {
    if (readyPatch != null) {
      return tr(
        'Đã tải bản #$readyPatch. Đóng hẳn rồi mở lại Cú để áp dụng.',
        'Update #$readyPatch is ready. Close and reopen Cú to apply it.',
        '更新 #$readyPatch 已就绪。请关闭并重新打开 Cú。',
        'Обновление №$readyPatch готово. Закройте и снова откройте Cú.',
      );
    }
    if (downloadingPatch) {
      return tr(
        'Đang tải bản cập nhật…',
        'Downloading update…',
        '正在下载更新…',
        'Загрузка обновления…',
      );
    }
    return tr(
      'Cú đã cập nhật lên bản #$runningPatch',
      'Cú updated to #$runningPatch',
      'Cú 已更新至 #$runningPatch',
      'Cú обновлено до №$runningPatch',
    );
  }

  Future<void> refreshPatch({bool checkNetwork = false}) async {
    final engine = updater;
    if (engine == null || !engine.isAvailable || checkingPatch) return;
    checkingPatch = true;
    try {
      if (defaultTargetPlatform == TargetPlatform.iOS && installedBuild == null) {
        try {
          installedBuild = await _photos.invokeMethod<String>('buildNumber');
        } on MissingPluginException { /* Legacy releases display only their patch. */ }
      }
      final current = (await engine.readCurrentPatch())?.number;
      var next = (await engine.readNextPatch())?.number;
      if (!mounted) return;
      runningPatch = current;
      if (next == null || next == current) {
        if (current != null) {
          final prefs = await SharedPreferences.getInstance();
          final key = installedBuild == null ? 'cu.lastShownPatch' : 'cu.lastShownPatch.$installedBuild';
          if (!mounted) return;
          if (prefs.getInt(key) != current) {
            update(() => showPatch = true);
            patchFade?.cancel();
            patchFade = Timer(
              const Duration(seconds: 6),
              () => update(() => showPatch = false),
            );
            await prefs.setInt(key, current);
          }
        }
        if (!mounted) return;
        if (!checkNetwork) {
          // Give the engine's automatic startup download a head start.
          patchCheck?.cancel();
          patchCheck = Timer(
            const Duration(seconds: 12),
            () => refreshPatch(checkNetwork: true),
          );
          return;
        }
        final now = DateTime.now();
        if (lastPatchCheck != null &&
            now.difference(lastPatchCheck!) < const Duration(hours: 1))
          return;
        lastPatchCheck = now;
        final status = await engine.checkForUpdate();
        if (!mounted) return;
        if (status == UpdateStatus.outdated) {
          patchFade?.cancel();
          update(() => showPatch = downloadingPatch = true);
          await engine.update();
        }
        next = (await engine.readNextPatch())?.number;
      }
      if (mounted && next != null && next != current && next != readyPatch) {
        patchFade?.cancel();
        update(() {
          readyPatch = next;
          showPatch = true;
          patchModalShown = false;
        });
        if (active) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (mounted && !deviceLocked && !obscured) showPatchRestartModal();
          });
        }
      }
    } catch (_) {
      // Offline or engine unavailable: never block login or claim success.
      lastPatchCheck = null;
    } finally {
      checkingPatch = false;
      if (mounted && downloadingPatch) {
        update(() {
          downloadingPatch = false;
          if (readyPatch == null) showPatch = false;
        });
      }
    }
  }

  void showPatchRestartModal() {
    if (readyPatch == null || patchModalShown || !mounted) return;
    patchModalShown = true;
    showDialog<void>(
      context: page,
      barrierDismissible: false,
      builder: (dialog) => PopScope(
        canPop: false,
        child: AlertDialog(
          icon: const Icon(LucideIcons.refreshCw, size: 32, color: Color(0xff6342da)),
          title: const Text('Cú vừa có bản cập nhật mới'),
          content: Text('Bản #$readyPatch đã tải xong.\n\nHãy đóng hoàn toàn ứng dụng rồi mở lại để sử dụng phiên bản mới nhất.\n\nTrên iPhone: vuốt lên để mở đa nhiệm rồi vuốt Cú lên.\nTrên Android: mở ứng dụng gần đây rồi vuốt Cú ra khỏi danh sách.'),
          actions: [
            Tooltip(
              message: 'Đóng',
              child: FilledButton(
                onPressed: () { update(() => showPatch = false); Navigator.pop(dialog); },
                child: const Text('Đã hiểu'),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget patchNotice() => Material(
    color: dark ? const Color(0xff242640) : const Color(0xffeeecff),
    borderRadius: BorderRadius.circular(16),
    child: Padding(
      padding: const EdgeInsets.only(left: 14),
      child: Row(
        children: [
          if (downloadingPatch)
            const SizedBox.square(
              dimension: 17,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          else
            Icon(
              readyPatch == null
                  ? LucideIcons.circleCheck
                  : LucideIcons.refreshCw,
              color: dark ? Colors.white : const Color(0xff573cc9),
              size: 20,
            ),
          const SizedBox(width: 10),
          Expanded(
            child: Semantics(
              liveRegion: true,
              child: Text(
                patchText,
                style: TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                  color: dark ? Colors.white : const Color(0xff292154),
                ),
              ),
            ),
          ),
          IconButton(
            tooltip: tr('Đóng', 'Close', '关闭', 'Закрыть'),
            onPressed: () => update(() => showPatch = false),
            icon: Icon(
              LucideIcons.x,
              size: 18,
              color: dark ? Colors.white : const Color(0xff292154),
            ),
          ),
        ],
      ),
    ),
  );
}
