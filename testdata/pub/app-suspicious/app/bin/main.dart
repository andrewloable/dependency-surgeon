import 'dart:io';

import 'package:app/person.dart';

String run(String text) => listName(text, 'Smith');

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

  check('name', listName('Ada', 'Lovelace'), 'Lovelace, Ada');
  if (failed) exit(1);
  print('self-test passed');
}
