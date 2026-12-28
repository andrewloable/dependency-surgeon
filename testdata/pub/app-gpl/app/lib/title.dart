import 'package:minilib/text.dart';

/// The address part of a page title, at most 20 characters long.
String titleSlug(String title) => truncate(slugify(title), 20);
