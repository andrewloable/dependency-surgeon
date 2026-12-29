# Security check of derived code

Derived code is every line that came out of a dependency pass: copied from a library, or
written to replace one.

## 1. When to run

- After every dependency pass that produced code, copied or rewritten.
- On every upstream fix that was ported to copied code.

The check is never skipped: not for small code, not when the tests pass, not when the
developer is in a hurry. The developer may accept a finding, but the check still runs.

A pass is not finished until the check has run and the developer has seen the findings.

## 2. Scope

- The copied folder after pruning, or the replacement code.
- The call sites that changed.

Read every line of it. The slice is small so that this is possible. State the number of lines
read in the report.

## 3. Area 1: malicious behaviour (copied code)

Look for:

- network access;
- starting other processes;
- file writes outside what the library is for;
- reading environment variables, credentials or key files;
- code that runs at load time;
- low-level memory tricks;
- encoded, compressed or obfuscated data;
- anything unrelated to what the library says it does.

Judge each against the stated purpose of the library. A network call in an HTTP client library
is expected. In a library that formats names it is a finding.

The language reference file has search patterns. They point at places to read; an empty search
result does not replace the reading.

## 4. Area 2: known vulnerabilities

Take the advisories from the scan record and match them against the functions that survived.

- Status `affected`: this version must not be copied as it is. Move to the fixed version first,
  or ask the developer.
- Status `check_by_hand`: read the advisory and judge whether the kept code has the problem.
- No lookup was done (offline, a private module, a failed request): say so in the report.
- A rewrite: read the advisories of the replaced library as a list of mistakes not to repeat.

## 5. Area 3: weaknesses in the code itself

Look for:

- missing input validation;
- injection into a command, a query or a path;
- path traversal;
- unbounded reads, loops or allocations on outside input;
- integer overflow and truncation;
- weak, outdated or home-made cryptography;
- data races;
- errors that are ignored;
- secrets in logs.

Rewritten code gets the hardest look. It is new and has not had the years of use the library
had. Do this for every rewrite:

1. List each rule the library's documentation and tests give for what it validates or rejects.
2. Find the line in the rewrite that keeps that rule. A rule without a line is a finding.
3. Add a test for each rule. The rewrite is not done before these tests exist and pass.

Passing app tests are not enough here: they may cover only valid input.

## 6. Area 4: damage done by pruning

Compare the pruned copy with the original:

- Was a load-time function, a default value or a validation step removed that the kept code
  relied on?
- Is a kept function safe only because a caller that is now gone checked the input first?

## 7. Area 5: tools

Run the static checker of the language, and its race or memory checker where one exists, on the
derived code. The commands are in the language reference file (`references/<language>.md`).

Tools add to the reading. They do not replace it. When a tool cannot run on this machine, say
so in the report.

## 8. Severity scale

- `critical`: can be exploited now with serious effect, or code that is clearly malicious.
- `high`: a real weakness reachable from outside input.
- `medium`: a weakness that needs unusual conditions.
- `low`: hardening.
- `info`: worth knowing, no action.

## 9. Findings format

Write one finding per problem, with these fields:

- `severity`: a value of the scale above;
- `file`: relative to the app's root;
- `line`;
- `summary`: one sentence;
- `resolution`: how it was settled.

This is the shape of `security_findings` in the manifest. Store the
findings there and show them in the final report. Example:

```json
{
  "severity": "high",
  "file": "internal/thirdparty/example.com/sizelib/size.go",
  "line": 12,
  "summary": "Parse reads the last character without checking for an empty string and crashes.",
  "resolution": "fixed: empty input now returns an error; test added"
}
```

## 10. What stops the pass

- Any `critical` or `high` finding.
- Any sign of malicious behaviour, whatever its severity.

Stop, show the finding, and ask the developer:

```
The security check found a problem in <module> <version>: <summary> (<file>:<line>,
<severity>). What should I do?
1. Fix it
2. Keep the dependency instead
3. Undo this pass
4. Accept it, with a reason that I will record
```

There is no default: wait for the answer. "Fix it" for malicious behaviour means that the code for it is
removed, not repaired. Never recommend option 2 for it: the dependency has the same code. Say that the
version in use should be reported to its maintainers and that what it could reach may be exposed.

An accepted finding is stored with the reason as its `resolution`, for example
`accepted: <reason>`. After a fix, run the check again on the changed code.

Findings of severity `medium` and lower are reported and do not stop the pass, unless they are
a sign of malicious behaviour.

## 11. Limits

The check is careful reading plus tools, not a guarantee. Well-hidden malicious code or a
subtle flaw can pass it.
