import 'package:http/browser_client.dart';
import 'package:http/http.dart' as http;

const cookieSession = true;
http.Client createSessionClient() => BrowserClient()..withCredentials = true;
