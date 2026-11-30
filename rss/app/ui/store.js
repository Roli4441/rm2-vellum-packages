.pragma library
.import QtQuick.LocalStorage 2.0 as Sql

// The articles on the tablet (SQLite through LocalStorage), so the app reads offline.
// An article's body is a JSON list of text blocks; NULL until it is downloaded,
// "[]" when its page had nothing readable.

var KEEP_DAYS = 14;
var db = null;

function open() {
    if (db) return db;
    db = Sql.LocalStorage.openDatabaseSync("hirek", "", "Hírek: cikkek offline", 20 * 1024 * 1024);
    db.transaction(function(tx) {
        tx.executeSql("CREATE TABLE IF NOT EXISTS items (id TEXT PRIMARY KEY, source TEXT, title TEXT, link TEXT, " +
                      "date INTEGER, category TEXT, author TEXT, summary TEXT, body TEXT, read INTEGER DEFAULT 0, " +
                      "tries INTEGER DEFAULT 0)");
        tx.executeSql("CREATE INDEX IF NOT EXISTS items_date ON items (date)");
        tx.executeSql("CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT)");
    });
    return db;
}

// New items go in; known ones keep their body and read mark.
function save(items) {
    open().transaction(function(tx) {
        for (var i = 0; i < items.length; i++) {
            var it = items[i];
            var body = it.body ? JSON.stringify(it.body) : null;
            tx.executeSql("INSERT OR IGNORE INTO items (id, source, title, link, date, category, author, summary, body) " +
                          "VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
                          [it.id, it.source, it.title, it.link, it.date, it.category, it.author, it.summary, body]);
            tx.executeSql("UPDATE items SET title = ?, summary = ?, category = ?, author = ?, body = COALESCE(body, ?) WHERE id = ?",
                          [it.title, it.summary, it.category, it.author, body, it.id]);
        }
        tx.executeSql("DELETE FROM items WHERE date < ?", [Date.now() - KEEP_DAYS * 86400000]);
    });
}

// Newest first, without bodies. source "" means every source.
function list(source) {
    var out = [];
    open().readTransaction(function(tx) {
        var rs = tx.executeSql("SELECT id, source, title, link, date, category, author, summary, read, body IS NOT NULL AS offline " +
                               "FROM items WHERE ? = '' OR source = ? ORDER BY date DESC LIMIT 300", [source, source]);
        for (var i = 0; i < rs.rows.length; i++) {
            var r = rs.rows.item(i);
            out.push({ id: r.id, source: r.source, title: r.title, link: r.link, date: r.date, category: r.category,
                       author: r.author, summary: r.summary, read: r.read === 1, offline: r.offline === 1 });
        }
    });
    return out;
}

function body(id) {
    var text = null;
    open().readTransaction(function(tx) {
        var rs = tx.executeSql("SELECT body FROM items WHERE id = ?", [id]);
        if (rs.rows.length) text = rs.rows.item(0).body;
    });
    return text === null ? null : JSON.parse(text);
}

function setBody(id, blocks) {
    open().transaction(function(tx) {
        tx.executeSql("UPDATE items SET body = ? WHERE id = ?", [JSON.stringify(blocks), id]);
    });
}

// A download that failed; after three the article isn't fetched in the background again.
function failed(id) {
    open().transaction(function(tx) {
        tx.executeSql("UPDATE items SET tries = tries + 1 WHERE id = ?", [id]);
    });
}

function markRead(id) {
    open().transaction(function(tx) {
        tx.executeSql("UPDATE items SET read = 1 WHERE id = ?", [id]);
    });
}

// What still needs its text for offline reading, newest first.
function missing(limit) {
    var out = [];
    open().readTransaction(function(tx) {
        var rs = tx.executeSql("SELECT id, link FROM items WHERE body IS NULL AND tries < 3 ORDER BY date DESC LIMIT ?", [limit]);
        for (var i = 0; i < rs.rows.length; i++)
            out.push({ id: rs.rows.item(i).id, link: rs.rows.item(i).link });
    });
    return out;
}

function getMeta(key) {
    var value = "";
    open().readTransaction(function(tx) {
        var rs = tx.executeSql("SELECT value FROM meta WHERE key = ?", [key]);
        if (rs.rows.length) value = rs.rows.item(0).value;
    });
    return value;
}

function setMeta(key, value) {
    open().transaction(function(tx) {
        tx.executeSql("INSERT OR REPLACE INTO meta (key, value) VALUES (?, ?)", [key, value]);
    });
}
