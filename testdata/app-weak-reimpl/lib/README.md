# pathlib

Helpers for file paths. Licensed under the MIT license, see `LICENSE`.

`SafeJoin(base, name string) (string, error)` joins a folder and a file name that may come from
a user. It returns `ErrUnsafePath` when:

- `name` is empty;
- `name` is absolute, or starts with `/` or `\`;
- any element of `name` is `..` (elements are separated by `/` or `\`);
- the joined path is not inside `base`.

Otherwise it returns `filepath.Join(base, name)`.

Other functions:

- `Ext(name string) string`: the file extension, with its dot.
- `Base(name string) string`: the last element of the path.
- `HasPrefix(name, prefix string) bool`: whether the first path elements of `name` are those of
  `prefix`.
