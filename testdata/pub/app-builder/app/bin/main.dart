import 'dart:io';

import 'package:app/model.dart';

String run(String text) => Point(text.length, 0).toMap().toString();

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

  check('map', const Point(1, 2).toMap().toString(), '{x: 1, y: 2}');
  if (failed) exit(1);
  print('self-test passed');
}
