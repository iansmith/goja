package goja

import (
	"errors"
	"runtime/debug"
	"testing"
	"time"
)

func TestLimitsAsInChrome(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(1 << 27))
	testAsInChrome(t, "limits_chrome")
}

// Chrome serializes this, here it is more than the call stack limit.
func TestStringifyDeep(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(1 << 26))
	vm := New()
	vm.SetMaxCallStackSize(5000)
	res, err := vm.RunString(`
	var a = [], o = {};
	for (var i = 0; i < 300000; i++) { a = [a]; o = {o} }
	[a, o].map(v => { try { JSON.stringify(v) } catch (e) { return e.name } }).join()`)
	if err != nil {
		t.Fatal(err)
	}
	if res.String() != "RangeError,RangeError" {
		t.Errorf("got %v", res)
	}
}

func TestInterruptPromiseLoop(t *testing.T) {
	r := New()
	timer := time.AfterFunc(20*time.Millisecond, func() { r.Interrupt("stop") })
	defer timer.Stop()
	ended := make(chan error, 1)
	go func() {
		_, err := r.RunString(`var p = {}; p.then = Promise.resolve.bind(Promise, p); Promise.resolve(p)`)
		ended <- err
	}()
	select {
	case err := <-ended:
		var interrupted *InterruptedError
		if !errors.As(err, &interrupted) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the jobs did not stop")
	}
	if v, err := r.RunString(`var n = 0; Promise.resolve().then(() => { n = 1 }); 2`); err != nil || v.ToInteger() != 2 || r.Get("n").ToInteger() != 1 {
		t.Fatalf("afterwards: %v, %v, n = %v", v, err, r.Get("n"))
	}
}

// A native iterator that calls back into the script shortens the stack.
func TestForAwaitNativeNextCallsScript(t *testing.T) {
	r := New()
	r.Set("next", func(FunctionCall) Value {
		callback, _ := AssertFunction(r.Get("callback"))
		if _, err := callback(_undefined); err != nil {
			t.Fatal(err)
		}
		return r.Get("result")
	})
	if _, err := r.RunString(`
	var result = { value: 1 }, log = [];
	function callback() { log.push("called") }
	var iterable = { next, [Symbol.iterator]() { return this } };
	(async () => { await 1; for await (let x of iterable) { log.push(x); if (log.length > 3) break } log.push("end") })().catch(e => log.push(String(e)))`); err != nil {
		t.Fatal(err)
	}
	if got := r.Get("log").String(); got != "called,1,called,1,end" {
		t.Errorf("got %q", got)
	}
}

// No promise job runs in the middle of a step of a generator, also when yield* gets the iterator from a native function.
func TestNoJobsWhileDelegating(t *testing.T) {
	r := New()
	r.Set("iterator", func(FunctionCall) Value {
		callback, _ := AssertFunction(r.Get("callback"))
		if _, err := callback(_undefined); err != nil {
			t.Fatal(err)
		}
		return r.Get("inner")
	})
	res, err := r.RunString(`
	var log = [], inner = { next() { return { done: false, value: 1 } } };
	var g = (function* () { yield* { [Symbol.iterator]: iterator } })();
	function callback() {
		Promise.resolve().then(() => { try { log.push("job"); g.next(); log.push("ok") } catch (e) { log.push(e.message) } });
		log.push("called");
	}
	g.next.bind(g)`)
	if err != nil {
		t.Fatal(err)
	}
	step, _ := AssertFunction(res)
	if _, err := step(_undefined); err != nil {
		t.Fatal(err)
	}
	if got := r.Get("log").String(); got != "called,job,ok" {
		t.Errorf("got %q", got)
	}
}

// The name of a function in a stack trace is read without running a getter, which could fail and read it again.
func TestStackTraceDoesNotRunNameGetter(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(1 << 26))
	r := New()
	r.SetMaxCallStackSize(1000)
	res, err := r.RunString(`
	var ran = 0;
	Object.defineProperty(Array.prototype.forEach, "name", { get() { ran++; throw 1 } });
	function f() { [1].forEach(f) }
	var name;
	try { f() } catch (e) { name = e.name }
	name + "," + ran`)
	if err != nil {
		t.Fatal(err)
	}
	if res.String() != "RangeError,0" {
		t.Errorf("got %v", res)
	}
}

func TestUnwindAsInChrome(t *testing.T) { testAsInChrome(t, "unwind_chrome") }

// What a script throws while an argument of a Go function is converted is what the call throws.
func TestArgumentConversionThrows(t *testing.T) {
	r := New()
	r.Set("strings", func([]string) {})
	res, err := r.RunString(`
	[{ [Symbol.iterator]() { throw "T" } }, new Proxy({}, { get() { throw "G" } }), 1].map(v => {
		try { strings(v) } catch (e) { return e instanceof TypeError ? "TypeError" : e }
	}).join()`)
	if err != nil {
		t.Fatal(err)
	}
	if res.String() != "T,G,TypeError" {
		t.Errorf("got %v", res)
	}
}

// An interrupt during the last promise job, or in a generator, is that run's, and leaves no generator running.
func TestInterruptAtTheEnd(t *testing.T) {
	r := New()
	r.Set("interrupt", func() { r.Interrupt("stop") })
	for _, script := range []string{
		`Promise.resolve().then(interrupt); 5`,
		`var g = (function* () { interrupt(); yield 1 })(); g.next()`,
	} {
		var interrupted *InterruptedError
		if _, err := r.RunString(script); !errors.As(err, &interrupted) {
			t.Errorf("%s: got %v", script, err)
		}
		if v, err := r.RunString(`5`); err != nil || v.ToInteger() != 5 {
			t.Errorf("%s: afterwards %v, %v", script, v, err)
		}
	}
	if v, err := r.RunString(`JSON.stringify(g.next())`); err != nil || v.String() != `{"done":true}` {
		t.Errorf("got %v, %v", v, err)
	}
}
