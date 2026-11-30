.pragma library

// The last downloaded data of an app, kept on the tablet, so a screen shows it at once
// and while offline, and a refresh only replaces it. Every AppLoad app shares this file,
// so keys start with the app's id:
//   Cache.save("idokep/Budapest", data); var hit = Cache.load("idokep/Budapest")
//   hit === null, or { value, saved } where saved is ms since 1970.
// Storage is a QtCore Settings ini file that AppWindow attaches; not LocalStorage,
// because the tablet's Qt has no SQLite driver. Apps with a Go backend (Claude,
// Tinta) keep their cache in the backend instead.

var store = null;
var index = null; // key -> saved, for prune()

// Called by AppWindow while it is created, before any app code runs.
function attach(settings) {
    store = settings;
    index = null;
    return true;
}

function detach(settings) {
    if (store === settings) {
        store.sync();
        store = null;
        index = null;
    }
}

// Keys become [A-Za-z0-9_] only: "/" would be a group in the ini file.
function slot(key) {
    return "k_" + String(key).replace(/[^A-Za-z0-9]/g, function(c) {
        return "_" + ("000" + c.charCodeAt(0).toString(16)).slice(-4);
    });
}

function keys() {
    if (index === null) {
        try { index = JSON.parse(store.value("index", "{}")); } catch (e) { index = {}; }
    }
    return index;
}

function load(key) {
    if (!store) return null;
    try {
        var saved = keys()[key];
        var text = store.value(slot(key), "");
        return saved && text ? { value: JSON.parse(text), saved: saved } : null;
    } catch (e) {
        console.warn("Cache.load " + key + ": " + e);
        return null;
    }
}

// A failed save only costs the offline copy, never the screen.
function save(key, value) {
    if (!store) return;
    try {
        store.setValue(slot(key), JSON.stringify(value));
        keys()[key] = Date.now();
        store.setValue("index", JSON.stringify(index));
    } catch (e) {
        console.warn("Cache.save " + key + ": " + e);
    }
}

function remove(key) {
    if (!store || !keys().hasOwnProperty(key)) return;
    store.setValue(slot(key), "");
    delete index[key];
    store.setValue("index", JSON.stringify(index));
}

// Keeps the newest `keep` entries whose key starts with prefix, e.g. opened messages.
function prune(prefix, keep) {
    if (!store) return;
    var all = keys();
    var mine = Object.keys(all).filter(function(k) { return k.indexOf(prefix) === 0; });
    mine.sort(function(a, b) { return all[b] - all[a]; });
    for (var i = keep; i < mine.length; i++) remove(mine[i]);
}

// "07:12" today, "11.29. 21:37" before: for "mentett adat: …" in a status line.
function when(saved) {
    var d = new Date(saved);
    return d.toDateString() === new Date().toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDateTime(d, "MM.dd. HH:mm");
}
