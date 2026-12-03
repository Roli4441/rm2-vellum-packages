import QtQuick 2.15
import "Theme.js" as Theme
import "Cache.js" as Cache

// AppLoad frontend: reads the rm-mail feed on the VM. FEED_URL is filled in by build.py.
AppWindow {
    id: root

    readonly property string feedUrl: "@FEED_URL@"
    property var messages: []
    property var current: null
    // The inbox's line (refresh time, errors) and the line of the message being opened.
    property string status: ""
    property string msgStatus: ""
    // When the inbox on screen was downloaded; it stays while offline or refreshing.
    property string savedAt: ""

    // The list on screen: one account or all ("" = all), optionally unread only.
    property string account: ""
    property bool unreadOnly: false
    readonly property var accounts: {
        var seen = [];
        for (var i = 0; i < messages.length; i++)
            if (seen.indexOf(messages[i].accountName) < 0) seen.push(messages[i].accountName);
        return seen;
    }
    readonly property var shown: messages.filter(function(m) {
        return (account === "" || m.accountName === account) && (!unreadOnly || m.unread);
    })
    readonly property int unread: messages.filter(function(m) { return m.unread; }).length
    onAccountsChanged: if (account !== "" && accounts.indexOf(account) < 0) account = ""
    onAccountChanged: pager.page = 0
    onUnreadOnlyChanged: pager.page = 0

    // The newest request of each kind ("inbox", "msg"); an older one's answer is ignored.
    property var pending: ({})

    function request(kind, path, onDone, onFail) {
        if (feedUrl.indexOf("https://") !== 0) {
            onFail("hiányzik a szerver címe, a build.py-t a címmel kell futtatni");
            return;
        }
        // No abort() of the old request: it can crash this Qt. Its answer is ignored instead.
        var xhr = new XMLHttpRequest();
        // XMLHttpRequest has no timeout of its own here; a hung request would leave "Frissítés…" forever.
        var timer = Qt.createQmlObject("import QtQuick 2.15; Timer { interval: 45000 }", root);
        var finished = false;
        function finish(error, data) {
            if (finished) return;
            finished = true;
            timer.destroy();
            if (pending[kind] !== xhr) return;
            pending[kind] = null;
            if (error === "") onDone(data); else onFail(error);
        }
        pending[kind] = xhr;
        timer.triggered.connect(function() { finish("a szerver nem válaszolt időben"); });
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var data = null;
            try { data = JSON.parse(xhr.responseText); } catch (e) {}
            if (xhr.status === 200 && data) finish("", data);
            else if (xhr.status === 0) finish("nem érhető el a szerver (nincs wifi, vagy HTTPS-hiba)");
            else finish(data && data.error ? data.error : ("HTTP " + xhr.status));
        };
        xhr.open("GET", feedUrl + path);
        xhr.send();
        timer.start();
    }

    function savedNote() { return savedAt !== "" ? " · mentett adat: " + savedAt : ""; }

    function refresh() {
        status = "Frissítés…" + savedNote();
        request("inbox", "/inbox", function(d) {
            var fresh = d.messages || [];
            var errors = d.errors || [];
            var stale = d.stale || [];
            for (var i = 0; i < stale.length; i++)
                errors.push(stale[i].accountName + ": utolsó frissítés " + Cache.when(stale[i].received * 1000));
            // Every account failed and nothing came: the list on screen is worth more than an empty one.
            if (errors.length && !fresh.length && messages.length) {
                status = "Hiba: " + errors.join(" · ") + savedNote();
                return;
            }
            messages = fresh;
            Cache.save("rm-mail/inbox", messages);
            savedAt = Qt.formatTime(new Date(), "HH:mm");
            if (errors.length) status = "Hiba: " + errors.join(" · ");
            else if (!messages.length) status = "Nincs levél a beérkezettek között";
            else status = "Frissítve " + savedAt + " · " + (unread ? unread + " olvasatlan" : "nincs olvasatlan");
        }, function(message) {
            status = "Hiba: " + message + savedNote();
        });
    }

    // An opened message is kept too (the newest 100), so it reads again offline.
    function open(m) {
        var key = "rm-mail/msg/" + m.account + "/" + m.uid;
        var hit = Cache.load(key);
        if (hit) {
            msgStatus = "";
            current = hit.value;
            return;
        }
        msgStatus = "Levél betöltése…";
        request("msg", "/msg/" + m.account + "/" + m.uid, function(d) {
            msgStatus = "";
            current = d;
            Cache.save(key, d);
            Cache.prune("rm-mail/msg/", 100);
        }, function(message) {
            msgStatus = "Hiba: " + message;
        });
    }

    function closeMessage() {
        current = null;
        msgStatus = "";
    }

    function shortDate(ts) {
        if (!ts) return "";
        var d = new Date(ts * 1000), now = new Date();
        return d.toDateString() === now.toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDate(d, "MM.dd.");
    }

    // "elso@gmail.com" -> "elso": short enough for a tab.
    function shortAccount(name) {
        var at = name.indexOf("@");
        return at > 0 ? name.substring(0, at) : name;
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
        status: root.msgStatus !== "" ? root.msgStatus : root.current ? root.current.accountName : root.status

        PillButton { width: 240; visible: !root.current; label: "Frissítés"; onClicked: root.refresh() }
        PillButton { width: 200; visible: root.current !== null; label: "Vissza"; onClicked: root.closeMessage() }
        PillButton { width: 180; label: "Bezár"; onClicked: root.close() }
    }

    Item {
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: parent.bottom }
        anchors { leftMargin: Theme.margin; rightMargin: Theme.margin; topMargin: 32; bottomMargin: 40 }

        // Filters: the accounts (only when there is more than one) and unread only.
        Row {
            id: tabs
            visible: !root.current
            height: Theme.buttonHeight
            spacing: 16
            Repeater {
                model: root.accounts.length > 1 ? [""].concat(root.accounts) : []
                PillButton {
                    label: modelData === "" ? "Mind" : root.shortAccount(modelData)
                    selected: root.account === modelData
                    onClicked: root.account = modelData
                }
            }
        }
        PillButton {
            anchors.right: parent.right
            visible: !root.current
            label: "Csak olvasatlan" + (root.unread ? " (" + root.unread + ")" : "")
            selected: root.unreadOnly
            onClicked: root.unreadOnly = !root.unreadOnly
        }

        // Inbox
        Pager {
            id: pager
            anchors { left: parent.left; right: parent.right; top: tabs.bottom; topMargin: Theme.gap; bottom: parent.bottom }
            visible: !root.current
            items: root.shown
            perPage: 7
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
            visible: !root.current && root.shown.length === 0
            text: root.messages.length === 0 ? "Nincs megjeleníthető levél."
                : root.unreadOnly ? "Nincs olvasatlan levél." : "Ebben a fiókban nincs levél."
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
            Label {
                width: parent.width
                // "ts" in the tablet's own time zone; "date" is the text an older server or saved copy has.
                text: !root.current ? "" : root.current.ts
                    ? Qt.formatDateTime(new Date(root.current.ts * 1000), "yyyy.MM.dd. HH:mm") : (root.current.date || "")
                font.pixelSize: Theme.smallSize; wrapMode: Text.Wrap
            }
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
