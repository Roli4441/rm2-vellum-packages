import QtQuick 2.15
import "Theme.js" as Theme
import "Cache.js" as Cache

// AppLoad frontend: reads the rm-mail feed on the VM. FEED_URL is filled in by build.py.
AppWindow {
    id: root

    readonly property string feedUrl: "@FEED_URL@"
    property var messages: []
    property var current: null
    property string status: ""
    // When the inbox on screen was downloaded; it stays while offline or refreshing.
    property string savedAt: ""

    property var pending: null

    function request(path, onDone) {
        if (feedUrl.indexOf("https://") !== 0) {
            status = "Hiba: hiányzik a szerver címe, a build.py-t a címmel kell futtatni";
            return;
        }
        if (pending) pending.abort();
        var xhr = new XMLHttpRequest();
        pending = xhr;
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE || pending !== xhr) return;
            pending = null;
            timeout.stop();
            var data = null;
            try { data = JSON.parse(xhr.responseText); } catch (e) {}
            if (xhr.status === 200 && data) onDone(data);
            else if (xhr.status === 0) root.fail("nem érhető el a szerver (nincs wifi, vagy HTTPS-hiba)");
            else root.fail(data && data.error ? data.error : ("HTTP " + xhr.status));
        };
        xhr.open("GET", feedUrl + path);
        xhr.send();
        timeout.restart();
    }

    // XMLHttpRequest has no timeout of its own here; a hung request would leave "Frissítés…" forever.
    Timer {
        id: timeout
        interval: 45000
        onTriggered: {
            if (!root.pending) return;
            var xhr = root.pending;
            root.pending = null;
            xhr.abort();
            root.fail("a szerver nem válaszolt időben");
        }
    }

    function fail(message) {
        status = "Hiba: " + message + (savedAt !== "" ? " · mentett adat: " + savedAt : "");
    }

    function refresh() {
        status = "Frissítés…" + (savedAt !== "" ? " · mentett adat: " + savedAt : "");
        request("/inbox", function(d) {
            messages = d.messages || [];
            Cache.save("rm-mail/inbox", messages);
            savedAt = Qt.formatTime(new Date(), "HH:mm");
            var errors = d.errors || [];
            if (errors.length) status = errors.join("\n");
            else if (!messages.length) status = "Nincs levél a beérkezettek között";
            else status = "Frissítve " + Qt.formatTime(new Date(), "HH:mm");
        });
    }

    // An opened message is kept too (the newest 100), so it reads again offline.
    function open(m) {
        var key = "rm-mail/msg/" + m.account + "/" + m.uid;
        var hit = Cache.load(key);
        if (hit) {
            current = hit.value;
            return;
        }
        status = "Betöltés…";
        request("/msg/" + m.account + "/" + m.uid, function(d) {
            current = d;
            status = "";
            Cache.save(key, d);
            Cache.prune("rm-mail/msg/", 100);
        });
    }

    function shortDate(ts) {
        if (!ts) return "";
        var d = new Date(ts * 1000), now = new Date();
        return d.toDateString() === now.toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDate(d, "MM.dd.");
    }

    Component.onCompleted: {
        var hit = Cache.load("rm-mail/inbox");
        if (hit) {
            messages = hit.value;
            savedAt = Cache.when(hit.saved);
        }
        refresh();
    }

    Header {
        id: header
        title: root.current ? "Levél" : "Levelek"
        status: root.current && root.status === "" ? root.current.accountName : root.status

        PillButton { width: 240; visible: !root.current; label: "Frissítés"; onClicked: root.refresh() }
        PillButton { width: 200; visible: root.current !== null; label: "Vissza"; onClicked: root.current = null }
        PillButton { width: 180; label: "Bezár"; onClicked: root.close() }
    }

    Item {
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: parent.bottom }
        anchors { leftMargin: Theme.margin; rightMargin: Theme.margin; topMargin: 32; bottomMargin: 40 }

        // Inbox
        Pager {
            anchors.fill: parent
            visible: !root.current
            items: root.messages
            perPage: 8
            rowHeight: 176
            delegate: Item {
                Card {
                    anchors { fill: parent; bottomMargin: 16 }
                    onClicked: root.open(row)
                    Rectangle {
                        id: dot
                        anchors { left: parent.left; leftMargin: 28; verticalCenter: sender.verticalCenter }
                        width: row.unread ? 16 : 0; height: 16; radius: 8
                        color: Theme.ink
                    }
                    Label {
                        id: sender
                        anchors { left: dot.right; leftMargin: row.unread ? 12 : 0; right: when.left; rightMargin: 20; top: parent.top; topMargin: 16 }
                        text: row.from
                        font.pixelSize: 34
                        font.weight: row.unread ? Font.DemiBold : Font.Normal
                        elide: Text.ElideRight
                    }
                    Label {
                        id: when
                        anchors { right: parent.right; rightMargin: 28; top: sender.top }
                        text: root.shortDate(row.date)
                        font.pixelSize: 28
                    }
                    Label {
                        anchors { left: parent.left; leftMargin: 28; right: parent.right; rightMargin: 28; top: sender.bottom; topMargin: 6 }
                        text: row.subject
                        font.pixelSize: 30
                        elide: Text.ElideRight
                    }
                    Label {
                        anchors { left: parent.left; leftMargin: 28; right: parent.right; rightMargin: 28; bottom: parent.bottom; bottomMargin: 12 }
                        text: row.accountName
                        font.pixelSize: 22
                        elide: Text.ElideRight
                    }
                }
            }
        }
        Label {
            anchors.centerIn: parent
            visible: !root.current && root.messages.length === 0
            text: "Nincs megjeleníthető levél."
            font.pixelSize: 36
        }

        // One message
        PageView {
            id: reader
            anchors.fill: parent
            visible: root.current !== null
            spacing: 12
            onVisibleChanged: toTop()

            Label {
                width: parent.width
                text: root.current ? root.current.subject : ""
                font.pixelSize: Theme.headingSize; font.weight: Font.Bold
                wrapMode: Text.Wrap
            }
            Label { width: parent.width; text: root.current ? root.current.from : ""; font.pixelSize: 30; wrapMode: Text.Wrap }
            Label { width: parent.width; text: root.current ? root.current.date : ""; font.pixelSize: Theme.smallSize; wrapMode: Text.Wrap }
            Label {
                width: parent.width
                visible: !!(root.current && root.current.attachments && root.current.attachments.length > 0)
                text: root.current && root.current.attachments ? "Mellékletek: " + root.current.attachments.join(", ") : ""
                font.pixelSize: Theme.smallSize; wrapMode: Text.Wrap
            }
            Item { width: 1; height: 8 }
            Rectangle { width: parent.width * 0.3; height: Theme.line; color: Theme.ink }
            Item { width: 1; height: 16 }
            Label {
                width: parent.width
                text: root.current ? root.current.body : ""
                textFormat: Text.PlainText
                font.pixelSize: Theme.bodySize; wrapMode: Text.Wrap; lineHeight: 1.25
            }
        }
    }
}
