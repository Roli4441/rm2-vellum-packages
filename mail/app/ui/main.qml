import QtQuick 2.15

// AppLoad frontend: reads the rm-mail feed on the VM. FEED_URL is filled in by build.py.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    readonly property string feedUrl: "@FEED_URL@"
    property var messages: []
    property var current: null
    property string status: ""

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
            else if (xhr.status === 0) root.status = "Hiba: nem érhető el a szerver (nincs wifi, vagy HTTPS-hiba)";
            else root.status = "Hiba: " + (data && data.error ? data.error : ("HTTP " + xhr.status));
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
            root.status = "Hiba: a szerver nem válaszolt időben";
        }
    }

    function refresh() {
        status = "Frissítés…";
        request("/inbox", function(d) {
            messages = d.messages || [];
            var errors = d.errors || [];
            if (errors.length) status = errors.join("\n");
            else if (!messages.length) status = "Nincs levél a beérkezettek között";
            else status = "Frissítve " + Qt.formatTime(new Date(), "HH:mm");
        });
    }

    function open(m) {
        status = "Betöltés…";
        request("/msg/" + m.account + "/" + m.uid, function(d) { current = d; status = ""; });
    }

    function shortDate(ts) {
        if (!ts) return "";
        var d = new Date(ts * 1000), now = new Date();
        return d.toDateString() === now.toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDate(d, "MM.dd.");
    }

    Component.onCompleted: refresh()

    // Toolbar
    Rectangle {
        id: bar
        anchors { left: parent.left; right: parent.right; top: parent.top }
        height: 110
        color: "white"

        Row {
            anchors { left: parent.left; leftMargin: 30; verticalCenter: parent.verticalCenter }
            spacing: 20
            Button { label: root.current ? "‹ Vissza" : "Frissítés"; onClicked: { if (root.current) root.current = null; else root.refresh(); } }
        }
        Text {
            anchors.centerIn: parent
            text: root.current ? "" : "Levelek"
            font.pixelSize: 44; font.bold: true
        }
        Button {
            anchors { right: parent.right; rightMargin: 30; verticalCenter: parent.verticalCenter }
            label: "Bezár"; onClicked: root.close()
        }
        Rectangle { anchors { left: parent.left; right: parent.right; bottom: parent.bottom } height: 3; color: "black" }
    }

    Text {
        id: statusLine
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 20 }
        text: root.status
        visible: text !== ""
        font.pixelSize: 26; color: "#444"; wrapMode: Text.Wrap
    }

    // Inbox list
    ListView {
        id: list
        visible: !root.current
        anchors { left: parent.left; right: parent.right; top: bar.bottom; bottom: statusLine.top; margins: 20 }
        clip: true
        model: root.messages
        boundsBehavior: Flickable.StopAtBounds
        delegate: Item {
            width: list.width
            height: 150
            MouseArea { anchors.fill: parent; onClicked: root.open(modelData) }
            Text {
                id: sender
                anchors { left: parent.left; right: when.left; top: parent.top; topMargin: 18; rightMargin: 20 }
                text: (modelData.unread ? "● " : "") + modelData.from
                font.pixelSize: 34; font.bold: modelData.unread; elide: Text.ElideRight
            }
            Text {
                id: when
                anchors { right: parent.right; top: sender.top }
                text: root.shortDate(modelData.date)
                font.pixelSize: 28
            }
            Text {
                anchors { left: parent.left; right: parent.right; top: sender.bottom; topMargin: 8 }
                text: modelData.subject
                font.pixelSize: 30; elide: Text.ElideRight
            }
            Text {
                anchors { left: parent.left; right: parent.right; bottom: line.top; bottomMargin: 10 }
                text: modelData.accountName
                font.pixelSize: 22; color: "#555"; elide: Text.ElideRight
            }
            Rectangle { id: line; anchors { left: parent.left; right: parent.right; bottom: parent.bottom } height: 1; color: "#888" }
        }
    }

    // Message view
    Flickable {
        id: reader
        visible: root.current !== null
        anchors { left: parent.left; right: parent.right; top: bar.bottom; bottom: statusLine.top; margins: 40 }
        clip: true
        contentHeight: body.y + body.height
        boundsBehavior: Flickable.StopAtBounds
        onVisibleChanged: contentY = 0

        Column {
            id: head
            width: reader.width
            spacing: 8
            Text { width: parent.width; text: root.current ? root.current.subject : ""; font.pixelSize: 40; font.bold: true; wrapMode: Text.Wrap }
            Text { width: parent.width; text: root.current ? root.current.from : ""; font.pixelSize: 28; wrapMode: Text.Wrap }
            Text { width: parent.width; text: root.current ? root.current.date + " · " + root.current.accountName : ""; font.pixelSize: 24; color: "#555"; wrapMode: Text.Wrap }
            Text {
                width: parent.width
                visible: !!(root.current && root.current.attachments && root.current.attachments.length > 0)
                text: root.current ? "Mellékletek: " + root.current.attachments.join(", ") : ""
                font.pixelSize: 24; wrapMode: Text.Wrap
            }
            Rectangle { width: parent.width; height: 2; color: "black" }
        }
        Text {
            id: body
            y: head.height + 24
            width: reader.width
            text: root.current ? root.current.body : ""
            textFormat: Text.PlainText
            font.pixelSize: 30; wrapMode: Text.Wrap; lineHeight: 1.2
        }
    }

    component Button: Rectangle {
        property alias label: caption.text
        signal clicked
        width: caption.width + 50; height: 70
        border { width: 3; color: "black" } radius: 10
        Text { id: caption; anchors.centerIn: parent; font.pixelSize: 30 }
        MouseArea { anchors.fill: parent; onClicked: parent.clicked() }
    }
}
