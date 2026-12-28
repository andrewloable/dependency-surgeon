import 'dart:io';

import 'package:app/welcome.dart';

String run(String text) => welcome(text);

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

  check('plain', welcome('Ada'), 'Hello, Ada!');
  check('spaces', welcome('  Ada   L '), 'Hello, Ada L!');
  if (failed) exit(1);
  print('self-test passed');
}
