.pragma library
.import "Cache.js" as Cache

// The articles on the tablet, so the app reads offline. Kept with the shared Cache:
// "hirek/items" is the list (without text), "hirek/body/<link>" one article's text
// blocks; no body entry yet = not downloaded, [] = its page had nothing readable.

var KEEP_DAYS = 14;
var items = null; // id -> item

function all() {
    if (items === null) {
        var hit = Cache.load("hirek/items");
        items = {};
        var list = hit ? hit.value : [];
        for (var i = 0; i < list.length; i++) items[list[i].id] = list[i];
    }
    return items;
}

function persist() {
    var list = [];
    for (var id in items) list.push(items[id]);
    Cache.save("hirek/items", list);
}

// New items go in; known ones keep their body and read mark. Old ones go.
function save(fresh) {
    var map = all();
    for (var i = 0; i < fresh.length; i++) {
        var it = fresh[i];
        var old = map[it.id];
        map[it.id] = {
            id: it.id, source: it.source, title: it.title, link: it.link, date: it.date,
            category: it.category, author: it.author, summary: it.summary,
            read: old ? old.read : false,
            offline: old ? old.offline : false,
            tries: old ? old.tries : 0
        };
        if (it.body && !map[it.id].offline) {
            Cache.save("hirek/body/" + it.id, it.body);
            map[it.id].offline = true;
        }
    }
    var cutoff = Date.now() - KEEP_DAYS * 86400000;
    for (var id in map) {
        if (map[id].date < cutoff) {
            Cache.remove("hirek/body/" + id);
            delete map[id];
        }
    }
    persist();
}

// Newest first, without bodies. source "" means every source.
function list(source) {
    var out = [];
    var map = all();
    for (var id in map)
        if (source === "" || map[id].source === source) out.push(map[id]);
    out.sort(function(a, b) { return b.date - a.date; });
    return out.slice(0, 300);
}

function body(id) {
    var hit = Cache.load("hirek/body/" + id);
    return hit ? hit.value : null;
}

// later: the caller saves the list itself with flush(), once after many changes.
function setBody(id, blocks, later) {
    Cache.save("hirek/body/" + id, blocks);
    if (all()[id]) {
        // A page with nothing readable counts as a failed try, not as downloaded.
        if (blocks.length) items[id].offline = true; else items[id].tries++;
        if (!later) persist();
    }
}

// A download that failed; after three the article isn't fetched in the background again.
function failed(id, later) {
    if (all()[id]) {
        items[id].tries++;
        if (!later) persist();
    }
}

function flush() {
    if (items !== null) persist();
}

function unread() {
    var n = 0;
    var map = all();
    for (var id in map) if (!map[id].read) n++;
    return n;
}

// source "" means every source.
function markAllRead(source) {
    var map = all();
    for (var id in map)
        if (source === "" || map[id].source === source) map[id].read = true;
    persist();
}

function markRead(id) {
    if (all()[id]) {
        items[id].read = true;
        persist();
    }
}

// What still needs its text for offline reading, newest first.
function missing(limit) {
    return list("").filter(function(it) { return !it.offline && it.tries < 3; })
        .slice(0, limit).map(function(it) { return { id: it.id, link: it.link }; });
}

function getMeta(key) {
    var hit = Cache.load("hirek/meta/" + key);
    return hit ? hit.value : "";
}

function setMeta(key, value) {
    Cache.save("hirek/meta/" + key, value);
}
