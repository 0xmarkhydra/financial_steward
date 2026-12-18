part of 'main.dart';

extension OwlEffects on Home {
  Widget owlPulse(String label, {bool writing = false}) {
    final still = MediaQuery.disableAnimationsOf(page);
    return RepaintBoundary(
      child: TweenAnimationBuilder<double>(
        duration: still ? Duration.zero : const Duration(seconds: 96),
        tween: Tween(begin: 0, end: still ? 0 : math.pi * 80),
        child: Text(label, style: TextStyle(
          fontSize: 13, fontWeight: FontWeight.w600,
          color: dark ? const Color(0xffd8caff) : const Color(0xff5639a2),
        )),
        builder: (_, phase, text) => Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Transform.translate(
              offset: Offset(0, 1.5 * math.sin(phase)),
              child: Container(
                width: writing ? 22 : 30,
                height: writing ? 22 : 30,
                padding: const EdgeInsets.all(2),
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  gradient: SweepGradient(
                    transform: GradientRotation(phase),
                    colors: const [Color(0xff73eaff), Color(0xff9362ff), Color(0xffff8fc7), Color(0xffffdc83), Color(0xff73eaff)],
                  ),
                ),
                child: const CircleAvatar(
                  backgroundColor: Color(0xfffff7ef),
                  foregroundImage: AssetImage('assets/cu-fly.png'),
                ),
              ),
            ),
            const SizedBox(width: 8),
            Flexible(child: text!),
            const SizedBox(width: 6),
            for (final (i, color) in const [Color(0xff8856ee), Color(0xfff279a9), Color(0xff23b9c9)].indexed)
              Transform.translate(
                offset: Offset(0, still ? 0 : -2.5 * math.sin(phase * 2 - i)),
                child: Container(
                  margin: const EdgeInsets.symmetric(horizontal: 1.5),
                  width: 5, height: 5,
                  decoration: BoxDecoration(shape: BoxShape.circle, color: color),
                ),
              ),
          ],
        ),
      ),
    );
  }

  Future<void> loadSounds() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      if (mounted && !soundChanged) {
        update(() => soundOn = prefs.getBool('owlSounds') ?? true);
      }
    } catch (_) {
      // Storage may be disabled in private browsing.
    }
  }

  Future<void> toggleSounds(bool value) async {
    soundChanged = true;
    soundOn = value;
    if (value) {
      chime('hello');
    } else {
      await hush();
    }
    try {
      final prefs = await SharedPreferences.getInstance();
      if (!await prefs.setBool('owlSounds', soundOn)) {
        throw StateError('storage');
      }
    } catch (_) {
      if (mounted) {
        update(() => error = 'Tùy chọn âm thanh chỉ áp dụng trong phiên này.');
      }
    }
  }

  Future<void> hush() async {
    soundEpoch++;
    try {
      if (player != null) {
        await player!.stop().timeout(const Duration(milliseconds: 250));
      }
    } catch (_) {}
  }

  Future<void> chime(String cue) async {
    if (!mounted ||
        !soundOn ||
        dictating ||
        reading != null ||
        obscured ||
        deviceLocked ||
        lifecycle != AppLifecycleState.resumed) {
      return;
    }
    final epoch = ++soundEpoch;
    try {
      final audio = player ??= AudioPlayer();
      if (!kIsWeb) {
        await audio.setAudioContext(
          AudioContext(
            iOS: AudioContextIOS(category: AVAudioSessionCategory.ambient),
            android: const AudioContextAndroid(
              audioFocus: AndroidAudioFocus.none,
              contentType: AndroidContentType.sonification,
              usageType: AndroidUsageType.assistanceSonification,
            ),
          ),
        );
      }
      if (!mounted || epoch != soundEpoch) return;
      await audio.setSource(AssetSource('$cue.wav'));
      if (mounted && epoch == soundEpoch) await audio.resume();
    } catch (_) {
      // Browsers may block playback until the next user gesture.
    }
  }

  void celebrate() {
    if (!mounted ||
        !active ||
        deviceLocked ||
        obscured ||
        lifecycle != AppLifecycleState.resumed) {
      return;
    }
    chime('saved');
    HapticFeedback.lightImpact();
    if (!MediaQuery.disableAnimationsOf(page)) update(() => spark++);
  }

  Widget sparkle() => Positioned.fill(
    child: IgnorePointer(
      child: ExcludeSemantics(
        child: SafeArea(
          child: Align(
            alignment: const Alignment(0, -.67),
            child: TweenAnimationBuilder<double>(
              key: ValueKey(spark),
              tween: Tween(begin: 0, end: 1),
              duration: const Duration(milliseconds: 980),
              child: Image.asset('assets/dong.png', width: 52),
              builder: (_, v, coin) {
                if (v >= 1) return const SizedBox.shrink();
                final progress = Curves.easeOutCubic.transform(v);
                return Opacity(
                  opacity: math.min(1, (1 - v) * 4),
                  child: Transform.translate(
                    offset: Offset(0, 32 - 58 * progress),
                    child: Stack(
                      alignment: Alignment.center,
                      children: [
                        for (var i = 0; i < 8; i++)
                          Transform.translate(
                            offset: Offset.fromDirection(
                              i * math.pi / 4,
                              64 * progress,
                            ),
                            child: Transform.scale(
                              scale: math.sin(v * math.pi),
                              child: Icon(
                                Icons.auto_awesome_rounded,
                                size: i.isEven ? 19 : 12,
                                color:
                                    i.isEven
                                        ? const Color(0xffffba24)
                                        : const Color(0xff7975ff),
                              ),
                            ),
                          ),
                        Transform(
                          alignment: Alignment.center,
                          transform:
                              Matrix4.identity()
                                ..rotateY(2 * math.pi * progress),
                          child: Transform.scale(
                            scale: Curves.easeOutBack.transform(
                              math.min(1, v * 3),
                            ),
                            child: coin,
                          ),
                        ),
                      ],
                    ),
                  ),
                );
              },
            ),
          ),
        ),
      ),
    ),
  );
}
