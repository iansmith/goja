// Which escapes and braces a pattern can have, with the u flag and without. The expected log, in
// regexp_escape_chrome.json, is that of Chrome 159.
var pats=[];
var chars="ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_/!\"#$%&'(),.:;<=>?@[]^`{|}~*+\\é ";
for (var c of chars){pats.push("\\"+c);pats.push("[\\"+c+"]");}
pats.push("]","}","{","a{","a{1","a{1}","a{,1}","{1}","(?=a)*","(?!a){1}","(?<=a)*","\\1","(a)\\1","(a)\\2","\\00","\\01","\\u{110000}","\\u{","\\u00","\\x1","\\x{2}","[\\x{2}]","\\c","\\ca","\\c1","[\\c]","[\\c1]","[\\d-a]","[a-\\d]","[b-a]","\\k","\\k<a>","(?<a>.)\\k<a>","(?<a>.)\\k<b>","\\p{L}","\\p{Foo}","\\p","\\pL","[\\p{L}-z]","a**","a{2,1}","[","(",")","*","\\");
for (var p of pats) for (var f of ["u",""]) { var r; try { new RegExp(p, f); r = "ok" } catch (e) { r = e.name } log(p+" /"+f+" "+r); }
