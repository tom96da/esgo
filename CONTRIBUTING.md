# Contributing

## Get the source

Test262 is a submodule in `testdata/test262`. Clone it with the repository, and keep the line endings of its files as
they are, as some of its tests check them.

```
git clone -c core.autocrlf=false --recurse-submodules https://github.com/tom96da/esgo.git
cd esgo
```

## Run Test262

```
go run ./cmd/test262
```

The runner runs the tests of Test262 and compares their results with `testdata/test262-baseline.txt`, which lists the
tests that are not expected to pass. It exits with 0 when every test ends as the baseline expects, and with 1 when one
does not. Patterns choose the tests, such as `go run ./cmd/test262 built-ins/Array`, and `--help` lists the options.

The baseline is written with Go 1.27. With Go 1.26 some tests of Unicode properties end differently, as the two versions
carry different Unicode data.

To see what a change does to Test262, keep the results of a run before the change and compare a run after it with them.

```
go run ./cmd/test262 --output-file before.jsonl
go run ./cmd/test262 --compare before.jsonl
```

When a change makes a test pass or fail on purpose, `--update-baseline` rewrites the baseline. The change and the
baseline go in one commit.
