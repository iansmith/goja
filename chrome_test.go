package goja

import (
	"encoding/json"
	"errors"
	"os"
	"runtime/debug"
	"strings"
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

// Built-in functions that call each other, without a function of the script between them, meet the call stack limit
// before Go's stack ends, which kills the process.
func TestNativeRecursion(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(1 << 26))
	for _, tc := range []struct{ script, want string }{
		{`let it = { return: Iterator.prototype.map }; it.return()`, "TypeError"},
		{`let it = { return: Iterator.prototype.take }; it.return()`, "RangeError"},
		{`let it = { next: Iterator.prototype.toArray }; it.next()`, "RangeError"},
		{`let it = [1].values(); for (let i = 0; i < 200000; i++) it = it.map(x => x); it.next()`, "RangeError"},
		{`let it = [1].values(); for (let i = 0; i < 200000; i++) it = it.map(x => x); it.return()`, "RangeError"},
		{`let a = []; a.join = Array.prototype.toString; a.toString()`, "RangeError"},
		{`let o = { toString: Object.prototype.toLocaleString }; o.toLocaleString()`, "RangeError"},
		{`let d = new Date(); d.toISOString = Date.prototype.toJSON; d.toJSON()`, "RangeError"},
		{`let r = /a/; r.exec = RegExp.prototype.test; r.test("a")`, "RangeError"},
		{`let p = { then: Promise.prototype.catch }; p.then()`, "RangeError"},
		{`let o = {}; o.toString = String.bind(null, o); String(o)`, "RangeError"},
		{`let o = {}; Object.defineProperty(o, "x", { get: Reflect.get.bind(null, o, "x") }); o.x`, "RangeError"},
		{`let o = []; for (let i = 0; i < 200000; i++) o = [o]; String(o)`, "RangeError"},
		{`let a = [1]; a[Symbol.iterator] = Array.from.bind(Array, a); Array.from(a)`, "RangeError"},
	} {
		vm := New()
		vm.SetMaxCallStackSize(2000)
		res, err := vm.RunString(`try { ` + tc.script + `; "nothing" } catch (e) { e.name }`)
		if err != nil {
			t.Fatalf("%s: %v", tc.script, err)
		}
		if res.String() != tc.want {
			t.Errorf("%s: got %s, want %s", tc.script, res, tc.want)
		}
		if res, err := vm.RunString(`[1].map(String).join()`); err != nil || res.String() != "1" || len(vm.vm.callStack) != 0 {
			t.Errorf("%s: afterwards %v, %v, %d frames", tc.script, res, err, len(vm.vm.callStack))
		}
	}
}

// Counting the calls of built-in functions is not seen from Go: not by a function that recovers from what one throws
// without Runtime.Try, not in the call stack, and not in when the promise jobs run.
func TestNativeCallsAreNotFrames(t *testing.T) {
	t.Run("recover", func(t *testing.T) {
		vm := New()
		vm.Set("safe", func(c FunctionCall) (ret Value) {
			defer func() {
				if recover() != nil {
					ret = vm.ToValue("recovered")
				}
			}()
			return c.Argument(0).ToString()
		})
		for i := 0; i < 3; i++ {
			res, err := vm.RunString(`(function () { let r = safe([Symbol()]); return r + "/after" })()`)
			if err != nil || res.String() != "recovered/after" {
				t.Fatalf("got %v, %v", res, err)
			}
		}
		obj, err := vm.RunString(`[Symbol()]`)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer func() { _ = recover() }()
			_ = obj.String()
		}()
		if _, err := vm.RunString(`var n = 0; Promise.resolve().then(() => { n = 1 })`); err != nil {
			t.Fatal(err)
		}
		if n := vm.Get("n"); n.ToInteger() != 1 {
			t.Error("the promise job did not run")
		}
		if vm.vm.nativeDepth != 0 {
			t.Errorf("nativeDepth is %d", vm.vm.nativeDepth)
		}
	})
	t.Run("CaptureCallStack", func(t *testing.T) {
		vm := New()
		var names []string
		vm.Set("capture", func(FunctionCall) Value {
			for _, frame := range vm.CaptureCallStack(2, nil) {
				names = append(names, frame.FuncName())
			}
			return _undefined
		})
		for _, script := range []string{
			`function f() { return [1].map(capture) } f()`,
			`function* g() { yield* { [Symbol.iterator]() { return { next: capture } } } } function f() { try { g().next() } catch (e) {} } f()`,
		} {
			if _, err := vm.RunString(script); err != nil {
				t.Fatal(err)
			}
		}
		if got := strings.Join(names, " "); got != "map f next f" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("jobs", func(t *testing.T) {
		vm := New()
		vm.Set("h", func(FunctionCall) Value {
			if _, err := vm.RunString(`var log = []; Promise.resolve().then(() => log.push("job"))`); err != nil {
				t.Fatal(err)
			}
			_, _ = vm.RunString(`log.push("after")`)
			return _undefined
		})
		h, _ := AssertFunction(vm.Get("h"))
		if _, err := h(_undefined); err != nil {
			t.Fatal(err)
		}
		if got := vm.Get("log").String(); got != "job,after" {
			t.Errorf("got %q", got)
		}
	})
	t.Run("jobs in yield*", func(t *testing.T) {
		vm := New()
		vm.Set("next", func(FunctionCall) Value {
			callback, _ := AssertFunction(vm.Get("callback"))
			if _, err := callback(_undefined); err != nil {
				t.Fatal(err)
			}
			return vm.Get("result")
		})
		res, err := vm.RunString(`
		var log = [], result = { done: false, value: 1 };
		var g = (function* () { yield* { [Symbol.iterator]() { return { next } } } })();
		function callback() {
			if (log.length === 0) {
				Promise.resolve().then(() => { try { log.push("job"); g.next() } catch (e) { log.push(e.message) } });
			}
			log.push("called");
		}
		g.next.bind(g)`)
		if err != nil {
			t.Fatal(err)
		}
		step, _ := AssertFunction(res)
		for i := 0; i < 2; i++ {
			if _, err := step(_undefined); err != nil {
				t.Fatal(err)
			}
		}
		if got := vm.Get("log").String(); got != "called,job,called,called" {
			t.Errorf("got %q", got)
		}
		if len(vm.vm.callStack) != 0 {
			t.Errorf("%d frames are left", len(vm.vm.callStack))
		}
	})
	t.Run("bound", func(t *testing.T) {
		vm := New()
		vm.SetMaxCallStackSize(1000)
		if _, err := vm.RunString(`let f = () => 1; for (let i = 0; i < 5000; i++) f = f.bind(); [1].map(f)`); err != nil {
			t.Error(err)
		}
	})
}
