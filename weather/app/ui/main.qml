import QtQuick 2.15
import "idokep.js" as Idokep

// AppLoad frontend: downloads the town's idokep.hu pages and shows them for e-ink.
// TOWNS is filled in by build.py.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    readonly property var towns: @TOWNS@
    property int townIndex: 0
    readonly property string town: towns[townIndex]

    property var now: null
    property var hourly: []
    property var daily: []
    property string status: ""

    // Each refresh gets a number; answers that belong to an older refresh are dropped.
    property int generation: 0

    function get(url, gen, onDone) {
        var xhr = new XMLHttpRequest();
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE || gen !== root.generation) return;
            if (xhr.status === 200) {
                try { onDone(xhr.responseText); } catch (e) { root.fail(e.message); }
            } else if (xhr.status === 0) root.fail("nem érhető el az Időkép (nincs wifi?)");
            else root.fail("az Időkép hibát adott: HTTP " + xhr.status);
        };
        xhr.open("GET", url);
        xhr.send();
    }

    function fail(message) {
        timeout.stop();
        status = "Hiba: " + message;
    }

    // XMLHttpRequest has no timeout of its own here; without this a hung request leaves "Frissítés…" forever.
    Timer {
        id: timeout
        interval: 60000
        onTriggered: { root.generation++; root.fail("az Időkép nem válaszolt időben"); }
    }

    function refresh() {
        var gen = ++generation;
        var name = town;
        status = "Frissítés…";
        timeout.restart();
        get(Idokep.currentUrl(name), gen, function(html) {
            var current = Idokep.parseCurrent(html, name);
            get(Idokep.forecastUrl(name), gen, function(html2) {
                var f = Idokep.parseForecast(html2, name);
                root.now = current;
                root.hourly = f.hourly;
                root.daily = f.daily;
                timeout.stop();
                root.status = "Frissítve " + Qt.formatTime(new Date(), "HH:mm") + " · forrás: idokep.hu";
                page.contentY = 0;
                hours.positionViewAtBeginning();
            });
        });
    }

    function selectTown(i) {
        if (i === townIndex) return;
        townIndex = i;
        now = null; hourly = []; daily = [];
        refresh();
    }

    // "Gyenge északkeleti szél" -> "gyenge ÉK"
    function shortWind(text) {
        var dirs = [["északkeleti", "ÉK"], ["északnyugati", "ÉNy"], ["délkeleti", "DK"], ["délnyugati", "DNy"],
                    ["északi", "É"], ["déli", "D"], ["keleti", "K"], ["nyugati", "Ny"]];
        var t = text.toLowerCase();
        for (var i = 0; i < dirs.length; i++)
            if (t.indexOf(dirs[i][0]) >= 0)
                return t.split(" ")[0] === dirs[i][0] ? dirs[i][1] : t.split(" ")[0] + " " + dirs[i][1];
        return t.replace(" szél", "");
    }

    function dayLabel(offset) {
        if (offset === 1) return "holnap";
        if (offset === 2) return "holnapután";
        return "";
    }

    // "2026. november 30." -> "nov. 30."
    function shortDate(date) {
        var m = /(\S+)\s+(\d+)\.\s*$/.exec(date);
        return m ? m[1].substring(0, 3) + ". " + m[2] + "." : date;
    }

    function signed(t) { return t === null || t === undefined ? "–" : t + "°"; }

    Component.onCompleted: refresh()

    // Refresh by itself while the app stays open.
    Timer { interval: 30 * 60 * 1000; repeat: true; running: true; onTriggered: root.refresh() }

    // Toolbar
    Rectangle {
        id: bar
        anchors { left: parent.left; right: parent.right; top: parent.top }
        height: 110
        color: "white"

        Button {
            anchors { left: parent.left; leftMargin: 30; verticalCenter: parent.verticalCenter }
            label: "Frissítés"; onClicked: root.refresh()
        }
        Text {
            anchors.centerIn: parent
            text: root.town
            font.pixelSize: 44; font.bold: true
        }
        Button {
            anchors { right: parent.right; rightMargin: 30; verticalCenter: parent.verticalCenter }
            label: "Bezár"; onClicked: root.close()
        }
        Rectangle { anchors { left: parent.left; right: parent.right; bottom: parent.bottom } height: 3; color: "black" }
    }

    // Town tabs, only when build.py got more than one town.
    Row {
        id: tabs
        visible: root.towns.length > 1
        anchors { left: parent.left; right: parent.right; top: bar.bottom; margins: visible ? 20 : 0 }
        height: visible ? 70 : 0
        spacing: 16
        Repeater {
            model: root.towns
            Rectangle {
                width: tabText.width + 50; height: 66; radius: 33
                color: index === root.townIndex ? "black" : "white"
                border { width: 3; color: "black" }
                Text {
                    id: tabText
                    anchors.centerIn: parent
                    text: modelData; font.pixelSize: 30
                    color: index === root.townIndex ? "white" : "black"
                }
                MouseArea { anchors.fill: parent; onClicked: root.selectTown(index) }
            }
        }
    }

    Text {
        id: statusLine
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 20 }
        text: root.status
        visible: text !== ""
        font.pixelSize: 26; color: "#444"; wrapMode: Text.Wrap
    }

    Flickable {
        id: page
        anchors { left: parent.left; right: parent.right; top: tabs.bottom; bottom: statusLine.top; margins: 30 }
        clip: true
        contentHeight: content.height
        boundsBehavior: Flickable.StopAtBounds
        visible: root.now !== null

        Column {
            id: content
            width: page.width
            spacing: 30

            // Right now
            Row {
                width: parent.width
                spacing: 30
                Image {
                    width: 220; height: 220
                    sourceSize { width: 220; height: 220 }
                    source: root.now ? root.now.icon : ""
                    asynchronous: true
                }
                Column {
                    width: parent.width - 250
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 6
                    Row {
                        spacing: 30
                        Text {
                            text: root.now ? root.now.temp + "°" : ""
                            font.pixelSize: 140; font.bold: true
                        }
                        Text {
                            anchors.verticalCenter: parent.verticalCenter
                            text: root.now ? root.now.desc : ""
                            font.pixelSize: 44
                        }
                    }
                    Text {
                        width: parent.width
                        text: root.now ? "Napkelte " + root.now.sunrise + " · napnyugta " + root.now.sunset : ""
                        font.pixelSize: 28; wrapMode: Text.Wrap
                    }
                    Text {
                        width: parent.width
                        visible: text !== ""
                        text: root.now ? root.now.front : ""
                        font.pixelSize: 28; color: "#444"; wrapMode: Text.Wrap
                    }
                }
            }

            Rectangle { width: parent.width; height: 2; color: "black" }

            // Hourly: swipe sideways
            ListView {
                id: hours
                width: parent.width
                height: 260
                orientation: ListView.Horizontal
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                model: root.hourly
                delegate: Item {
                    width: 150; height: hours.height
                    Rectangle {
                        visible: index > 0 && modelData.dayOffset !== root.hourly[index - 1].dayOffset
                        width: 2; height: parent.height; color: "black"
                    }
                    Column {
                        anchors.horizontalCenter: parent.horizontalCenter
                        spacing: 4
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: index > 0 && modelData.dayOffset !== root.hourly[index - 1].dayOffset
                                  ? root.dayLabel(modelData.dayOffset) : " "
                            font.pixelSize: 22; font.bold: true
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: modelData.hour
                            font.pixelSize: 30
                        }
                        Image {
                            anchors.horizontalCenter: parent.horizontalCenter
                            width: 90; height: 90
                            sourceSize { width: 90; height: 90 }
                            source: modelData.icon
                            asynchronous: true
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: modelData.temp + "°"
                            font.pixelSize: 38; font.bold: true
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: root.shortWind(modelData.wind)
                            font.pixelSize: 22; color: "#444"
                        }
                        Text {
                            anchors.horizontalCenter: parent.horizontalCenter
                            width: 140; horizontalAlignment: Text.AlignHCenter
                            visible: modelData.alert !== ""
                            text: modelData.alert
                            font.pixelSize: 20; elide: Text.ElideRight
                        }
                    }
                }
            }

            Rectangle { width: parent.width; height: 2; color: "black" }

            // Daily
            Repeater {
                model: root.daily
                Column {
                    width: content.width
                    spacing: 10
                    Item {
                        width: parent.width
                        height: 100
                        Column {
                            id: dayCol
                            width: 210
                            anchors.verticalCenter: parent.verticalCenter
                            Text { text: index === 0 ? "Ma" : index === 1 ? "Holnap" : modelData.dayName; font.pixelSize: 34; font.bold: true }
                            Text { text: root.shortDate(modelData.date); font.pixelSize: 26; color: "#444" }
                        }
                        Image {
                            id: dayIcon
                            anchors { left: dayCol.right; verticalCenter: parent.verticalCenter }
                            width: 90; height: 90
                            sourceSize { width: 90; height: 90 }
                            source: modelData.icon
                            asynchronous: true
                        }
                        Column {
                            anchors { left: dayIcon.right; leftMargin: 24; right: temps.left; rightMargin: 20; verticalCenter: parent.verticalCenter }
                            Text { width: parent.width; text: modelData.desc; font.pixelSize: 30; elide: Text.ElideRight }
                            Text {
                                width: parent.width
                                visible: modelData.alerts.length > 0
                                text: modelData.alerts.join(", ")
                                font.pixelSize: 26; elide: Text.ElideRight
                            }
                        }
                        Row {
                            id: temps
                            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                            spacing: 20
                            Text { width: 90; horizontalAlignment: Text.AlignRight; text: root.signed(modelData.max); font.pixelSize: 38; font.bold: true }
                            Text { width: 90; horizontalAlignment: Text.AlignRight; text: root.signed(modelData.min); font.pixelSize: 38; color: "#555" }
                        }
                    }
                    Text {
                        width: parent.width
                        visible: modelData.textTitle !== ""
                        text: modelData.textTitle
                        font.pixelSize: 28; font.bold: true; wrapMode: Text.Wrap
                    }
                    Text {
                        width: parent.width
                        visible: modelData.text !== ""
                        text: modelData.text
                        font.pixelSize: 26; wrapMode: Text.Wrap; lineHeight: 1.15
                    }
                    Rectangle { width: parent.width; height: 1; color: "#888" }
                }
            }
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
