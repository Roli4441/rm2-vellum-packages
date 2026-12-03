.pragma library

// The news sources and the text work on their pages: RSS items in, readable blocks out.
// Plain functions on strings, so node can test them too (test_feeds.js).

var SOURCES = [
    { id: "telex", name: "Telex", url: "https://telex.hu/rss" },
    { id: "444", name: "444", url: "https://444.hu/feed" }
];

// Where the article text sits on a page, and where it ends. Pages not listed here
// fall back to every paragraph of the page.
var PAGES = [
    { host: "telex.hu", start: "article-html-content", ends: ["article-hint", "article-endbox", "class=\"recommendation"] },
    { host: "444.hu", start: "slotArticle", ends: ["</article>"] }
];

var NAMED = { amp: "&", lt: "<", gt: ">", quot: "\"", apos: "'", nbsp: " ", hellip: "…", ndash: "–", mdash: "—",
    bdquo: "„", ldquo: "“", rdquo: "”", lsquo: "‘", rsquo: "’", laquo: "«", raquo: "»", shy: "", deg: "°",
    euro: "€", copy: "©", middot: "·", bull: "•", times: "×" };

function decode(s) {
    return s.replace(/&(#x[0-9a-fA-F]+|#[0-9]+|[a-zA-Z]+);/g, function(all, e) {
        if (e.charAt(0) === "#") {
            var code = e.charAt(1) === "x" || e.charAt(1) === "X" ? parseInt(e.substring(2), 16) : parseInt(e.substring(1), 10);
            return isNaN(code) ? all : String.fromCodePoint(code);
        }
        return NAMED.hasOwnProperty(e) ? NAMED[e] : all;
    });
}

function uncdata(s) {
    return s.replace(/<!\[CDATA\[([\s\S]*?)\]\]>/g, "$1");
}

// HTML fragment -> one line of plain text.
function text(html) {
    return decode(html.replace(/<br\s*\/?>/gi, " ").replace(/<[^>]*>/g, "")).replace(/\s+/g, " ").trim();
}

function tag(xml, name) {
    var m = new RegExp("<" + name + "(?:\\s[^>]*)?>([\\s\\S]*?)</" + name + ">").exec(xml);
    return m ? uncdata(m[1]).trim() : "";
}

var MONTHS = { Jan: 0, Feb: 1, Mar: 2, Apr: 3, May: 4, Jun: 5, Jul: 6, Aug: 7, Sep: 8, Oct: 9, Nov: 10, Dec: 11 };

// "Sun, 29 Nov 2026 22:27:37 +0100" -> ms since 1970, 0 if unreadable.
function parseDate(s) {
    var m = /(\d{1,2})\s+([A-Z][a-z]{2})\s+(\d{4})\s+(\d{1,2}):(\d{2})(?::(\d{2}))?\s*([+-]\d{4}|GMT|UTC|Z)?/.exec(s);
    if (!m || !MONTHS.hasOwnProperty(m[2])) return 0;
    var t = Date.UTC(+m[3], MONTHS[m[2]], +m[1], +m[4], +m[5], +(m[6] || 0));
    var z = m[7];
    if (z && (z.charAt(0) === "+" || z.charAt(0) === "-")) {
        var minutes = (+z.substring(1, 3)) * 60 + (+z.substring(3, 5));
        t -= (z.charAt(0) === "+" ? 1 : -1) * minutes * 60000;
    }
    return t;
}

// The tracking tail of a link is not part of the article's identity.
function cleanLink(link) {
    return decode(link).replace(/[?#].*$/, "");
}

// Article HTML -> [{ kind: "p" | "h" | "quote" | "li", text }]
function blocks(html) {
    var out = [];
    var re = /<(p|h2|h3|h4|blockquote|li)\b[^>]*>([\s\S]*?)<\/\1>/gi;
    var m;
    while ((m = re.exec(html)) !== null) {
        var t = text(m[2]);
        if (t === "") continue;
        var name = m[1].toLowerCase();
        out.push({ kind: name === "p" ? "p" : name === "blockquote" ? "quote" : name === "li" ? "li" : "h", text: t });
    }
    return out;
}

function length(list) {
    var n = 0;
    for (var i = 0; i < list.length; i++) n += list[i].text.length;
    return n;
}

// RSS XML -> items, newest first.
function parseFeed(xml, source) {
    var items = [];
    var parts = xml.split(/<item[\s>]/).slice(1);
    for (var i = 0; i < parts.length; i++) {
        var x = parts[i].split("</item>")[0];
        var link = cleanLink(tag(x, "link"));
        var title = text(tag(x, "title"));
        if (!link || !title) continue;
        var content = blocks(tag(x, "content:encoded"));
        items.push({
            id: link,
            source: source,
            title: title,
            link: link,
            // A date in another format, or none: still an article of now, not one to throw away as old.
            date: parseDate(tag(x, "pubDate")) || Date.parse(tag(x, "pubDate")) || Date.now(),
            // One category is a section (Telex: Külföld); several are tags (444), not shown.
            category: x.split("<category").length === 2 ? text(tag(x, "category")) : "",
            author: text(tag(x, "author") || tag(x, "dc:creator")),
            summary: text(tag(x, "description")),
            // A feed that carries the whole text saves a download; a teaser doesn't count.
            body: length(content) >= 400 ? content : null
        });
    }
    items.sort(function(a, b) { return b.date - a.date; });
    return items;
}

// An article page -> its text blocks, [] when nothing readable was found.
function parseArticle(html, link) {
    var host = (/^https?:\/\/(?:www\.)?([^\/]+)/.exec(link) || [])[1] || "";
    var part = html;
    for (var i = 0; i < PAGES.length; i++) {
        if (PAGES[i].host !== host) continue;
        var start = html.indexOf(PAGES[i].start);
        if (start < 0) break;
        part = html.substring(start);
        var end = part.length;
        for (var j = 0; j < PAGES[i].ends.length; j++) {
            var at = part.indexOf(PAGES[i].ends[j]);
            if (at > 0 && at < end) end = at;
        }
        part = part.substring(0, end);
        break;
    }
    return blocks(part.replace(/<(script|style|figure|nav|footer)\b[\s\S]*?<\/\1>/gi, ""));
}

if (typeof module !== "undefined")
    module.exports = { SOURCES: SOURCES, parseFeed: parseFeed, parseArticle: parseArticle, parseDate: parseDate, decode: decode };
