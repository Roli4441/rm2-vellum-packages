import QtQuick 2.15
import "Theme.js" as Theme
import "Cache.js" as Cache
import "idokep.js" as Idokep

// AppLoad frontend: downloads the town's idokep.hu pages and shows them for e-ink.
// TOWNS is filled in by build.py.
AppWindow {
    id: root

    readonly property var towns: @TOWNS@
    property int townIndex: 0
    readonly property string town: towns[townIndex]

    property var now: null
    property var hourly: []
    property var daily: []
    property string status: ""
    // When the data on screen was downloaded; it stays while offline or refreshing.
    property double savedMs: 0
    property double lastTryMs: 0
    function savedNote() { return now ? " · mentett adat: " + Cache.when(savedMs) : ""; }
    // The hourly forecast, a page of hours at a time.
    property int hourPage: 0
    readonly property int hoursPerPage: 8
    readonly property int hourPages: Math.max(1, Math.ceil(hourly.length / hoursPerPage))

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
        status = "Hiba: " + message + savedNote();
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
        status = "Frissítés…" + savedNote();
        lastTryMs = Date.now();
        timeout.restart();
        get(Idokep.currentUrl(name), gen, function(html) {
            var current = Idokep.parseCurrent(html, name);
            get(Idokep.forecastUrl(name), gen, function(html2) {
                var f = Idokep.parseForecast(html2, name);
                root.now = current;
                root.hourly = f.hourly;
                root.daily = f.daily;
                Cache.save("idokep/" + name, { now: current, hourly: f.hourly, daily: f.daily });
                root.savedMs = Date.now();
                timeout.stop();
                root.status = "Frissítve " + Qt.formatTime(new Date(), "HH:mm") + " · forrás: idokep.hu";
                root.hourPage = Math.min(root.hourPage, root.hourPages - 1);
            });
        });
    }

    function selectTown(i) {
        if (i === townIndex) return;
        townIndex = i;
        showSaved();
        refresh();
    }

    function showSaved() {
        var hit = Cache.load("idokep/" + town);
        now = hit ? hit.value.now : null;
        hourly = hit ? hit.value.hourly : [];
        daily = hit ? hit.value.daily : [];
        savedMs = hit ? hit.saved : 0;
        hourPage = 0;
        page.toTop();
    }

    // The day's own number decides, so a saved forecast opened the next day isn't mislabelled.
    function dayTitle(d) {
        var t = new Date();
        var n = parseInt(d.dayNum, 10);
        if (n === t.getDate()) return "Ma";
        t.setDate(t.getDate() + 1);
        return n === t.getDate() ? "Holnap" : d.dayName;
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

    Component.onCompleted: { showSaved(); refresh(); }

    // Refresh by itself while the app stays open. Checked every minute against the clock,
    // because a timer doesn't count the time the tablet slept.
    Timer {
        interval: 60000; repeat: true; running: true
        onTriggered: if (Date.now() - root.lastTryMs > 30 * 60 * 1000) root.refresh()
    }

    Header {
        id: header
        title: root.town
        status: root.status

        PillButton { width: 240; label: "Frissítés"; onClicked: root.refresh() }
        PillButton { width: 180; label: "Bezár"; onClicked: root.close() }
    }

    Item {
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: parent.bottom }
        anchors { leftMargin: Theme.margin; rightMargin: Theme.margin; topMargin: 32; bottomMargin: 40 }

        // Town tabs, only when build.py got more than one town.
        Row {
            id: tabs
            visible: root.towns.length > 1
            height: visible ? Theme.buttonHeight : 0
            spacing: 16
            Repeater {
                model: root.towns
                PillButton {
                    label: modelData
                    selected: index === root.townIndex
                    onClicked: root.selectTown(index)
                }
            }
        }

        PageView {
            id: page
            anchors { left: parent.left; right: parent.right; top: tabs.bottom; topMargin: tabs.visible ? Theme.gap : 0; bottom: parent.bottom }
            visible: root.now !== null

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
                        Label {
                            text: root.now ? root.now.temp + "°" : ""
                            font.pixelSize: 140; font.weight: Font.Bold
                        }
                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            text: root.now ? root.now.desc : ""
                            font.pixelSize: Theme.headingSize
                        }
                    }
                    Label {
                        width: parent.width
                        text: root.now ? "Napkelte " + root.now.sunrise + " · napnyugta " + root.now.sunset : ""
                        font.pixelSize: 28; wrapMode: Text.Wrap
                    }
                    Label {
                        width: parent.width
                        visible: text !== ""
                        text: root.now ? root.now.front : ""
                        font.pixelSize: 28; wrapMode: Text.Wrap
                    }
                }
            }

            // Hourly, a page of hours at a time
            Card {
                width: parent.width
                height: 372
                Item {
                    id: hourHead
                    anchors { left: parent.left; right: parent.right; top: parent.top; margins: 20; leftMargin: 28 }
                    height: 64
                    Label {
                        anchors.verticalCenter: parent.verticalCenter
                        text: "Óránként"
                        font.pixelSize: 34; font.weight: Font.DemiBold
                    }
                    Row {
                        anchors.right: parent.right
                        spacing: 12
                        visible: root.hourPages > 1
                        Label {
                            anchors.verticalCenter: parent.verticalCenter
                            text: (root.hourPage + 1) + " / " + root.hourPages
                            font.pixelSize: Theme.smallSize
                        }
                        PillButton {
                            width: 100; height: 64; fontSize: 44; label: "‹"
                            enabled: root.hourPage > 0
                            onClicked: root.hourPage = Math.max(0, root.hourPage - 1)
                        }
                        PillButton {
                            width: 100; height: 64; fontSize: 44; label: "›"
                            enabled: root.hourPage < root.hourPages - 1
                            onClicked: root.hourPage = Math.min(root.hourPages - 1, root.hourPage + 1)
                        }
                    }
                }
                Row {
                    id: hours
                    anchors { left: parent.left; right: parent.right; top: hourHead.bottom; margins: 12 }
                    Repeater {
                        model: root.hourly.slice(root.hourPage * root.hoursPerPage, (root.hourPage + 1) * root.hoursPerPage)
                        Item {
                            id: hour
                            readonly property int at: root.hourPage * root.hoursPerPage + index
                            readonly property bool newDay: at > 0 && modelData.dayOffset !== root.hourly[at - 1].dayOffset
                            width: hours.width / root.hoursPerPage; height: 270
                            Rectangle {
                                visible: hour.newDay
                                width: 2; height: parent.height; color: Theme.ink
                            }
                            Column {
                                anchors.horizontalCenter: parent.horizontalCenter
                                spacing: 4
                                Label {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: hour.newDay || (index === 0 && modelData.dayOffset > 0) ? root.dayLabel(modelData.dayOffset) : " "
                                    font.pixelSize: 22; font.weight: Font.Bold
                                }
                                Label {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: modelData.hour
                                    font.pixelSize: 30
                                }
                                Image {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: 80; height: 80
                                    sourceSize { width: 80; height: 80 }
                                    source: modelData.icon
                                    asynchronous: true
                                }
                                Label {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: modelData.temp + "°"
                                    font.pixelSize: 36; font.weight: Font.Bold
                                }
                                Label {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    text: root.shortWind(modelData.wind)
                                    font.pixelSize: 22
                                }
                                Label {
                                    anchors.horizontalCenter: parent.horizontalCenter
                                    width: hour.width - 10; horizontalAlignment: Text.AlignHCenter
                                    visible: modelData.alert !== ""
                                    text: modelData.alert
                                    font.pixelSize: 20; elide: Text.ElideRight
                                }
                            }
                        }
                    }
                }
            }

            // Daily
            Repeater {
                model: root.daily
                Column {
                    width: page.width
                    spacing: 10
                    Item {
                        width: parent.width
                        height: 100
                        Column {
                            id: dayCol
                            width: 210
                            anchors.verticalCenter: parent.verticalCenter
                            Label { text: root.dayTitle(modelData); font.pixelSize: 34; font.weight: Font.Bold }
                            Label { text: root.shortDate(modelData.date); font.pixelSize: Theme.smallSize }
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
                            Label { width: parent.width; text: modelData.desc; font.pixelSize: 30; elide: Text.ElideRight }
                            Label {
                                width: parent.width
                                visible: modelData.alerts.length > 0
                                text: modelData.alerts.join(", ")
                                font.pixelSize: Theme.smallSize; elide: Text.ElideRight
                            }
                        }
                        Row {
                            id: temps
                            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                            spacing: 20
                            Label { width: 90; horizontalAlignment: Text.AlignRight; text: root.signed(modelData.max); font.pixelSize: 38; font.weight: Font.Bold }
                            Label { width: 90; horizontalAlignment: Text.AlignRight; text: root.signed(modelData.min); font.pixelSize: 38 }
                        }
                    }
                    Label {
                        width: parent.width
                        visible: modelData.textTitle !== ""
                        text: modelData.textTitle
                        font.pixelSize: 28; font.weight: Font.Bold; wrapMode: Text.Wrap
                    }
                    Label {
                        width: parent.width
                        visible: modelData.text !== ""
                        text: modelData.text
                        font.pixelSize: Theme.smallSize; wrapMode: Text.Wrap; lineHeight: 1.15
                    }
                    Rectangle { width: parent.width; height: 2; color: Theme.ink }
                }
            }
        }

        Label {
            anchors.centerIn: parent
            visible: root.now === null
            text: root.status.indexOf("Hiba") === 0 ? "Nincs mentett adat. Wifin nyomd meg a Frissítést." : "Betöltés..."
            font.pixelSize: 36
        }
    }
}
