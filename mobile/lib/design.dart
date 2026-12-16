import 'package:flutter/material.dart';

/// Steward design tokens: moonlight surfaces, royal blue and gold.
/// Use semantic colors rather than screen-specific palettes.
class StewardDesign {
  const StewardDesign(this.dark);
  final bool dark;
  static const blue = LinearGradient(
    colors: [Color(0xff225afa), Color(0xff6444e6)],
    begin: Alignment.topLeft,
    end: Alignment.bottomRight,
  );
  static const brand = Color(0xff2055ce);
  static const radius = 22.0;
  static const fieldRadius = 16.0;
  static const gap = 12.0;
  Color get surface => dark ? const Color(0xff18274d) : Colors.white;
  Color get canvas => dark ? const Color(0xff0a1430) : const Color(0xfff6f7fb);
  Color get ink => dark ? const Color(0xffeff4ff) : const Color(0xff15233e);
  Color get muted => dark ? const Color(0xffa8bde6) : const Color(0xff5b6780);
  Color get accent => dark ? const Color(0xff97bcff) : const Color(0xff194fc4);
  Color get danger => dark ? const Color(0xffffa58f) : const Color(0xffbd4339);
  Color get outline => muted.withAlpha(dark ? 48 : 29);
  Color get field => dark ? const Color(0xff20335f) : const Color(0xffffffff);
  static Widget press(
    BuildContext context,
    Set<WidgetState> states,
    Widget? child,
  ) {
    if (MediaQuery.disableAnimationsOf(context)) {
      return child ?? const SizedBox.shrink();
    }
    final down = states.contains(WidgetState.pressed);
    return AnimatedScale(
      scale: down ? 0.93 : 1,
      duration: Duration(milliseconds: down ? 75 : 160),
      curve: Curves.easeOutCubic,
      child: child,
    );
  }

  static Widget transition(Widget child, Animation<double> animation) {
    return FadeTransition(
      opacity: animation,
      child: SlideTransition(
        position: Tween(
          begin: const Offset(.045, 0),
          end: Offset.zero,
        ).animate(animation),
        child: child,
      ),
    );
  }

  ThemeData theme() {
    final scheme = ColorScheme.fromSeed(
      seedColor: brand,
      brightness: dark ? Brightness.dark : Brightness.light,
    ).copyWith(
      primary: accent,
      surface: surface,
      onSurface: ink,
      error: danger,
      outline: outline,
    );
    OutlineInputBorder border(Color color) => OutlineInputBorder(
      borderRadius: BorderRadius.circular(fieldRadius),
      borderSide: BorderSide(color: color),
    );
    return ThemeData(
      fontFamily: 'Roboto',
      useMaterial3: true,
      colorScheme: scheme,
      scaffoldBackgroundColor: canvas,
      dividerColor: outline,
      iconButtonTheme: const IconButtonThemeData(
        style: ButtonStyle(foregroundBuilder: press),
      ),
      outlinedButtonTheme: const OutlinedButtonThemeData(
        style: ButtonStyle(foregroundBuilder: press),
      ),
      textButtonTheme: const TextButtonThemeData(
        style: ButtonStyle(foregroundBuilder: press),
      ),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: surface,
        indicatorColor: accent.withAlpha(26),
        elevation: 0,
        labelTextStyle: WidgetStateProperty.resolveWith(
          (states) => TextStyle(
            fontSize: 11,
            fontWeight:
                states.contains(WidgetState.selected)
                    ? FontWeight.w700
                    : FontWeight.w500,
            color: states.contains(WidgetState.selected) ? accent : muted,
          ),
        ),
        iconTheme: WidgetStateProperty.resolveWith(
          (states) => IconThemeData(
            size: 23,
            color: states.contains(WidgetState.selected) ? accent : muted,
          ),
        ),
      ),
      listTileTheme: ListTileThemeData(
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(fieldRadius),
        ),
        iconColor: muted,
        textColor: ink,
        contentPadding: const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
      ),
      inputDecorationTheme: InputDecorationTheme(
        filled: true,
        fillColor: field,
        contentPadding: const EdgeInsets.symmetric(
          horizontal: 16,
          vertical: 14,
        ),
        border: border(Colors.transparent),
        enabledBorder: border(outline),
        focusedBorder: border(accent),
        labelStyle: TextStyle(color: muted, fontSize: 14),
        hintStyle: TextStyle(color: muted, fontSize: 14),
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          foregroundBuilder: press,
          backgroundColor: const Color(0xffffcf49),
          foregroundColor: const Color(0xff132c67),
          elevation: 0,
          shadowColor: const Color(0xffd29116),
          minimumSize: const Size(44, 48),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(fieldRadius),
          ),
          textStyle: const TextStyle(
            fontFamily: "Roboto",
            fontWeight: FontWeight.w700,
            fontSize: 16,
          ),
        ),
      ),
      chipTheme: ChipThemeData(
        backgroundColor: surface,
        selectedColor: accent.withAlpha(27),
        side: BorderSide(color: outline),
        shape: const StadiumBorder(),
        labelStyle: TextStyle(
          color: ink,
          fontSize: 12,
          fontWeight: FontWeight.w500,
        ),
      ),
      progressIndicatorTheme: ProgressIndicatorThemeData(
        color: accent,
        linearTrackColor: outline,
      ),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: surface,
        surfaceTintColor: Colors.transparent,
        shape: const RoundedRectangleBorder(
          borderRadius: BorderRadius.vertical(top: Radius.circular(28)),
        ),
      ),
    );
  }
}
