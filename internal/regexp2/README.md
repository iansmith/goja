This is [regexp2](https://github.com/dlclark/regexp2) v2.11.0 (MIT, see
LICENSE), without its tests, its `compat` package and its code generator. It is
here because goja needs two things of it that no release has:

- a match can be stopped from another goroutine (`Regexp.FindRunesMatchesInterruptible`), which
  is what makes `Runtime.Interrupt()` stop a regular expression that backtracks
  without end;
- a pattern can have a surrogate that is not half of a pair, which is what a
  character above U+FFFF is made of where the `u` flag is not set.

It also refuses the groups that are not ECMAScript's when it compiles with the
`ECMAScript` option. The commits that touch this directory after the one that
added it are the changes. Once a release has them, this can go.
