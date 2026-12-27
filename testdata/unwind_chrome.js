// What happens when the iterator of a loop is closed: its return() can use the stack of try blocks, throw, or enter the
// generator again. The expected log, in unwind_chrome.json, is that of Chrome 159.
var reads;
function deep(n) { try { if (n) deep(n - 1) } finally {} }
function it(ret) { return { [Symbol.iterator]() { return this }, next() { return { value: 1 } }, return: ret } }
var returns = {
  "deep": function () { deep(200); return {} },
  "throws": function () { throw "R" },
  "deep, throws": function () { deep(200); throw "R" },
};
var functions = {
  "finally": function (i) { try { for (var x of i) throw "E" } finally { reads.push("finally") } },
  "catch": function (i) { try { for (var x of i) throw "E" } catch (e) { reads.push("catch " + e); throw "F" } },
  "catch, finally": function (i) { try { for (var x of i) throw "E" } catch (e) { reads.push("catch " + e); throw "F" } finally { reads.push("finally") } },
  "break": function (i) { try { for (var x of i) break; return "end" } finally { reads.push("finally") } },
  "return": function (i) { try { for (var x of i) return "in" } finally { reads.push("finally") } },
};
var generators = {
  "loop": function* (i) { for (var x of i) yield x },
  "finally": function* (i) { try { for (var x of i) yield x } finally { reads.push("finally") } },
  "catch": function* (i) { try { for (var x of i) yield x } catch (e) { reads.push("catch " + e); yield 5 } },
  "in finally": function* (i) { try { reads.push("try") } finally { for (var x of i) yield x } },
  "in catch": function* (i) { try { throw 1 } catch (e) { for (var x of i) yield x } },
  "two loops": function* (i) { for (var x of i) for (var y of it(function () { reads.push("inner"); return {} })) yield y },
  "finally yields": function* (i) { try { for (var x of i) yield x } finally { yield 6; reads.push("finally") } },
};
function attempt(f) { try { var r = f(); return JSON.stringify(r) } catch (e) { return "threw " + e } }
for (var r in returns) {
  for (var f in functions) {
    reads = [];
    var result = attempt(function () { return functions[f](it(returns[r])) });
    log([r, f].join(", ") + ": " + result + " [" + reads + "]");
  }
  for (var g in generators) ["return", "throw"].forEach(function (method) {
    reads = [];
    var gen = generators[g](it(returns[r])), results = [attempt(function () { return gen.next() })];
    results.push(attempt(function () { return gen[method](77) }), attempt(function () { return gen.next() }), attempt(function () { return gen.next() }));
    log([r, g, method].join(", ") + ": " + results.join(" ") + " [" + reads + "]");
  });
}
for (var g in generators) ["next", "return", "throw"].forEach(function (method) {
  reads = [];
  var gen = generators[g](it(function () { reads.push(attempt(function () { return gen[method](1) })); return {} }));
  gen.next();
  log(["enters " + method, g].join(", ") + ": " + attempt(function () { return gen.return(3) }) + " " + attempt(function () { return gen.next() }) + " [" + reads + "]");
});
// return() waits in a finally block, and what goes on after it closes an iterator that throws.
[["next", "next"], ["return", "next"], ["throw", "next"]].forEach(function (methods) {
  reads = [];
  var g = (function* () { try { throw 1 } catch (e) { for (var x of it(returns.throws)) { try { yield 1 } finally { yield 2 } } } })();
  log("return in finally, " + methods + ": " + [attempt(function () { return g.next() }), attempt(function () { return g.return(5) })].concat(methods.map(function (m) {
    return attempt(function () { return g[m](6) });
  })).join(" "));
});
