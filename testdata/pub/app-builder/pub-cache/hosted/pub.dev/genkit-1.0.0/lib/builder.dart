// SPDX-License-Identifier: MIT
/// Writes the `toMap` function of a class with the given fields.
String generate(String type, List<String> fields) {
  final entries = fields.map((f) => "'$f': value.$f").join(', ');
  return 'Map<String, Object?> _\$${type}ToMap($type value) => {$entries};';
}
