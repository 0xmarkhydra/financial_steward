import 'package:http/http.dart' as http;

const cookieSession = false;
http.Client createSessionClient() => http.Client();
