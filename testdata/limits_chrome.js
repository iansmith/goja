// Scripts that go on without end where no function of the script is called, or go through data nested very deep. The
// expected log, in limits_chrome.json, is that of Chrome 159.
function run(name, f) {
  var r;
  try { r = f(); r = Array.isArray(r) && r.length === 3 ? r.join() : typeof r === "object" || typeof r === "function" ? typeof r : String(r) } catch (e) { r = e.name }
  log(name + ": " + r);
}
function cycle() { var t = {}, p = new Proxy(t, {}); Object.setPrototypeOf(t, p); return p }
function inherits() { var h = {}, p = new Proxy({}, h); Object.setPrototypeOf(h, p); return p }
function nested(n) { var a = []; for (var i = 0; i < n; i++) a = [a]; return a }
[cycle, inherits].forEach(function (make) {
  var n = make.name + ", ";
  run(n + "get", function () { return make().x });
  run(n + "get index", function () { return make()[1] });
  run(n + "get symbol", function () { return make()[Symbol.iterator] });
  run(n + "set", function () { make().x = 1 });
  run(n + "set index", function () { make()[1] = 1 });
  run(n + "has", function () { return "x" in make() });
  run(n + "has index", function () { return 1 in make() });
  run(n + "instanceof", function () { return make() instanceof Map });
  run(n + "for...in", function () { for (var k in make()) return k });
  run(n + "isPrototypeOf", function () { return Map.prototype.isPrototypeOf(make()) });
});
["getPrototypeOf", "isExtensible", "preventExtensions", "ownKeys"].forEach(function (trap) {
  run("inherits, " + trap, function () { return Reflect[trap](inherits()) });
});
run("inherits, own property", function () { return Object.getOwnPropertyDescriptor(inherits(), "x") });
run("inherits, define", function () { return Object.defineProperty(inherits(), "x", {}) });
run("inherits, delete", function () { return delete inherits().x });
run("inherits, setPrototypeOf", function () { return Object.setPrototypeOf(inherits(), null) });
run("trap is the proxy", function () { var h = {}, p = new Proxy(function () {}, h); h.apply = p; return p() });
run("trap is bound to the proxy", function () { var h = {}, p = new Proxy(function () {}, h); h.apply = p.bind(); return p() });
run("construct trap is the proxy", function () { var h = {}, p = new Proxy(function () {}, h); h.construct = h.apply = p; return new p() });
run("class extends its proxy", function () { class C extends Object {} Object.setPrototypeOf(C, new Proxy(C, {})); return new C });
run("class extends itself bound", function () { class C extends Object {} Object.setPrototypeOf(C, C.bind()); return new C });
run("class whose parent is its proxy", function () { class A {} Object.setPrototypeOf(A, new Proxy(A, {})); return new A });
run("flat, cycle", function () { var a = []; a[0] = a; return a.flat(Infinity) });
run("flat, deep", function () { return nested(300000).flat(Infinity) });
run("flat, some levels", function () { return nested(1000).flat(Infinity).length });
run("parse, not closed", function () { return JSON.parse("[".repeat(1000000)) });
run("parse, deep", function () { return JSON.parse("[".repeat(300000) + "]".repeat(300000)).length });
run("parse, deep objects", function () { return Object.keys(JSON.parse('{"a":'.repeat(100000) + "1" + "}".repeat(100000))) });
run("parse, reviver, deep", function () { return JSON.parse("[".repeat(300000) + "]".repeat(300000), function (k, v) { return v }) });
run("stringify, replacer, deep", function () { return JSON.stringify(nested(300000), function (k, v) { return v }) });
run("stringify, some levels", function () { return JSON.stringify(nested(1000)).length });
run("many proxies", function () { var p = {}; for (var i = 0; i < 1000; i++) p = new Proxy(p, {}); return p.x });
[10, 100, 1000].forEach(function (n) {
  function bound(f) { for (var i = 0; i < n; i++) f = f.bind(); return f }
  run("calls itself through " + n + " binds", function () { function f() { return b() } var b = bound(f); return f() });
  run("constructs itself through " + n + " binds", function () { function F() { return new B() } var B = bound(F); return new F() });
  run("bound " + n * 5 + " times", function () { return bound(bound(bound(bound(bound(function () { return 1 })))))() });
  run("bound " + n * 5 + " times, new", function () { return new (bound(bound(bound(bound(bound(function () { this.x = 1 }))))))().x });
});
var P = new Proxy(Map, {});
run("instanceof a proxy", function () { return [new Map instanceof P, {} instanceof P, new P instanceof Map] });
run("instanceof a proxy with a trap", function () { return new Map instanceof new Proxy(Object, { get: function (t, k) { return k === "prototype" ? Map.prototype : t[k] } }) });
run("instanceof a proxy of no function", function () { return {} instanceof new Proxy({}, {}) });
