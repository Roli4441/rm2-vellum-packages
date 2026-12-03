import QtQuick 2.15
import "Theme.js" as Theme
import "feeds.js" as Feeds
import "store.js" as Store

// Hírek: Telex and 444 on e-ink. The tablet downloads the feeds and the article
// pages itself, keeps them in the shared cache and reads them offline.
AppWindow {
    id: root

    property string source: "" // "" = every source
    property var items: []
    property var article: null // the open item
    property var blocks: null  // its text, null while unknown
    property string status: ""
    property string updated: ""
    property bool busy: false
    property int unread: 0
    // Each refresh gets a number; answers that belong to an older one are dropped.
    property int generation: 0

    function sourceName(id) {
        for (var i = 0; i < Feeds.SOURCES.length; i++)
            if (Feeds.SOURCES[i].id === id) return Feeds.SOURCES[i].name;
        return id;
    }

    function when(ms) {
        if (!ms) return "";
        var d = new Date(ms);
        return d.toDateString() === new Date().toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDateTime(d, "MM.dd. HH:mm");
    }

    // source "unread" is the tab of unread articles from every source.
    function reload() {
        items = source === "unread" ? Store.list("").filter(function(i) { return !i.read; }) : Store.list(source);
        unread = Store.unread();
    }

    function markAllRead() {
        Store.markAllRead(source === "unread" ? "" : source);
        reload();
    }

    // GET with a time limit; XMLHttpRequest has none of its own here.
    // gen -1: the answer is wanted even if a refresh starts meanwhile.
    function get(url, gen, onDone, onFail) {
        var xhr = new XMLHttpRequest();
        var timer = Qt.createQmlObject("import QtQuick 2.15; Timer { interval: 30000 }", root);
        var finished = false;
        function finish(ok, value) {
            if (finished) return;
            finished = true;
            timer.destroy();
            if (gen >= 0 && gen !== root.generation) return;
            if (ok) onDone(value); else onFail(value);
        }
        // No xhr.abort(): it can crash this Qt; finish() drops a late answer instead.
        timer.triggered.connect(function() { finish(false, "nem válaszolt időben"); });
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            if (xhr.status === 200) finish(true, xhr.responseText);
            else finish(false, xhr.status === 0 ? "nincs kapcsolat (wifi?)" : "HTTP " + xhr.status);
        };
        timer.start();
        xhr.open("GET", url);
        xhr.send();
    }

    function refresh() {
        if (busy) return;
        var gen = ++generation;
        busy = true;
        var errors = [];
        var i = 0;
        function next() {
            if (i >= Feeds.SOURCES.length) return done();
            var s = Feeds.SOURCES[i++];
            root.status = s.name + " letöltése…";
            get(s.url, gen, function(xml) {
                try {
                    var got = Feeds.parseFeed(xml, s.id);
                    if (!got.length) throw new Error("üres a hírfolyam");
                    Store.save(got);
                } catch (e) { errors.push(s.name + ": " + e.message); }
                next();
            }, function(err) { errors.push(s.name + ": " + err); next(); });
        }
        function done() {
            if (errors.length < Feeds.SOURCES.length) {
                root.updated = Qt.formatDateTime(new Date(), "MM.dd. HH:mm");
                Store.setMeta("updated", root.updated);
            }
            root.reload();
            var problem = errors.length
                ? "Hiba: " + errors.join(" · ") + (root.updated ? " · mentett adat: " + root.updated : "") : "";
            if (errors.length === Feeds.SOURCES.length) {
                root.status = problem;
                root.busy = false;
            } else {
                prefetch(gen, problem);
            }
        }
        next();
    }

    // Downloads the text of every article that doesn't have it yet, one at a time.
    // endStatus: what the status line says afterwards (a feed's error, or nothing).
    function prefetch(gen, endStatus) {
        var todo = Store.missing(80);
        var n = 0;
        function stop(status) {
            Store.flush();
            root.busy = false;
            root.status = status;
            root.reload();
        }
        function next() {
            if (gen !== root.generation) return;
            if (n >= todo.length) return stop(endStatus);
            var it = todo[n++];
            root.status = "Cikkek letöltése offline olvasáshoz: " + n + " / " + todo.length;
            get(it.link, gen, function(html) {
                Store.setBody(it.id, Feeds.parseArticle(html, it.link), true);
                next();
            }, function(err) {
                // The wifi went away: stop, the rest would only wait for a timeout each.
                if (err.indexOf("HTTP") !== 0) return stop("Hiba: " + err + " · a többi cikk a következő frissítéskor jön");
                Store.failed(it.id, true);
                next();
            });
        }
        next();
    }

    function open(item) {
        article = item;
        blocks = Store.body(item.id);
        // An empty text is a download that found nothing: worth another try.
        if (blocks !== null && blocks.length === 0) blocks = null;
        Store.markRead(item.id);
        reader.toTop();
        // Not downloaded yet: try now, while it's being looked at.
        if (blocks === null) {
            get(item.link, -1, function(html) {
                var b = Feeds.parseArticle(html, item.link);
                Store.setBody(item.id, b);
                if (root.article && root.article.id === item.id) root.blocks = b;
            }, function(err) {
                if (root.article && root.article.id === item.id) root.blocks = [];
            });
        }
    }

    function closeArticle() {
        article = null;
        blocks = null;
        reload();
    }

    function nextArticle() {
        for (var i = 0; i < items.length - 1; i++)
            if (items[i].id === article.id) return open(items[i + 1]);
        closeArticle();
    }

    onSourceChanged: { pager.page = 0; reload(); }
    Component.onCompleted: { updated = Store.getMeta("updated"); reload(); refresh(); }
    // Fresh news while the app stays open.
    Timer { interval: 30 * 60 * 1000; repeat: true; running: true; onTriggered: root.refresh() }

    Header {
        id: header
        title: root.article ? root.sourceName(root.article.source) : "Hírek"
        status: root.article
            ? [root.article.category, root.article.author, root.when(root.article.date)].filter(function(s) { return s; }).join(" · ")
            : root.status !== "" ? root.status
            : root.updated !== "" ? "Frissítve: " + root.updated + " · " + root.items.length + " cikk · "
                + root.unread + " olvasatlan" : ""

        PillButton {
            width: 300
            visible: !root.article && root.unread > 0 && !root.busy
            label: "Mind olvasott"
            onClicked: root.markAllRead()
        }
        PillButton {
            width: 240
            visible: !root.article
            label: root.busy ? "Frissítés..." : "Frissítés"
            onClicked: root.refresh()
        }
        PillButton {
            width: 200
            visible: root.article !== null
            label: "Vissza"
            onClicked: root.closeArticle()
        }
        PillButton {
            width: 180
            label: "Bezár"
            onClicked: root.close()
        }
    }

    Item {
        id: content
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: parent.bottom }
        anchors { leftMargin: Theme.margin; rightMargin: Theme.margin; topMargin: 32; bottomMargin: 40 }

        // The list
        Row {
            id: tabs
            visible: !root.article
            spacing: 16
            Repeater {
                model: [{ id: "", name: "Mind" }, { id: "unread", name: "Olvasatlan" }].concat(Feeds.SOURCES)
                PillButton {
                    width: modelData.id === "unread" ? 260 : 200
                    label: modelData.name
                    selected: root.source === modelData.id
                    onClicked: root.source = modelData.id
                }
            }
        }
        Pager {
            id: pager
            anchors { left: parent.left; right: parent.right; top: tabs.bottom; topMargin: Theme.gap; bottom: parent.bottom }
            visible: !root.article
            items: root.items
            perPage: 7
            rowHeight: 192
            delegate: Item {
                Card {
                    anchors { fill: parent; bottomMargin: 16 }
                    onClicked: root.open(row)
                    Label {
                        id: rowTitle
                        anchors { left: parent.left; right: parent.right; top: parent.top; margins: 28; topMargin: 18 }
                        text: row.title
                        wrapMode: Text.Wrap
                        maximumLineCount: 2
                        elide: Text.ElideRight
                        lineHeight: 0.95
                        font.pixelSize: 36
                        font.weight: row.read ? Font.Normal : Font.DemiBold
                    }
                    // Unread: a dot before the line. Outfit has no ● glyph.
                    Rectangle {
                        id: dot
                        anchors { left: parent.left; leftMargin: 28; verticalCenter: meta.verticalCenter }
                        width: row.read ? 0 : 16; height: 16; radius: 8
                        color: Theme.ink
                    }
                    Label {
                        id: meta
                        anchors { left: dot.right; leftMargin: row.read ? 0 : 12; right: parent.right; rightMargin: 28; bottom: parent.bottom; bottomMargin: 14 }
                        elide: Text.ElideRight
                        text: [root.sourceName(row.source), row.category, root.when(row.date)]
                            .filter(function(s) { return s; }).join(" · ") + (row.offline ? "" : " · nincs letöltve")
                        font.pixelSize: Theme.smallSize
                    }
                }
            }
        }
        Label {
            anchors.centerIn: parent
            visible: !root.article && root.items.length === 0
            text: root.busy ? "Letöltés..." : root.source === "unread" ? "Mindent elolvastál." : "Még nincs cikk. Wifin nyomd meg a Frissítést."
            font.pixelSize: 36
        }

        // The article
        PageView {
            id: reader
            anchors.fill: parent
            visible: root.article !== null
            spacing: 26

            toolbar: PillButton {
                width: 340
                label: "Következő cikk"
                onClicked: root.nextArticle()
            }

            Label {
                width: parent.width
                text: root.article ? root.article.title : ""
                wrapMode: Text.Wrap
                lineHeight: 0.95
                font.pixelSize: 52
                font.weight: Font.Bold
            }
            Label {
                width: parent.width
                visible: text !== "" && !(root.blocks && root.blocks.length && root.blocks[0].text.indexOf(text.substring(0, 60)) === 0)
                text: root.article ? root.article.summary : ""
                wrapMode: Text.Wrap
                lineHeight: 1.15
                font.pixelSize: 36
                font.weight: Font.DemiBold
            }
            Rectangle { width: parent.width * 0.3; height: Theme.line; color: Theme.ink }
            Label {
                width: parent.width
                visible: root.blocks === null || root.blocks.length === 0
                text: root.blocks === null ? "Betöltés..."
                    : "Ennek a cikknek a szövegét nem sikerült letölteni. Az eredeti: " + (root.article ? root.article.link : "")
                wrapMode: Text.Wrap
                font.pixelSize: Theme.bodySize
            }
            Repeater {
                model: root.blocks || []
                Item {
                    width: reader.width
                    height: para.height
                    Rectangle {
                        visible: modelData.kind === "quote"
                        width: 8; height: parent.height
                        color: Theme.ink
                    }
                    Label {
                        id: para
                        x: modelData.kind === "quote" ? 36 : 0
                        width: parent.width - x
                        text: (modelData.kind === "li" ? "•  " : "") + modelData.text
                        wrapMode: Text.Wrap
                        lineHeight: modelData.kind === "h" ? 1.0 : 1.3
                        font.pixelSize: modelData.kind === "h" ? 40 : 34
                        font.weight: modelData.kind === "h" ? Font.Bold : Font.Normal
                        font.italic: modelData.kind === "quote"
                    }
                }
            }
        }
    }
}
