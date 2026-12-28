import 'package:parselib/parselib.dart';

/// The upload limit in bytes.
int uploadLimit(String text) => parseSize(text);
