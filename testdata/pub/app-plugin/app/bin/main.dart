import 'dart:io';

import 'package:app/camera.dart';

String run(String text) => describe(int.tryParse(text) ?? 0);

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

  check('first', describe(0), 'camera: back');
  check('second', describe(1), 'camera: front 1');
  if (failed) exit(1);
  print('self-test passed');
}
