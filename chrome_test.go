package goja

import (
	"errors"
	"encoding/json"
	"os"
	"runtime/debug"
	"testing"
	"time"
)

func TestRegexpAsInChrome(t *testing.T)       { testAsInChrome(t, "regexp_chrome") }
func TestRegexpEscapeAsInChrome(t *testing.T) { testAsInChrome(t, "regexp_escape_chrome") }
func TestGeneratorAsInChrome(t *testing.T)    { testAsInChrome(t, "generator_chrome") }

// testAsInChrome compares what testdata/<name>.js logs with what it logs in Chrome.
func testAsInChrome(t *testing.T, name string) {
	script, err := os.ReadFile("testdata/" + name + ".js")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	vm := New()
	vm.SetMaxCallStackSize(5000)
	if err := vm.Set("expected", string(expected)); err != nil {
		t.Fatal(err)
	}
	// Compared inside the runtime, as strings with unpaired surrogates do not survive a conversion to a Go string.
	res, err := vm.RunString(`
	var actual = [];
	function log(s) { actual.push(s) }
	` + string(script) + `
	expected = JSON.parse(expected);
	var diff = [];
	for (var i = 0; i < Math.max(actual.length, expected.length); i++) {
		if (actual[i] !== expected[i]) {
			diff.push("got  " + JSON.stringify(actual[i]) + "\nwant " + JSON.stringify(expected[i]));
		}
	}
	JSON.stringify(diff);
	`)
	if err != nil {
		t.Fatal(err)
	}
	var diff []string
	if err := json.Unmarshal([]byte(res.String()), &diff); err != nil {
		t.Fatal(err)
	}
	for _, d := range diff {
		t.Error("\n" + d)
	}
}

func TestInterruptRegexp(t *testing.T) {
	for _, script := range []string{
		`/(a+)+$/.test(s)`,
		`/(a+)+$/u.test(s)`,
		`/(a+)+\1$/.test(s)`,
		`/(a+)+$/.exec(s)`,
		`s.match(/(a+)+$/g)`,
		`s.match(/(a+)+$/gu)`,
		`s.replace(/(a+)+$/g, "")`,
		`s.search(/(a+)+$/)`,
		`s.split(/(a+)+$/)`,
		`[...s.matchAll(/(a+)+$/g)]`,
		`class R extends RegExp {}; new R("(a+)+$").test(s)`,
	} {
		t.Run(script, func(t *testing.T) {
			vm := New()
			finished := make(chan error, 1)
			go func() {
				_, err := vm.RunString(`
				var caught = false, s = "a".repeat(60) + "b";
				try { ` + script + ` } catch (e) { caught = true } finally { caught = true }
				caught = true`)
				finished <- err
			}()
			time.Sleep(20 * time.Millisecond)
			vm.Interrupt("stop")
			select {
			case err := <-finished:
				if intErr, ok := err.(*InterruptedError); !ok || intErr.Value() != "stop" {
					t.Fatalf("Unexpected error: %v (%T)", err, err)
				} else if len(intErr.stack) == 0 {
					t.Fatal("The error has no stack")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("The match was not interrupted")
			}
			if vm.Get("caught").ToBoolean() {
				t.Fatal("The script caught the interrupt")
			}
			vm.ClearInterrupt()
			res, err := vm.RunString(`/(a+)+$/.test("baa")`)
			if err != nil {
				t.Fatal(err)
			}
			if !res.ToBoolean() {
				t.Fatal("No match after an interrupted one")
			}
		})
	}
}

// The delegated generators nest without a call of a script function between them.
func TestStackOverflowInDelegatedGenerators(t *testing.T) {
	vm := New()
	vm.SetMaxCallStackSize(200)
	_, err := vm.RunString(`
	function assertRangeError(name, f) {
		try {
			f();
		} catch (e) {
			if (!(e instanceof RangeError)) {
				throw new Error(name + ": " + e);
			}
			return;
		}
		throw new Error(name + " did not throw");
	}
	function* g() { yield* g() }
	assertRangeError("next", () => g().next());
	assertRangeError("for-of", () => { for (const v of g()) {} });

	// Each next() starts one more.
	function* h() { yield 1; yield* h() }
	assertRangeError("resumed", () => { for (const v of h()) {} });

	function chain(n) {
		let inner = (function*() { yield 1; yield 2 })();
		for (let i = 0; i < n; i++) {
			const it = inner;
			inner = (function*() { yield* it })();
		}
		return inner;
	}
	if (chain(20).next().value === undefined) {
		throw new Error("a short chain failed");
	}
	`)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(vm.vm.callStack); n != 0 {
		t.Fatalf("%d frames left on the call stack", n)
	}
}

// Delegating to one iterator after another in one call of next() must not need more and more of Go's stack.
func TestManyDelegatesInOneNext(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(1 << 24))
	const SCRIPT = `
	const N = 50000;
	function throwing() { throw new Error("iterator") }
	function* g() {
		let sum = 0;
		for (let i = 0; i < N; i++) sum += yield* { [Symbol.iterator]() { return { next() { return { done: true, value: 1 } } } } };
		for (let i = 0; i < N; i++) {
			try { yield* { [Symbol.iterator]: throwing } } catch (e) { sum++ }
			try { yield* { [Symbol.iterator]() { return { next: throwing } } } } catch (e) { sum++ }
		}
		yield sum;
		return "end";
	}
	const it = g();
	assert.sameValue(JSON.stringify(it.next()), JSON.stringify({ value: 3 * N, done: false }));
	assert.sameValue(JSON.stringify(it.next()), JSON.stringify({ value: "end", done: true }));
	assert.sameValue(JSON.stringify([...g()]), JSON.stringify([3 * N]));
	`
	testScriptWithTestLib(SCRIPT, _undefined, t)
}

// These took minutes: a set of nearly all characters went through all of them for /i, and nested groups that repeat were
// walked over again at each level.
func TestRegexpCompileTime(t *testing.T) {
	const SCRIPT = `
	for (let i = 0; i < 200; i++) {
		assert(new RegExp("^\\S+@\\S+\\.\\W." + i, "i").test("a@b.-c" + i));
		assert(new RegExp("^[^a]+$" + "|" + i, "iu").test("bcd"));
	}
	const D = 1000;
	new RegExp("(".repeat(D) + "a" + ")*".repeat(D));
	undefined;
	`
	start := time.Now()
	testScriptWithTestLib(SCRIPT, _undefined, t)
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("took %v", elapsed)
	}
}

// An interrupt while a generator calls the iterator it delegates to does not leave the generator running.
func TestInterruptInDelegate(t *testing.T) {
	r := New()
	interrupt := true
	r.Set("hook", func() {
		if interrupt {
			interrupt = false
			r.Interrupt("stop")
		}
	})
	_, err := r.RunString(`
	var g = (function* () {
		yield 1;
		yield* { [Symbol.iterator]() { return this }, n: 1, next() { hook(); return { done: false, value: ++this.n } } };
	})();
	g.next();
	g.next();
	`)
	var interrupted *InterruptedError
	if !errors.As(err, &interrupted) {
		t.Fatalf("got %v", err)
	}
	v, err := r.RunString(`g.next().value + "," + g.return(9).value`)
	if err != nil {
		t.Fatal(err)
	}
	if v.String() != "2,9" {
		t.Fatalf("got %v", v)
	}
}
