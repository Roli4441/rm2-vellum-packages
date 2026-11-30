.pragma library
.import QtQuick.LocalStorage 2.0 as Sql

// The last downloaded data of an app, kept on the tablet (SQLite through LocalStorage),
// so a screen shows it at once and while offline, and a refresh only replaces it.
// Every AppLoad app shares this one database, so keys start with the app's id:
//   Cache.save("idokep/Budapest", data); var hit = Cache.load("idokep/Budapest")
//   hit === null, or { value, saved } where saved is ms since 1970.
// Apps with a Go backend (Claude, Tinta) keep their cache in the backend instead.

var db = null;

function open() {
    if (db) return db;
    db = Sql.LocalStorage.openDatabaseSync("appcache", "", "Az appok utoljára letöltött adatai", 20 * 1024 * 1024);
    db.transaction(function(tx) {
        tx.executeSql("CREATE TABLE IF NOT EXISTS cache (key TEXT PRIMARY KEY, value TEXT, saved INTEGER)");
    });
    return db;
}

function load(key) {
    var hit = null;
    try {
        open().readTransaction(function(tx) {
            var rs = tx.executeSql("SELECT value, saved FROM cache WHERE key = ?", [key]);
            if (rs.rows.length)
                hit = { value: JSON.parse(rs.rows.item(0).value), saved: rs.rows.item(0).saved };
        });
    } catch (e) {
        console.warn("Cache.load " + key + ": " + e);
    }
    return hit;
}

// A failed save only costs the offline copy, never the screen.
function save(key, value) {
    try {
        open().transaction(function(tx) {
            tx.executeSql("INSERT OR REPLACE INTO cache (key, value, saved) VALUES (?, ?, ?)",
                          [key, JSON.stringify(value), Date.now()]);
        });
    } catch (e) {
        console.warn("Cache.save " + key + ": " + e);
    }
}

// Keeps the newest `keep` entries whose key starts with prefix, e.g. opened messages.
function prune(prefix, keep) {
    try {
        open().transaction(function(tx) {
            tx.executeSql("DELETE FROM cache WHERE key LIKE ? AND key NOT IN " +
                          "(SELECT key FROM cache WHERE key LIKE ? ORDER BY saved DESC LIMIT ?)",
                          [prefix + "%", prefix + "%", keep]);
        });
    } catch (e) {
        console.warn("Cache.prune " + prefix + ": " + e);
    }
}

// "07:12" today, "11.29. 21:37" before: for "mentett adat: …" in a status line.
function when(saved) {
    var d = new Date(saved);
    return d.toDateString() === new Date().toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDateTime(d, "MM.dd. HH:mm");
}
