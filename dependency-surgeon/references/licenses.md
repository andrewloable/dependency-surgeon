# Licenses: what may be copied, when to ask, what to keep

## 1. When this file applies

Read this file:

- before copying any code from a library (the rung "vendor the slice");
- before choosing to reimplement because of a license.

It applies to every module whose code is copied, also to a transitive one.

## 2. Inputs

- From the scan record of the module: `license.files`, `license.notice_files`, `license.spdx`
  (an SPDX identifier, or `none`, `unknown`, `multiple`), `license.category` (`permissive` or
  `ask`) and `license.header_spdx` (identifiers found in the headers of source files).
- The license of the app: read the license file in the app's root. When there is none, ask the
  developer which license the app has.

The scan only guesses. Open the library's license file and read it yourself before you trust
the guess. When the text says something else than `license.spdx`, ask.

When `license.header_spdx` names a license different from `license.spdx`, that is a conflict:
ask.

## 3. The table

| Detected | Action |
|---|---|
| `MIT`, `BSD-2-Clause`, `BSD-3-Clause`, `ISC`, `0BSD`, `Unlicense` | Copying allowed. Keep copyright and license text. |
| `Apache-2.0` | Copying allowed. Keep the license and the notice file, and mark changed files. **Ask** when the app's license is GPL-2.0-only (known conflict). |
| `MPL-2.0` | **Ask.** Copied files stay under MPL, file by file, and must not be merged into the app's own files. |
| `LGPL-2.1`, `LGPL-3.0`, `GPL-2.0`, `GPL-3.0`, `AGPL-3.0`, SSPL, BUSL, any other copyleft or source-available license | **Ask.** Default offered: do not copy; reimplement or keep. |
| `none`, `unknown`, `multiple`, anything not listed here | **Ask.** Default offered: do not copy. |

## 4. Rules that always hold

- The developer decides every case where the table says ask, and every case where the detected
  license does not fit the app's license cleanly. Never decide such a case alone.
- Say each time that this is not legal advice.
- Wait for the answer before you copy or write anything for this dependency.
- Record the question and the answer in the final report.

## 5. How to ask

Ask one question per dependency. Fill in one of these templates. Each names the module and
version, the detected license and where its text is, the issue, and the four options with the
default first.

**Apache-2.0 library, app under GPL-2.0-only**

```
<module> <version> is under Apache-2.0 (see <license file> in the module). This project is
under GPL-2.0-only. The two licenses are known to conflict when their code is combined.
This is not legal advice. What should I do?
1. Reimplement the functions used, from the documentation (default)
2. Keep the dependency
3. Copy anyway
4. Skip for now
```

**MPL-2.0 library**

```
<module> <version> is under MPL-2.0 (see <license file> in the module). Copied files would
stay under MPL-2.0, file by file, and could not be merged into this project's own files.
This is not legal advice. What should I do?
1. Reimplement the functions used, from the documentation (default)
2. Keep the dependency
3. Copy, and keep the copied files separate under MPL-2.0
4. Skip for now
```

**Copyleft or source-available library**

```
example.com/minilib v1.0.0 is under GPL-3.0 (see LICENSE in the module). Copying its
code into this project would put the copied code, and possibly the project, under the
GPL. This is not legal advice. What should I do?
1. Reimplement the two functions used, from the documentation (default)
2. Keep the dependency
3. Copy anyway
4. Skip for now
```

For another license of this group, name that license and its issue instead.

**No license, unknown license, or several that conflict**

```
<module> <version> has <no license file | a license I do not recognise | several licenses:
...> (see <files, or "no license file in the module">). Without a clear license there is no
clear permission to copy its code. This is not legal advice. What should I do?
1. Reimplement the functions used, from the documentation (default)
2. Keep the dependency
3. Copy anyway
4. Skip for now
```

Use this template too when the file headers name another license than the license file. Name
both.

What the answers mean:

- **Reimplement**: go to section 7.
- **Keep the dependency**: the module goes on the `kept` list of the manifest, with the reason.
- **Copy**: go to section 6. The answer allows copying; it does not remove what must be kept.
- **Skip for now**: change nothing for this dependency. It is listed in the report as undecided.

## 6. What to keep when copying

- The original copyright and license header lines of every copied file, unchanged.
- A copy of every license file and every notice file, next to the copied code.
- `Apache-2.0`: a line in each changed file that says the file was changed.
- `MPL-2.0`: copied files stay separate files. Pruning inside them is a change to an MPL file
  and stays under MPL.
- One entry in `THIRD_PARTY_NOTICES.md` in the app's root. Create the file with the heading
  `# Third-party notices` when it does not exist. The entry:

  ```
  ## <module> <version>

  - License: <SPDX identifier>
  - Source: <where the module comes from>
  - Copied to: <folder>
  ```

## 7. When copying is not allowed: reimplementing

- Write the replacement from the documented behaviour (the package documentation, the README,
  the relevant standard) and from the characterization tests.
- Never paste or paraphrase the library's source.
- Do not open the library's implementation files while you write the replacement.
- If you already read them, for example during the scan, tell the developer so before you write
  anything, and let the developer decide whether you go on.

## 8. Limits

- Detection is a guess from file contents.
- Dual licensing and license changes between versions are not detected.
- When anything is unclear, ask.
