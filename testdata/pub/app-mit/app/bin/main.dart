import 'dart:io';

import 'package:app/title.dart';

String run(String text) => titleSlug(text);

void main(List<String> args) {
  if (args.contains('--self-test')) {
    selfTest();
    return;
  }
  print(run(args.join(' ')));
}

/// Checks the app without a test package. Ends with exit code 1 when a check fails.
void selfTest() {
  var failed = false;
  void check(String name, Object? got, Object? want) {
    if (got == want) return;
    failed = true;
    stderr.writeln('$name: got $got, want $want');
  }

  check('words', titleSlug('Hello, World!'), 'hello-world');
  check('ends', titleSlug('  --A  b--  '), 'a-b');
  check(
    'long',
    titleSlug('one two three four five six'),
    'one-two-three-four-f',
  );
  check('empty', titleSlug(''), '');
  if (failed) exit(1);
  print('self-test passed');
}
