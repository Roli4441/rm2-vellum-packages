// Live check of the parser against the real feeds and one article of each:
//   node test_feeds.js
// .pragma is QML-only; strip it so node can load the same file.
const fs = require("fs");
const src = fs.readFileSync(__dirname + "/ui/feeds.js", "utf8").replace(/^\.pragma library/m, "");
const m = { exports: {} };
new Function("module", src)(m);
const F = m.exports;

const assert = (ok, msg) => { if (!ok) { console.error("HIBA: " + msg); process.exitCode = 1; } };
assert(F.parseDate("Sun, 29 Nov 2026 22:27:37 +0100") === Date.UTC(2026, 10, 29, 21, 27, 37), "parseDate");
assert(F.decode("&bdquo;a&rdquo; &#8211; &#x151;") === "„a” – ő", "decode");

(async () => {
    for (const s of F.SOURCES) {
        const xml = await (await fetch(s.url)).text();
        const items = F.parseFeed(xml, s.id);
        assert(items.length >= 10, s.id + ": kevés cikk: " + items.length);
        const withBody = items.filter(i => i.body).length;
        console.log(`${s.name}: ${items.length} cikk, ${withBody} teljes szöveggel a feedben`);
        console.log("  " + new Date(items[0].date).toISOString() + " " + items[0].title);
        // The page parser is the fallback for every source, so check it on a real article
        // (one with a summary; sponsored items can be empty).
        const item = items.find(i => !i.body && i.summary.length > 40) || items.find(i => i.body);
        const html = await (await fetch(item.link)).text();
        const body = F.parseArticle(html, item.link);
        const chars = body.reduce((n, b) => n + b.text.length, 0);
        assert(chars > 300, s.id + ": rövid cikkszöveg (" + chars + "): " + item.link);
        console.log(`  oldalról: ${body.length} bekezdés, ${chars} karakter: ${item.link}`);
        console.log("  " + body.slice(0, 2).map(b => b.text.substring(0, 70)).join("\n  "));
        console.log("  … " + body[body.length - 1].text.substring(0, 70));
    }
})();
