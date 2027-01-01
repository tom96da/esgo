// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tom96da/esgo/internal/feature"
	"github.com/tom96da/esgo/internal/test262"
)

var (
	errNotDefined   = errors.New("option provided but not defined")
	errMissingValue = errors.New("missing value")
	errNoEffect     = errors.New("no effect")
	errNotCount     = errors.New("not a whole number above 0")
	errNotDuration  = errors.New("not milliseconds or a duration")
	errNotChoice    = errors.New("not one of the choices")
)

const defaultRoot = "testdata/test262"

const defaultBaseline = "testdata/test262-baseline.txt"

// defaultTimeout is long enough that a case which reaches it is taken for stuck rather than slow.
const defaultTimeout = 5 * time.Second

const (
	reporterDefault = "default"
	reporterJSON    = "json"
)

const (
	poolProcess   = "process"
	poolGoroutine = "goroutine"
)

// impliedValue is the value of an option that is given without one. A boolean option reads it as true.
const impliedValue = "true"

// options are the options of the command line. A memory limit of 0 is none.
type options struct {
	root              string
	features          []string
	pool              string
	maxWorkers        int
	timeout           time.Duration
	workerMemoryLimit uint64
	memoryLimit       uint64
	bail              int
	baseline          string
	updateBaseline    bool
	outputFile        string
	compare           string
	reporter          string
	help              bool
	patterns          []string
	// Options that have no effect, to be told to the user.
	warnings []error
}

func parseOptions(args []string) (*options, error) {
	opts := &options{
		maxWorkers: runtime.GOMAXPROCS(0), timeout: defaultTimeout, pool: poolProcess, reporter: reporterDefault,
	}
	flags := flag.NewFlagSet("test262", flag.ContinueOnError)
	flags.StringVar(&opts.root, "test262", defaultRoot, "the Test262 checkout in `dir`")
	flags.Var((*listValue)(&opts.features), "features",
		"the proposals to enable as `names` separated by commas, and the option may be repeated")
	flags.Var(&choiceValue{&opts.pool, []string{poolProcess, poolGoroutine}}, "pool",
		"where the tests run, as a `kind` that is process or goroutine")
	flags.Var((*countValue)(&opts.maxWorkers), "max-workers", "the number `n` of workers")
	flags.Var((*durationValue)(&opts.timeout), "test-timeout",
		"the `time` a test may take, in milliseconds or as a duration such as 30s")
	flags.Var((*sizeValue)(&opts.workerMemoryLimit), "worker-memory-limit",
		"the memory `size`, such as 512MiB or 50%, over which a worker is replaced after its test, by default "+
			"the available memory divided by the workers")
	flags.Var((*sizeValue)(&opts.memoryLimit), "memory-limit",
		"the memory `size`, such as 1GiB or 50%, at which a running test is stopped")
	flags.Var((*bailValue)(&opts.bail), "bail", "stop after one unexpected test, or after n given as --bail=n")
	flags.StringVar(&opts.baseline, "baseline", defaultBaseline, "the `file` of the tests not expected to pass")
	flags.BoolVar(&opts.updateBaseline, "update-baseline", false, "rewrite the baseline from this run")
	flags.StringVar(&opts.outputFile, "output-file", "", "the `file` that the record of results goes to")
	flags.StringVar(&opts.compare, "compare", "", "an earlier record in `file` to compare with")
	flags.Var(&choiceValue{&opts.reporter, []string{reporterDefault, reporterJSON}}, "reporter",
		"the `form` of the report, which is default or json")
	patterns, err := setOptions(flags, args)
	if errors.Is(err, flag.ErrHelp) {
		var list strings.Builder
		flags.SetOutput(&list)
		flags.PrintDefaults()
		fmt.Fprint(os.Stdout, "Usage: test262 [options] [patterns...]")
		// The flag package starts the line of each option with one hyphen. The runner's options have two.
		fmt.Fprint(os.Stdout, strings.ReplaceAll("\n"+list.String(), "\n  -", "\n  --"))
		opts.help = true
		return opts, nil
	}
	if err != nil {
		return nil, err
	}
	opts.patterns = patterns
	workerMemoryLimitSet := false
	flags.Visit(func(f *flag.Flag) { workerMemoryLimitSet = workerMemoryLimitSet || f.Name == "worker-memory-limit" })
	if err := opts.check(workerMemoryLimitSet); err != nil {
		return nil, err
	}
	return opts, nil
}

// setOptions sets the options in args and returns the patterns among them. Options may follow patterns. Every argument
// after "--" is a pattern. An option that takes a value and has no "=" takes the next argument as its value.
// The errors name each option with the two hyphens of the runner's options.
func setOptions(flags *flag.FlagSet, args []string) ([]string, error) {
	var patterns []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(patterns, args[i+1:]...), nil
		}
		if len(arg) < 2 || arg[0] != '-' {
			patterns = append(patterns, arg)
			continue
		}
		name, value, inline := strings.Cut(strings.TrimPrefix(arg[1:], "-"), "=")
		f := flags.Lookup(name)
		switch {
		case f == nil && (name == "h" || name == "help"):
			return nil, flag.ErrHelp
		case f == nil:
			return nil, fmt.Errorf("%w: --%s", errNotDefined, name)
		case inline:
		case isBoolFlag(f):
			value = impliedValue
		case i+1 == len(args):
			return nil, fmt.Errorf("%w: --%s needs a value", errMissingValue, name)
		default:
			i++
			value = args[i]
		}
		if err := flags.Set(name, value); err != nil {
			return nil, fmt.Errorf("set --%s to %q: %w", name, value, err)
		}
	}
	return patterns, nil
}

// isBoolFlag reports whether an option takes no value of its own, which the flag package tells by this method.
func isBoolFlag(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

func (o *options) check(workerMemoryLimitSet bool) error {
	switch {
	case o.pool == poolGoroutine:
		// The goroutine pool cannot tell apart the memory of its tests.
		if workerMemoryLimitSet || o.memoryLimit > 0 {
			o.warnings = append(o.warnings,
				fmt.Errorf("%w of --worker-memory-limit and --memory-limit with --pool goroutine", errNoEffect))
		}
		o.workerMemoryLimit, o.memoryLimit = 0, 0
	case !workerMemoryLimitSet:
		o.workerMemoryLimit = totalMemory() / uint64(o.maxWorkers) //nolint:gosec // --max-workers is at least 1
	}
	if o.updateBaseline && o.baseline == "" {
		return fmt.Errorf("%w: --update-baseline needs --baseline", errMissingValue)
	}
	if _, err := feature.Parse(strings.Join(o.features, ",")); err != nil {
		return fmt.Errorf("parse the proposals: %w", err)
	}
	return nil
}

type choiceValue struct {
	value   *string
	choices []string
}

func (v *choiceValue) String() string {
	if v.value == nil { // The flag package asks an empty value for its default.
		return ""
	}
	return *v.value
}

func (v *choiceValue) Set(s string) error {
	if !slices.Contains(v.choices, s) {
		return errNotChoice
	}
	*v.value = s
	return nil
}

// listValue is an option that may be repeated, and keeps every value.
type listValue []string

func (v *listValue) String() string { return strings.Join(*v, ",") }

func (v *listValue) Set(s string) error {
	*v = append(*v, s)
	return nil
}

// countValue is a whole number above 0.
type countValue int

func (v *countValue) String() string { return strconv.Itoa(int(*v)) }

func (v *countValue) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return errNotCount
	}
	*v = countValue(n)
	return nil
}

// bailValue is a count that may be left out, which means 1. Its count follows "=", as the next argument may be a
// pattern.
type bailValue int

func (v *bailValue) String() string { return strconv.Itoa(int(*v)) }

func (*bailValue) IsBoolFlag() bool { return true }

func (v *bailValue) Set(s string) error {
	if s == impliedValue {
		*v = 1
		return nil
	}
	return (*countValue)(v).Set(s)
}

// durationValue is a time in milliseconds, or a Go duration with its unit.
type durationValue time.Duration

func (v *durationValue) String() string { return time.Duration(*v).String() }

func (v *durationValue) Set(s string) error {
	if ms, err := strconv.Atoi(s); err == nil && ms > 0 {
		*v = durationValue(time.Duration(ms) * time.Millisecond)
		return nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return errNotDuration
	}
	*v = durationValue(d)
	return nil
}

type sizeValue uint64

func (v *sizeValue) String() string { return strconv.FormatUint(uint64(*v), 10) }

func (v *sizeValue) Set(s string) error {
	n, err := parseSize(s)
	*v = sizeValue(n)
	return err
}

func (o *options) runnerOptions() *test262.Options {
	pool := test262.PoolProcess
	if o.pool == poolGoroutine {
		pool = test262.PoolGoroutine
	}
	reporter := test262.ReporterDefault
	if o.reporter == reporterJSON {
		reporter = test262.ReporterJSON
	}
	return &test262.Options{
		Root: o.root, Patterns: o.patterns, Features: o.features, Pool: pool, MaxWorkers: o.maxWorkers,
		Timeout: o.timeout, WorkerMemoryLimit: o.workerMemoryLimit, MemoryLimit: o.memoryLimit, Bail: o.bail,
		Baseline: o.baseline, UpdateBaseline: o.updateBaseline, OutputFile: o.outputFile, Compare: o.compare,
		Reporter: reporter, Color: colorFromEnvironment(), NoProgress: os.Getenv("TERM") == "dumb",
	}
}

// colorFromEnvironment lets one setting of FORCE_COLOR serve this runner and the tools of Node.
func colorFromEnvironment() test262.Color {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return test262.ColorOff
	}
	if force, ok := os.LookupEnv("FORCE_COLOR"); ok {
		switch force {
		case "", "1", "true", "2", "3":
			return test262.ColorOn
		}
		return test262.ColorOff
	}
	if os.Getenv("TERM") == "dumb" {
		return test262.ColorOff
	}
	return test262.ColorAuto
}
