import 'package:material_ui/material_ui.dart';

import 'screens/device_list_screen.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(const HomeRemoteApp());
}

class HomeRemoteApp extends StatelessWidget {
  const HomeRemoteApp({super.key});

  @override
  Widget build(BuildContext context) {
    const seed = Color(0xFF7C9CFF);
    return MaterialApp(
      title: 'Home Remote',
      debugShowCheckedModeBanner: false,
      themeMode: ThemeMode.dark,
      theme: ThemeData(
        useMaterial3: true,
        brightness: Brightness.dark,
        colorScheme: ColorScheme.fromSeed(
          seedColor: seed,
          brightness: Brightness.dark,
        ),
      ),
      darkTheme: ThemeData(
        useMaterial3: true,
        brightness: Brightness.dark,
        colorScheme: ColorScheme.fromSeed(
          seedColor: seed,
          brightness: Brightness.dark,
        ),
      ),
      home: const DeviceListScreen(),
    );
  }
}
