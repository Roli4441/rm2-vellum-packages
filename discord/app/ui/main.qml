import QtQuick 2.15
import "Theme.js" as Theme
import "Cache.js" as Cache

// AppLoad frontend of the rm-discord server on the VM. API_URL is filled in by build.py.
// Screens: login (QR code), home (DMs / servers), guild (its channels), channel (messages).
AppWindow {
    id: root

    readonly property string apiUrl: "@API_URL@"
    property string page: "home"     // login, home, guild, channel
    property string tab: "dms"       // dms, guilds
    property var status: ({})
    property var home: ({ dms: [], guilds: [], rev: -1 })
    property var guild: null
    property var chat: null          // { id, title, messages, hasMore, rev, canSend }
    property string chatId: ""
    property string draft: ""
    property bool writing: false
    property string line: ""         // the header's status line
    property string savedAt: ""
    property int qrRev: 0
    property bool sending: false
    property bool confirmLogout: false

    // ---- networking ----

    function request(method, path, body, onDone, onError) {
        if (apiUrl.indexOf("@") === 0) {
            line = "Hiba: hiányzik a szerver címe, a build.py-t a címmel kell futtatni";
            return;
        }
        // No abort() of old requests (it can crash this Qt); each answer is handled on its own.
        var xhr = new XMLHttpRequest();
        var done = false;
        var timer = Qt.createQmlObject('import QtQuick 2.15; Timer { interval: 45000 }', root);
        timer.triggered.connect(function() {
            if (done) return;
            done = true;
            timer.destroy();
            (onError || root.fail)("a szerver nem válaszolt időben");
        });
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE || done) return;
            done = true;
            timer.stop();
            timer.destroy();
            var data = null;
            try { data = JSON.parse(xhr.responseText); } catch (e) {}
            if (xhr.status === 200 && data) onDone(data);
            else {
                var msg = xhr.status === 0 ? "nem érhető el a szerver (nincs wifi?)"
                        : (data && data.error ? data.error : "HTTP " + xhr.status);
                if (xhr.status === 401) root.refreshStatus();
                (onError || root.fail)(msg);
            }
        };
        xhr.open(method, apiUrl + path);
        if (body !== null) xhr.setRequestHeader("Content-Type", "application/json");
        xhr.send(body === null ? null : JSON.stringify(body));
        timer.start();
    }

    function fail(msg) {
        line = "Hiba: " + msg + (savedAt !== "" ? " · mentett adat: " + savedAt : "");
    }

    function stateLine() {
        var s = status.state;
        if (s === "ready") return "Kapcsolódva · " + Qt.formatTime(new Date(), "HH:mm");
        if (s === "connecting") return "Kapcsolódás a Discordhoz…";
        if (s === "waiting") return "Nincs kapcsolat a Discorddal, újrapróbálja… (" + (status.error || "") + ")";
        if (s === "error") return "Hiba: " + (status.error || "ismeretlen");
        return "";
    }

    function refreshStatus() {
        request("GET", "/status", null, function(d) {
            var wasLogin = page === "login";
            var oldStage = (status.login || {}).stage;
            status = d;
            if (d.state === "logged_out") {
                page = "login";
                // A new QR only when a new login starts, so the code doesn't redraw every poll.
                if (d.login && d.login.stage === "scan" && oldStage !== "scan") qrRev++;
                // An error from starting the login stays readable until the next step.
                if (d.login && d.login.stage && d.login.stage !== "error") line = "";
                return;
            }
            if (wasLogin) page = "home";
            if (page === "home") loadHome();
        });
    }

    function loadHome() {
        request("GET", "/home", null, function(d) {
            // rev moves with every message anywhere; only a changed list is worth a redraw.
            if (JSON.stringify([d.dms, d.guilds]) !== JSON.stringify([home.dms, home.guilds])) {
                home = d;
                Cache.save("discord/home", d);
            }
            savedAt = Qt.formatTime(new Date(), "HH:mm");
            if (page === "home") line = stateLine();
        });
    }

    function openGuild(g) {
        guild = { id: g.id, name: g.name, channels: [] };
        page = "guild";
        var hit = Cache.load("discord/guild/" + g.id);
        if (hit) guild = hit.value;
        line = "Betöltés…";
        loadGuild();
    }

    function loadGuild() {
        var id = guild.id;
        request("GET", "/guild/" + id, null, function(d) {
            if (!guild || guild.id !== id) return;
            if (JSON.stringify(d.channels) !== JSON.stringify(guild.channels)) guild = d;
            Cache.save("discord/guild/" + id, d);
            if (page === "guild") line = stateLine();
        });
    }

    function count(rows) {
        var n = 0;
        for (var i = 0; rows && i < rows.length; i++) if (rows[i].unread) n++;
        return n ? " (" + n + ")" : "";
    }

    function openChannel(id, title) {
        chatId = id;
        chat = { id: id, title: title, messages: [], hasMore: false, rev: -1, canSend: true };
        var hit = Cache.load("discord/chan/" + id);
        if (hit) chat = hit.value;
        writing = false;
        draft = "";
        page = "channel";
        line = "Betöltés…";
        loadChannel(true);
    }

    function loadChannel(first) {
        var id = chatId;
        request("GET", "/channel/" + id + (first ? "?reload=1" : ""), null, function(d) {
            if (page !== "channel" || chatId !== id) return;
            if (!first && chat && d.rev === chat.rev) return;
            var atEnd = first || messages.atEnd();
            // Replacing the list would jump to its top: remember the message that is on top now.
            var top = messages.list.indexAt(10, messages.list.contentY + 10);
            var topId = !atEnd && top >= 0 && chat.messages[top] ? chat.messages[top].id : "";
            chat = d;
            for (var i = 0; topId !== "" && i < d.messages.length; i++)
                if (d.messages[i].id === topId) messages.list.positionViewAtIndex(i, ListView.Beginning);
            Cache.save("discord/chan/" + id, d);
            Cache.prune("discord/chan/", 30);
            line = d.canSend ? stateLine() : "Ebbe a csatornába nem írhatsz";
            if (atEnd) messages.toEnd();
            request("POST", "/channel/" + id + "/ack", {}, function() {}, function() {});
        });
    }

    function loadOlder() {
        if (!chat || !chat.messages.length) return;
        var id = chatId;
        var first = chat.messages[0].id;
        line = "Régebbi üzenetek betöltése…";
        request("GET", "/channel/" + id + "?before=" + first, null, function(d) {
            if (chatId !== id) return;
            var oldCount = chat.messages.length;
            chat = d;
            line = stateLine();
            // Stay on the message that was on top before.
            messages.list.positionViewAtIndex(Math.max(0, d.messages.length - oldCount - 1), ListView.Beginning);
        });
    }

    function send() {
        var text = draft.trim();
        if (text === "" || sending) return;
        sending = true;
        line = "Küldés…";
        request("POST", "/channel/" + chatId + "/send", { text: text }, function() {
            sending = false;
            draft = "";
            writing = false;
            loadChannel(false);
            messages.toEnd();
        }, function(msg) {
            sending = false;
            fail(msg);
        });
    }

    function startLogin() {
        request("POST", "/login/start", {}, function(d) { status = d; });
    }

    function back() {
        if (page === "channel" && guild && chat && !chat.dm) { page = "guild"; loadGuild(); }
        else { page = "home"; loadHome(); }
        writing = false;
        line = stateLine();
    }

    function shortTime(ts) {
        if (!ts) return "";
        var d = new Date(ts * 1000), now = new Date();
        return d.toDateString() === now.toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDateTime(d, "MM.dd. HH:mm");
    }

    // While the app is open: the open channel every 4 s, the lists every 20 s, the
    // login every 2 s. Only a changed "rev" redraws, so an idle screen stays still.
    Timer {
        interval: root.page === "channel" ? 4000 : root.page === "login" ? 2000 : 20000
        repeat: true
        running: true
        onTriggered: {
            if (root.page === "channel") root.loadChannel(false);
            else if (root.page === "login") root.refreshStatus();
            else if (root.page === "home") root.refreshStatus();
            else if (root.page === "guild") root.loadGuild();
        }
    }

    Component.onCompleted: {
        var hit = Cache.load("discord/home");
        if (hit) {
            home = hit.value;
            savedAt = Cache.when(hit.saved);
        }
        line = "Kapcsolódás…";
        refreshStatus();
    }

    Header {
        id: header
        title: root.page === "login" ? "Discord"
             : root.page === "guild" && root.guild ? root.guild.name
             : root.page === "channel" && root.chat ? root.chat.title
             : "Discord"
        titleSize: root.page === "channel" || root.page === "guild" ? 60 : Theme.titleSize
        status: root.line

        PillButton { visible: root.page === "home"; label: "Frissítés"; onClicked: root.refreshStatus() }
        PillButton { visible: root.page === "home"; label: "Kilépés"; onClicked: root.confirmLogout = true }
        PillButton { visible: root.page === "guild" || root.page === "channel"; label: "Vissza"; onClicked: root.back() }
        PillButton { label: "Bezár"; onClicked: root.close() }
    }

    Item {
        id: body
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: parent.bottom }
        anchors { leftMargin: Theme.margin; rightMargin: Theme.margin; topMargin: 24; bottomMargin: 40 }

        // ---- Login ----
        Column {
            anchors.fill: parent
            visible: root.page === "login"
            spacing: Theme.gap

            Label {
                width: parent.width
                wrapMode: Text.Wrap
                text: {
                    var l = root.status.login || {};
                    if (l.stage === "scan") return "A telefonodon nyisd meg a Discord appot: Beállítások → Kód beolvasása (QR), és olvasd be ezt a kódot.";
                    if (l.stage === "confirm") return "Most a telefonon fogadd el a belépést" + (l.user ? " (" + l.user + ")" : "") + ".";
                    if (l.stage === "starting") return "QR-kód kérése a Discordtól…";
                    if (l.stage === "error") return "Nem sikerült: " + l.error;
                    return "Belépés a telefonos Discord appal, QR-kóddal. Jelszót nem kell beírni. A Discord a te otthoni netedet látja, mert a forgalom a tableten át megy.";
                }
            }
            Image {
                anchors.horizontalCenter: parent.horizontalCenter
                visible: (root.status.login || {}).stage === "scan"
                width: 720; height: 720
                cache: false
                source: visible ? root.apiUrl + "/login/qr.png?n=" + root.qrRev : ""
            }
            Row {
                spacing: 20
                PillButton {
                    visible: ["scan", "confirm", "starting"].indexOf((root.status.login || {}).stage) < 0
                    label: "Belépés QR-kóddal"
                    onClicked: root.startLogin()
                }
                PillButton {
                    visible: ["scan", "confirm", "starting"].indexOf((root.status.login || {}).stage) >= 0
                    label: "Mégse"
                    onClicked: root.request("POST", "/login/cancel", {}, function(d) { root.status = d; })
                }
            }
        }

        // ---- Home: DMs and servers ----
        Row {
            id: tabs
            visible: root.page === "home"
            spacing: 16
            PillButton { label: "Üzenetek" + root.count(root.home.dms); selected: root.tab === "dms"; onClicked: root.tab = "dms" }
            PillButton { label: "Szerverek" + root.count(root.home.guilds); selected: root.tab === "guilds"; onClicked: root.tab = "guilds" }
        }

        Pager {
            anchors { left: parent.left; right: parent.right; top: tabs.bottom; bottom: parent.bottom; topMargin: Theme.gap }
            visible: root.page === "home" && root.tab === "dms"
            items: root.home.dms || []
            perPage: 10
            rowHeight: 128
            delegate: Item {
                Card {
                    anchors { fill: parent; bottomMargin: 14 }
                    onClicked: root.openChannel(row.id, row.name)
                    Rectangle {
                        id: dot
                        anchors { left: parent.left; leftMargin: 28; verticalCenter: parent.verticalCenter }
                        width: row.unread ? 16 : 0; height: 16; radius: 8
                        color: Theme.ink
                    }
                    Label {
                        anchors { left: dot.right; leftMargin: row.unread ? 14 : 0; right: when.left; rightMargin: 20; verticalCenter: parent.verticalCenter }
                        text: row.name + (row.mentions > 0 ? "  (" + row.mentions + ")" : "")
                        font.pixelSize: 34
                        font.weight: row.unread ? Font.DemiBold : Font.Normal
                        elide: Text.ElideRight
                    }
                    Label {
                        id: when
                        anchors { right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter }
                        text: root.shortTime(row.last)
                        font.pixelSize: Theme.smallSize
                    }
                }
            }
        }

        Pager {
            anchors { left: parent.left; right: parent.right; top: tabs.bottom; bottom: parent.bottom; topMargin: Theme.gap }
            visible: root.page === "home" && root.tab === "guilds"
            items: root.home.guilds || []
            perPage: 10
            rowHeight: 128
            delegate: Item {
                Card {
                    anchors { fill: parent; bottomMargin: 14 }
                    onClicked: root.openGuild(row)
                    Rectangle {
                        id: gdot
                        anchors { left: parent.left; leftMargin: 28; verticalCenter: parent.verticalCenter }
                        width: row.unread ? 16 : 0; height: 16; radius: 8
                        color: Theme.ink
                    }
                    Label {
                        anchors { left: gdot.right; leftMargin: row.unread ? 14 : 0; right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter }
                        text: row.name + (row.mentions > 0 ? "  (" + row.mentions + " említés)" : "")
                        font.pixelSize: 34
                        font.weight: row.unread ? Font.DemiBold : Font.Normal
                        elide: Text.ElideRight
                    }
                }
            }
        }

        // ---- A server's channels ----
        Pager {
            anchors.fill: parent
            visible: root.page === "guild"
            items: root.guild ? root.guild.channels : []
            perPage: 11
            rowHeight: 120
            delegate: Item {
                Card {
                    anchors { fill: parent; bottomMargin: 14 }
                    onClicked: root.openChannel(row.id, "#" + row.name)
                    Label {
                        id: cname
                        anchors { left: parent.left; leftMargin: 28; right: cat.left; rightMargin: 20; verticalCenter: parent.verticalCenter }
                        text: "# " + row.name + (row.mentions > 0 ? "  (" + row.mentions + ")" : "")
                        font.pixelSize: 34
                        font.weight: row.unread ? Font.Bold : Font.Normal
                        elide: Text.ElideRight
                    }
                    Label {
                        id: cat
                        anchors { right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter }
                        width: Math.min(implicitWidth, 420)
                        text: row.category
                        font.pixelSize: Theme.smallSize
                        elide: Text.ElideRight
                    }
                }
            }
        }

        // ---- A channel ----
        Item {
            id: messages
            anchors { left: parent.left; right: parent.right; top: parent.top; bottom: chatTools.top; bottomMargin: 20 }
            visible: root.page === "channel"
            property alias list: list

            function atEnd() { return list.contentHeight <= list.height || list.contentY >= list.contentHeight - list.height - 40 }
            function toEnd() { Qt.callLater(function() { list.positionViewAtEnd(); }) }

            ListView {
                id: list
                anchors.fill: parent
                clip: true
                interactive: false   // no flicking on e-ink; the buttons below jump a page
                spacing: 22
                cacheBuffer: 0
                model: root.chat ? root.chat.messages : []
                header: Item {
                    width: list.width
                    height: root.chat && root.chat.hasMore ? 110 : 0
                    PillButton {
                        visible: root.chat && root.chat.hasMore
                        anchors.horizontalCenter: parent.horizontalCenter
                        label: "Régebbi üzenetek"
                        onClicked: root.loadOlder()
                    }
                }
                delegate: Item {
                    id: msg
                    width: list.width
                    height: col.height
                    readonly property var m: modelData
                    Column {
                        id: col
                        width: parent.width
                        spacing: 6

                        Row {
                            spacing: 16
                            visible: !msg.m.system
                            Label {
                                text: msg.m.me ? "Én" : msg.m.author
                                font.pixelSize: 30
                                font.weight: Font.Bold
                            }
                            Label {
                                text: root.shortTime(msg.m.time) + (msg.m.edited ? " · szerkesztve" : "")
                                font.pixelSize: Theme.smallSize
                            }
                        }
                        Label {
                            visible: !!msg.m.system
                            width: parent.width
                            wrapMode: Text.Wrap
                            text: "— " + (msg.m.system || "") + " · " + root.shortTime(msg.m.time)
                            font.pixelSize: Theme.smallSize
                            font.italic: true
                        }
                        // Reply: a thin bar and the quoted line.
                        Row {
                            visible: !!msg.m.reply
                            spacing: 14
                            Rectangle { width: Theme.line; height: replyText.height; color: Theme.ink }
                            Label {
                                id: replyText
                                width: list.width - 40
                                text: msg.m.reply ? "› " + msg.m.reply.author + ": " + msg.m.reply.text : ""
                                font.pixelSize: Theme.smallSize
                                elide: Text.ElideRight
                            }
                        }
                        Label {
                            visible: !msg.m.system && msg.m.text !== ""
                            width: parent.width
                            wrapMode: Text.Wrap
                            textFormat: Text.PlainText
                            text: msg.m.text
                            font.pixelSize: Theme.bodySize
                        }
                        Repeater {
                            model: msg.m.embeds || []
                            Rectangle {
                                width: Math.min(list.width, 1000)
                                height: embedCol.height + 28
                                radius: 14
                                border { width: Theme.line; color: Theme.ink }
                                Column {
                                    id: embedCol
                                    anchors { left: parent.left; right: parent.right; top: parent.top; margins: 14; leftMargin: 22 }
                                    spacing: 4
                                    Label { width: parent.width; visible: text !== ""; text: modelData.title; font.weight: Font.DemiBold; font.pixelSize: 28; wrapMode: Text.Wrap }
                                    Label { width: parent.width; visible: text !== ""; text: modelData.text; font.pixelSize: 26; wrapMode: Text.Wrap; textFormat: Text.PlainText }
                                }
                            }
                        }
                        // Pictures come grey and at most 1000 px from the server; the size
                        // is known up front, so the list doesn't jump when they arrive.
                        Repeater {
                            model: msg.m.images || []
                            Image {
                                readonly property real fit: modelData.w > 0 ? Math.min(1, Math.min(list.width, 1000) / modelData.w) : 1
                                width: modelData.w > 0 ? modelData.w * fit : 600
                                height: modelData.h > 0 ? modelData.h * fit : 400
                                fillMode: Image.PreserveAspectFit
                                asynchronous: true
                                source: root.apiUrl + "/img/" + modelData.key + ".jpg"
                                Rectangle {
                                    anchors.fill: parent
                                    visible: parent.status !== Image.Ready
                                    border { width: 2; color: Theme.ink }
                                    radius: 10
                                    Label {
                                        anchors.centerIn: parent
                                        text: parent.parent.status === Image.Error ? "[A kép nem tölthető be]" : "Kép betöltése…"
                                        font.pixelSize: Theme.smallSize
                                    }
                                }
                            }
                        }
                        Repeater {
                            model: msg.m.files || []
                            Label { text: "[Fájl: " + modelData + "]"; font.pixelSize: Theme.smallSize }
                        }
                    }
                }
            }
        }

        // Paging, writing, sending.
        Item {
            id: chatTools
            visible: root.page === "channel"
            anchors { left: parent.left; right: parent.right; bottom: keyboard.top; bottomMargin: root.writing ? 20 : 0 }
            height: root.writing ? composer.height : Theme.buttonHeight

            Row {
                visible: !root.writing
                spacing: 16
                PillButton {
                    label: "‹ Feljebb"
                    onClicked: list.contentY = Math.max(list.originY, list.contentY - list.height * 0.85)
                }
                PillButton {
                    label: "Lejjebb ›"
                    onClicked: list.contentY = Math.max(list.originY, Math.min(list.originY + list.contentHeight - list.height, list.contentY + list.height * 0.85))
                }
                PillButton { label: "Legújabb"; onClicked: list.positionViewAtEnd() }
            }
            PillButton {
                visible: !root.writing && root.chat && root.chat.canSend
                anchors.right: parent.right
                label: "Írás"
                onClicked: { root.writing = true; messages.toEnd(); }
            }

            Rectangle {
                id: composer
                visible: root.writing
                anchors { left: parent.left; right: parent.right }
                height: Math.max(Theme.buttonHeight + 24, draftText.height + 32)
                radius: Theme.radius
                border { width: Theme.line; color: Theme.ink }
                Label {
                    id: draftText
                    anchors { left: parent.left; right: sendRow.left; verticalCenter: parent.verticalCenter; leftMargin: 28; rightMargin: 20 }
                    // The end of a long draft is what is being typed, so that is what shows.
                    text: root.draft === "" ? "Üzenet…" : (root.draft.length > 220 ? "…" + root.draft.slice(-220) : root.draft) + "|"
                    wrapMode: Text.Wrap
                    maximumLineCount: 5
                    elide: Text.ElideRight
                    textFormat: Text.PlainText
                }
                Row {
                    id: sendRow
                    anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter }
                    spacing: 12
                    PillButton { label: "Mégse"; onClicked: root.writing = false }
                    PillButton { label: root.sending ? "Küldés…" : "Küldés"; selected: root.draft.trim() !== ""; onClicked: root.send() }
                }
            }
        }

        Keyboard {
            id: keyboard
            visible: root.page === "channel" && root.writing
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
            height: visible ? 520 : 0
            onTyped: function(text) { root.draft += text }
            onErased: root.draft = root.draft.slice(0, -1)
        }
    }

    // ---- Logout confirmation ----
    Rectangle {
        anchors.fill: parent
        visible: root.confirmLogout
        color: Theme.paper
        MouseArea { anchors.fill: parent }
        Column {
            anchors.centerIn: parent
            width: parent.width - 2 * Theme.margin - 80
            spacing: Theme.gap
            Label {
                width: parent.width
                wrapMode: Text.Wrap
                font.pixelSize: 38
                text: "Kijelentkezel a Discordból? A szerver eldobja a belépést (a Discordnál is), és törli a mentett képeket. Utána újra QR-kóddal kell belépni."
            }
            Row {
                spacing: 20
                PillButton {
                    label: "Kijelentkezés"
                    selected: true
                    onClicked: {
                        root.confirmLogout = false;
                        root.home = { dms: [], guilds: [], rev: -1 };
                        // Nothing of the account stays on the tablet.
                        Cache.prune("discord/", 0);
                        root.request("POST", "/logout", {}, function(d) { root.status = d; root.page = "login"; });
                    }
                }
                PillButton { label: "Mégse"; onClicked: root.confirmLogout = false }
            }
        }
    }
}
