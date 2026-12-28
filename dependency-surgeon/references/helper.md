# The helper program `surgeon`

`SKILL.md` and the language references call a program named `surgeon`. It is one program for all
ecosystems. It only reads the project: it changes no file and runs no code of a dependency. It uses the
network only for the advisory lookups that the developer agreed to.

## Finding it

Take the first that exists. `<skill>` is the folder `SKILL.md` is in, `<temp>` a temp folder outside the
project.

1. The program that the environment variable `DEPENDENCY_SURGEON_HELPER` names.
2. `surgeon` on the PATH.
3. `~/.dependency-surgeon/bin/surgeon`, on Windows `surgeon.exe`.
4. When Go is installed (`go version`), build it. This needs no network and takes a few seconds:

   ```
   (cd <skill>/scripts/go && go build -ldflags "-X main.version=$(cat <skill>/VERSION)" -o <temp>/surgeon .)
   ```

   Here `<skill>` must be a full path. On Windows name the file `surgeon.exe`. Do not use `go run`: it
   hides the exit code.
5. Otherwise stop and tell the developer the two ways to get one, both from the folder of the clone:
   - `./setup.sh --helper download`, on Windows `pwsh -File setup.ps1 -Helper download`. It gets the
     released program and checks its checksum. When the GitHub program `gh` is installed, it also
     checks that the release workflow built it.
   - install Go, then `./setup.sh --helper build`, on Windows `pwsh -File setup.ps1 -Helper build`.

   Never download a helper yourself, and never pass `--helper download` without the developer's answer.

## Checking it

Run `surgeon version` and compare with the file `<skill>/VERSION`. When they differ, or when the program
does not know the command, say so and ask whether to go on: another version can read a project or a
manifest in another way. For a program found by the first two ways, also tell the developer its full path.

Wherever these files say `surgeon`, use the full path of the program you found.

## In CI

`surgeon check` belongs into CI. Either build the helper there, as in item 4 above, from the copy of the
skill in the project; or download the released program for the version in `VERSION` and compare it with a
checksum that is written in the CI file. A checksum fetched together with the program proves nothing in CI.
