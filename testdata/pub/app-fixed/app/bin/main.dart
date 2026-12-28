import 'dart:io';

import 'package:app/limit.dart';

String run(String text) => '${uploadLimit(text)} bytes';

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

  check('plain', uploadLimit('3'), 3);
  check('kilo', uploadLimit('10k'), 10240);
  check('mega', uploadLimit('5m'), 5242880);
  if (failed) exit(1);
  print('self-test passed');
}
