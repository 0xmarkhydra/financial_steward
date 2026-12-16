part of 'main.dart';

String spokenReply(String text) =>
    text
        .replaceAllMapped(RegExp(r'\[([^\]]+)\]\([^)]+\)'), (m) => m[1]!)
        .replaceAll(RegExp(r'[*#_`|~]'), '')
        .replaceAllMapped(RegExp(r'(\d)\.(?=\d{3}(?:\D|$))'), (m) => m[1]!)
        .replaceAll('₫', ' đồng')
        .trim();

extension ChatVoice on Home {
  void stopVoice() {
    voiceEpoch++;
    if (dictating) {
      dictating = false;
      unawaited(speech.cancel());
    }
    if (reading != null) {
      reading = null;
      unawaited(reader.stop());
    }
  }

  void voiceError(String reason) {
    if (!mounted) return;
    update(stopVoice);
    final messenger = ScaffoldMessenger.of(page);
    messenger.hideCurrentSnackBar();
    messenger.showSnackBar(
      SnackBar(
        behavior: SnackBarBehavior.floating,
        margin: const EdgeInsets.fromLTRB(14, 0, 14, 88),
        content: Text(reason),
      ),
    );
  }

  Future<void> dictate() async {
    if (dictating) {
      final epoch = voiceEpoch;
      try {
        await speech.stop();
        await Future<void>.delayed(const Duration(seconds: 2));
        if (mounted && dictating && epoch == voiceEpoch) update(stopVoice);
      } catch (_) {
        if (mounted && dictating && epoch == voiceEpoch) update(stopVoice);
      }
      return;
    }
    if (message.text.trim().isNotEmpty || aiBusy) return;
    composerFocus.unfocus();
    update(() {
      stopVoice();
      dictating = true;
    });
    final epoch = voiceEpoch;
    bool current() => mounted && epoch == voiceEpoch && dictating;
    try {
      final available = await speech.initialize(
        onError: (e) {
          if (!mounted || !dictating) return;
          voiceError(switch (e.errorMsg) {
            'not-allowed' || 'error_permission' || 'service-not-allowed' =>
              'Hãy cho phép dùng mic trong cài đặt rồi thử lại.',
            'no-speech' ||
            'error_no_match' ||
            'error_speech_timeout' => 'Chưa nghe rõ. Chạm mic để nói lại.',
            'network' || 'error_network' =>
              'Không thể nhận giọng nói. Kiểm tra mạng hoặc nhập bằng bàn phím.',
            _ =>
              'Mic chưa sẵn sàng. Bạn có thể dùng tính năng đọc chính tả trên bàn phím.',
          });
        },
        onStatus: (status) {
          if (mounted &&
              dictating &&
              (status == SpeechToText.doneStatus ||
                  (kIsWeb && status == SpeechToText.notListeningStatus))) {
            if (message.text.trim().isEmpty) {
              voiceError('Chưa nghe rõ. Chạm mic để nói lại.');
            } else {
              update(() => dictating = false);
            }
          }
        },
      );
      if (!current()) return;
      if (!available) {
        voiceError(
          'Hãy bật quyền mic và nhận dạng giọng nói hoặc dùng bàn phím.',
        );
        return;
      }
      await speech.listen(
        listenOptions: SpeechListenOptions(
          localeId: 'vi-VN',
          listenMode: ListenMode.dictation,
          listenFor: const Duration(seconds: 45),
          pauseFor: Duration(seconds: kIsWeb ? 9 : 4),
        ),
        onResult: (result) {
          if (!current()) return;
          final words = result.recognizedWords.trim();
          if (words.isNotEmpty) {
            message.value = TextEditingValue(
              text: words,
              selection: TextSelection.collapsed(offset: words.length),
            );
          }
          if (result.finalResult) update(() => dictating = false);
        },
      );
    } catch (_) {
      if (current()) {
        voiceError('Không mở được mic. Hãy kiểm tra quyền truy cập.');
      }
    }
  }

  Future<void> readReply(int index) async {
    final same = reading == index;
    update(stopVoice);
    if (same) return;
    final epoch = voiceEpoch;
    final words = spokenReply(chat[index]);
    if (words.isEmpty) return;
    update(() => reading = index);
    bool current() => mounted && epoch == voiceEpoch && reading == index;
    void failed() {
      if (current()) {
        voiceError(
          'Không đọc được tin nhắn. Kiểm tra giọng đọc tiếng Việt trên thiết bị.',
        );
      }
    }

    try {
      reader.setCompletionHandler(() {
        if (current()) update(() => reading = null);
      });
      reader.setErrorHandler((_) => failed());
      if ((kIsWeb && await reader.isLanguageAvailable('vi-VN') != true) ||
          await reader.setLanguage('vi-VN') == 0) {
        failed();
        return;
      }
      if (current() && await reader.speak(words) == 0) failed();
    } catch (_) {
      failed();
    }
  }
}
