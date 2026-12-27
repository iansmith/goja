// The expected log, in regexp_chrome.json, is that of Chrome 159.
function show(f) { try { var r = f(); return r === null ? "null" : Array.isArray(r) ? JSON.stringify(r) + (r.index === undefined ? "" : "@" + r.index) : JSON.stringify(r); } catch (e) { return e.name; } }
var cases = [
 () => /[😀]/.exec('x😀'), () => /[😀😁]/.test('😁'), () => 'a😀b'.replace(/[😀]/g,''), () => /[^😀]/.exec('😀x'), () => /[^😀]/u.exec('😀x'),
 () => /[😀-😂]/u.exec('x😁'), () => /[\ud83d-\udfff]/.exec('x😁'), () => /[\u0000-\uffff]+/.exec('x😁'), () => /[\ud800-\udbff][\udc00-\udfff]/.exec('x😁y'), () => /[^\ud800-\udfff]+/.exec('😁xy😁'),
 () => /😀b|😁c/.exec('😀c😁c'), () => /😀b|😁c/.exec('x😁b😀b'), () => /(?:\ud83d|\ude00)/.exec('x😀'), () => /^(?:😀|😎)$/.test('😂'), () => /😎|😀/.exec('😀'), () => /(?:a😎|b😀)c/.exec('a😀c b😀c'),
 () => /\ud83d{2}/.exec('x\ud83d\ud83d'), () => /\ude00{2}/.exec('😀\ude00'), () => /😀{2}/.exec('😀\ude00'), () => /(?:😀){2}/.exec('😀😀'), () => /😀{2}/u.exec('😀😀'), () => /\ud83d+$/.exec('a\ud83d\ud83d'), () => /\ud83d*?\ude00/.exec('a\ud83d\ud83d\ude00'),
 () => /[\ud83d\ue000]/.exec('x\ue000😀'), () => /[😀z]+$/.exec('a😀z'), () => /[a😀]/i.exec('😀A'), () => /[^a😀]/i.exec('😀Az'), () => /x[😀]/.exec('x😀'), () => /[😀][😀]/.exec('😀'), () => /(😀)\1/.exec('😀😀'), () => /(?<=[😀])x/.exec('😀x'), () => /(?=[😀])./.exec('a😀'),
 () => '😀😁'.split(/[😀]/), () => '😀a😁a'.match(/[😀]/g), () => 'a😀'.search(/[😀]/), () => /[\ud83d]/u.exec('😀'), () => /[\ud83d]/u.exec('x\ud83d'), () => /\ud83d/u.exec('😀\ud83d'), () => /[^x]/.exec('x\ud83d'), () => /[^x]/u.exec('x😀'), () => new RegExp('[\ud83d]').exec('x😀'), () => new RegExp('a\ud83d|b\ude00').exec('a\ude00b\ude00'),
 () => /\uD83D\uDE00|\uD83E\uDD17/.exec('🤗'), () => /(?:\uD83D\uDE00|\uD83E\uDD17|\uD83C\uDF89)+/.exec('a🎉🤗b'), () => /[😀]{1,2}b/.exec('😀b'), () => /.😀./.exec('a😀b'), () => /a.*[😀]/.exec('xab😀'), () => /\ud83d\ude00\ud83d\ude01x/.exec('😀😁y😀😁x'), () => /\S\ud83d\ude00/.exec('a😀'),
];
cases.forEach(function (f) { log(f.toString().slice(6) + " => " + show(f)); });
["(?x:a)","(?i)a","(?#c)a","(?>a)","(?'n'a)","(?i:a)","(?-i:a)","(?<n>a)","(?<=a)","(?<!a)","(?=a)","(?!a)","(?(1)a|b)","(?n:a)","(?s-i:a)","(?+i:a)","(?ii:a)","(?i-i:a)","(?-:a)","(?i-:a)","(?-i-s:a)","(?:a)","(?1:a)","(?<1>a)","(?<a-b>c)","(?P<n>a)","(?)","(?","(","(?i","(?m:^a)","(?ims:a)","(?-ims:a)","[(?#]","\\(?#","(?i:a)B","(?&a)","(?|a)","(?u:a)","(?<n","(?I:a)","(?i:","a(?#b)c","(?#","(?<n>a)(?<n>b)"].forEach(function (p) {
  ["", "u"].forEach(function (f) { var r; try { new RegExp(p, f); r = "ok"; } catch (e) { r = e.name; } log(p + " /" + f + " => " + r); });
});
[["(?i:a)b","Ab"],["(?i:a)b","AB"],["(?-i:a)b","aB","i"],["(?-i:a)b","AB","i"],["(?s:.)","\n"],["(?m:^)b","a\nb"],["(?s-m:.^)b","\nb","m"],["a(?i:b(?-i:c))d","aBcd"],["a(?i:b(?-i:c))d","aBCd"]].forEach(function (c) { log(c.join(" ").replace(/\n/g,"\\n") + " => " + new RegExp(c[0], c[2] || "").test(c[1])); });
