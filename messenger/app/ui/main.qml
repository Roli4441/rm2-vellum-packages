import QtQuick 2.15
import QtCore
import "Cache.js" as Cache

// AppLoad frontend for rm-messenger on the VM. API_URL is filled in by build.py.
// Login, chat list and chat view all live here; the on-screen keyboard is our own,
// because whether the tablet's keyboard reaches an AppLoad app is not known.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    function unloading() {}

    readonly property string apiUrl: "@API_URL@"

    // "loading", "login", "list", "chat"
    property string page: "loading"
    property var acct: ({})
    property var threads: []
    property var chat: null
    property string status: ""
    property bool busy: false

    // Login form: values typed so far, keyed by field id, and the field the keyboard writes into.
    property var loginValues: ({})
    property string activeField: ""
    property string draft: ""
    // Changes with every login step, so a new captcha is not served from Image's cache.
    property real captchaStamp: 0
    // The account has an encrypted history backup that the 6-digit Messenger PIN unlocks.
    property bool historyPin: false
    property bool historyPinLater: false
    property string pinValue: ""

    // The last chat list and opened chats stay on the tablet, so the app shows them offline or while loading.
    readonly property string cacheKey: "rm-messenger/"

    // The file behind Cache.js, attached the same way design/ui/AppWindow.qml does it:
    // a binding, so it is there before Component.onCompleted reads from it.
    Settings {
        id: cacheFile
        location: StandardPaths.writableLocation(StandardPaths.GenericDataLocation) + "/rm2-apps/cache.ini"
    }
    readonly property bool cacheAttached: Cache.attach(cacheFile)
    Component.onDestruction: Cache.detach(cacheFile)
    Timer { interval: 5000; repeat: true; running: true; onTriggered: cacheFile.sync() }

    function offline(msg, saved) {
        return msg + " · mentett adat: " + Cache.when(saved);
    }

    function request(method, path, body, onDone, quiet, onFail) {
        if (apiUrl.indexOf("https://") !== 0) {
            status = "Hiba: hiányzik a szerver címe, a build.py-t a címmel kell futtatni";
            return;
        }
        var xhr = new XMLHttpRequest();
        var timer = Qt.createQmlObject('import QtQuick 2.15; Timer { interval: 60000 }', root);
        timer.triggered.connect(function() { xhr.abort(); });
        xhr.onreadystatechange = function() {
            if (xhr.readyState !== XMLHttpRequest.DONE) return;
            var aborted = !timer.running;
            timer.stop(); timer.destroy();
            if (!quiet) busy = false;
            var data = null;
            try { data = JSON.parse(xhr.responseText); } catch (e) {}
            if (xhr.status === 200 && data) { onDone(data); return; }
            var msg = aborted ? "Hiba: a szerver nem válaszolt időben"
                : xhr.status === 0 ? "Hiba: nem érhető el a szerver (nincs wifi, vagy HTTPS-hiba)"
                : data && data.error ? data.error : ("Hiba: HTTP " + xhr.status);
            if (onFail) onFail(msg); else root.status = msg;
        };
        xhr.open(method, apiUrl + path);
        if (body !== undefined && body !== null) xhr.setRequestHeader("Content-Type", "application/json");
        if (!quiet) busy = true;
        timer.start();
        xhr.send(body !== undefined && body !== null ? JSON.stringify(body) : null);
    }

    // Decide the page from the server's account state.
    function applyState(st) {
        acct = st;
        captchaStamp = Date.now();
        if (st.state === "logged_out" || st.state === "login") {
            if (page !== "login") { loginValues = ({}); activeField = ""; }
            page = "login";
            var fields = currentFields();
            if (fields.length && !hasField(activeField)) activeField = fields[0].id;
            status = st.busy ? "Várakozás a Facebookra… Ha a telefonod jóváhagyást kér, fogadd el ott." : (st.error || "");
            // Logged out: the saved chats belong to the old account.
            threads = [];
            Cache.prune(cacheKey, 0);
        } else if (page !== "chat") {
            page = "list";
            refreshThreads();
        }
    }

    function hasField(id) {
        var f = currentFields();
        for (var i = 0; i < f.length; i++) if (f[i].id === id) return true;
        return false;
    }

    function currentFields() {
        var s = acct.step;
        if (acct.busy) return [];
        return s && s.user_input && s.user_input.fields ? s.user_input.fields : [];
    }

    function loadState() {
        request("GET", "/state", null, applyState, false, function(msg) {
            var hit = Cache.load(cacheKey + "threads");
            status = hit ? offline(msg, hit.saved) : msg;
        });
    }

    function stateLine(st) {
        if (!st) return "";
        if (st.error) return st.error;
        if (st.state === "connecting") return "Csatlakozás a Messengerhez…";
        if (st.state === "ready" && !st.e2ee) return "A titkosított chatek még csatlakoznak…";
        return "";
    }

    function refreshThreads(quiet) {
        request("GET", "/threads", null, function(d) {
            var fresh = d.threads || [];
            // Same list: keep the model, so the list doesn't jump back to the top every half minute.
            if (JSON.stringify(fresh) !== JSON.stringify(threads)) threads = fresh;
            Cache.save(cacheKey + "threads", threads);
            historyPin = !!(d.status && d.status.history_pin);
            if (d.status && (d.status.state === "logged_out" || d.status.state === "login")) { applyState(d.status); return; }
            var line = stateLine(d.status);
            status = line !== "" ? line : (threads.length ? "Frissítve " + Qt.formatTime(new Date(), "HH:mm") : "Még nincs beszélgetés");
        }, quiet, function(msg) {
            var hit = Cache.load(cacheKey + "threads");
            status = hit ? offline(msg, hit.saved) : msg;
        });
    }

    function showChat(d) {
        var first = !chat || chat.id !== d.id;
        if (first) { messageModel.clear(); draft = ""; }
        if (first || chat.name !== d.name || chat.encrypted !== d.encrypted)
            chat = { id: d.id, name: d.name, encrypted: d.encrypted };
        page = "chat";
        var atEnd = first || chatList.atYEnd;
        var lastBefore = messageModel.count ? messageModel.get(messageModel.count - 1).id : "";
        syncMessages(d.messages || []);
        var lastAfter = messageModel.count ? messageModel.get(messageModel.count - 1).id : "";
        // Follow new messages only when already at the bottom; never jump while reading older ones.
        if (first || (atEnd && lastAfter !== lastBefore)) Qt.callLater(chatList.positionViewAtEnd);
    }

    // Merges the server's list (oldest first) into messageModel without rebuilding it.
    function syncMessages(list) {
        var pos = {};
        for (var i = 0; i < messageModel.count; i++) pos[messageModel.get(i).id] = i;
        for (var j = 0; j < list.length; j++) {
            var m = list[j];
            var row = { id: m.id, from: m.from || "", me: !!m.me, text: m.text || "", ts: m.ts, images: m.images || 0 };
            var at = pos[m.id];
            if (at !== undefined) {
                var cur = messageModel.get(at);
                if (cur.text !== row.text) messageModel.setProperty(at, "text", row.text);
                if (cur.images !== row.images) messageModel.setProperty(at, "images", row.images);
                continue;
            }
            var k = messageModel.count;
            while (k > 0 && messageModel.get(k - 1).ts > row.ts) k--;
            messageModel.insert(k, row);
            for (var id in pos) if (pos[id] >= k) pos[id]++;
            pos[m.id] = k;
        }
    }

    function openChat(id, quiet) {
        var hit = Cache.load(cacheKey + "thread/" + id);
        if (hit && (!chat || chat.id !== id)) showChat(hit.value);
        request("GET", "/thread/" + id, null, function(d) {
            showChat(d);
            status = "";
            Cache.save(cacheKey + "thread/" + id, d);
            Cache.prune(cacheKey + "thread/", 30);
        }, quiet, function(msg) {
            status = hit ? offline(msg, hit.saved) : msg;
        });
    }

    function send() {
        var text = draft.trim();
        if (!chat || text === "" || busy) return;
        status = "Küldés…";
        var id = chat.id;
        request("POST", "/thread/" + id + "/send", { text: text }, function() {
            draft = "";
            openChat(id);
        });
    }

    function submitLogin() {
        var input = {};
        var fields = currentFields();
        for (var i = 0; i < fields.length; i++) input[fields[i].id] = loginValues[fields[i].id] || "";
        status = "Bejelentkezés…";
        request("POST", "/login/submit", input, function(st) { loginValues = ({}); activeField = ""; applyState(st); });
    }

    function submitPin() {
        if (pinValue.length !== 6 || busy) return;
        status = "Régi üzenetek feloldása…";
        request("POST", "/history/pin", { pin: pinValue }, function() {
            pinValue = "";
            historyPin = false;
            page = "list";
            status = "Feloldva: a titkosított chatek régi üzenetei megnyitáskor betöltődnek";
        }, false, function(msg) {
            pinValue = "";
            status = msg;
        });
    }

    function typeChar(c) {
        if (page === "chat") { draft += c; return; }
        if (page === "pin") { if (/[0-9]/.test(c) && pinValue.length < 6) pinValue += c; return; }
        if (activeField === "") return;
        var v = Object.assign({}, loginValues);
        v[activeField] = (v[activeField] || "") + c;
        loginValues = v;
    }

    function eraseChar() {
        if (page === "chat") { draft = draft.slice(0, -1); return; }
        if (page === "pin") { pinValue = pinValue.slice(0, -1); return; }
        if (activeField === "") return;
        var v = Object.assign({}, loginValues);
        v[activeField] = (v[activeField] || "").slice(0, -1);
        loginValues = v;
    }

    function shortDate(ms) {
        if (!ms) return "";
        var d = new Date(ms), now = new Date();
        return d.toDateString() === now.toDateString() ? Qt.formatTime(d, "HH:mm") : Qt.formatDate(d, "MM.dd.");
    }

    Component.onCompleted: {
        var hit = Cache.load(cacheKey + "threads");
        if (hit) { threads = hit.value; page = "list"; }
        loadState();
    }

    // A login step runs on the server in the background (e.g. waiting for approval on the phone).
    Timer {
        interval: 3000
        repeat: true
        running: root.page === "login" && !!root.acct.busy
        onTriggered: root.request("GET", "/state", null, root.applyState, true)
    }

    // New messages arrive on the server all the time; look every half minute, but only on the list or a chat.
    Timer {
        interval: 30000
        repeat: true
        running: (root.page === "list" || root.page === "chat") && !root.busy
        onTriggered: {
            if (root.page === "list") root.refreshThreads(true);
            else if (root.chat) root.openChat(root.chat.id, true);
        }
    }

    // ---- Toolbar ----
    Rectangle {
        id: bar
        anchors { left: parent.left; right: parent.right; top: parent.top }
        height: 110
        color: "white"

        Button {
            anchors { left: parent.left; leftMargin: 30; verticalCenter: parent.verticalCenter }
            visible: root.page === "list" || root.page === "chat" || root.page === "pin"
            label: root.page === "list" ? "Frissítés" : "‹ Vissza"
            onClicked: {
                if (root.page === "pin") { root.page = "list"; root.pinValue = ""; }
                else if (root.page === "chat") { root.page = "list"; root.chat = null; root.refreshThreads(); }
                else root.refreshThreads();
            }
        }
        Text {
            anchors { centerIn: parent }
            width: parent.width - 520
            horizontalAlignment: Text.AlignHCenter
            text: root.page === "chat" && root.chat ? root.chat.name : "Messenger"
            font.pixelSize: 44; font.bold: true; elide: Text.ElideRight
        }
        Row {
            anchors { right: parent.right; rightMargin: 30; verticalCenter: parent.verticalCenter }
            spacing: 20
            Button {
                visible: root.page === "list"
                label: "Kilépés"
                onClicked: confirmLogout.visible = true
            }
            Button { label: "Bezár"; onClicked: root.close() }
        }
        Rectangle { anchors { left: parent.left; right: parent.right; bottom: parent.bottom } height: 3; color: "black" }
    }

    Text {
        id: statusLine
        anchors { left: parent.left; right: parent.right; bottom: keyboard.visible ? keyboard.top : parent.bottom; margins: 20 }
        text: root.busy && root.status === "" ? "Betöltés…" : root.status
        visible: text !== ""
        font.pixelSize: 26; color: "#444"; wrapMode: Text.Wrap
    }

    // ---- Login ----
    Flickable {
        id: loginPage
        visible: root.page === "login"
        anchors { left: parent.left; right: parent.right; top: bar.bottom; bottom: statusLine.visible ? statusLine.top : keyboard.top; margins: 40 }
        clip: true
        contentHeight: loginCol.height
        boundsBehavior: Flickable.StopAtBounds

        Column {
            id: loginCol
            width: loginPage.width
            spacing: 24

            Text {
                width: parent.width
                visible: !root.acct.step && !root.acct.busy
                text: "Jelentkezz be a Facebook-fiókoddal. A jelszót a szerver egyszer használja a belépéshez, nem tárolja."
                font.pixelSize: 30; wrapMode: Text.Wrap
            }
            Button {
                visible: !root.acct.step && !root.acct.busy
                label: "Bejelentkezés"
                onClicked: { root.status = "Kapcsolódás…"; root.request("POST", "/login/start", {}, root.applyState); }
            }

            Text {
                width: parent.width
                visible: !!(root.acct.step && root.acct.step.instructions)
                text: root.acct.step ? (root.acct.step.instructions || "") : ""
                font.pixelSize: 30; wrapMode: Text.Wrap
            }
            Text {
                width: parent.width
                visible: !!(root.acct.step && root.acct.step.display_and_wait && root.acct.step.display_and_wait.data)
                text: root.acct.step && root.acct.step.display_and_wait ? (root.acct.step.display_and_wait.data || "") : ""
                font.pixelSize: 44; font.bold: true; wrapMode: Text.Wrap
            }

            // A captcha step: the server keeps the image, the tablet loads it from there.
            Image {
                visible: !!root.acct.captcha
                source: root.acct.captcha ? root.apiUrl + "/login/captcha?t=" + root.captchaStamp : ""
                width: Math.min(loginCol.width, sourceSize.width * 3)
                height: sourceSize.width > 0 ? width * sourceSize.height / sourceSize.width : 0
                fillMode: Image.PreserveAspectFit
                cache: false
            }

            Repeater {
                model: root.currentFields()
                Column {
                    width: loginCol.width
                    spacing: 8
                    property var field: modelData
                    Text { text: field.name || field.id; font.pixelSize: 28; font.bold: true }
                    Text {
                        width: parent.width
                        visible: !!field.description
                        text: field.description || ""
                        font.pixelSize: 24; color: "#444"; wrapMode: Text.Wrap
                    }
                    // A select field is a set of buttons, anything else is a box the keyboard types into.
                    Flow {
                        width: parent.width
                        spacing: 16
                        visible: !!(field.options && field.options.length)
                        Repeater {
                            model: field.options || []
                            Button {
                                label: modelData
                                selected: (root.loginValues[field.id] || "") === modelData
                                onClicked: { var v = Object.assign({}, root.loginValues); v[field.id] = modelData; root.loginValues = v; }
                            }
                        }
                    }
                    Rectangle {
                        visible: !(field.options && field.options.length)
                        width: parent.width; height: 80
                        border { width: root.activeField === field.id ? 5 : 2; color: "black" } radius: 10
                        Text {
                            anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter; margins: 20 }
                            property string value: root.loginValues[field.id] || ""
                            text: field.type === "password" ? "•".repeat(value.length) : value
                            font.pixelSize: 34; elide: Text.ElideLeft
                        }
                        MouseArea { anchors.fill: parent; onClicked: root.activeField = field.id }
                    }
                }
            }

            Row {
                spacing: 20
                visible: !!root.acct.step || !!root.acct.busy
                Button { visible: !root.acct.busy; label: "Tovább"; onClicked: root.submitLogin() }
                Button {
                    label: "Mégse"
                    onClicked: root.request("POST", "/login/cancel", {}, function(st) { root.loginValues = ({}); root.applyState(st); })
                }
            }
        }
    }

    // ---- Messenger PIN for the encrypted history backup ----
    Column {
        visible: root.page === "pin"
        anchors { left: parent.left; right: parent.right; top: bar.bottom; margins: 40 }
        spacing: 24
        Text {
            width: parent.width
            text: "Add meg a Messenger PIN-kódodat (6 számjegy, ezzel mentetted a titkosított chateket). A szerver csak egyszer használja, utána nem kéri."
            font.pixelSize: 30; wrapMode: Text.Wrap
        }
        Rectangle {
            width: 420; height: 90
            border { width: 5; color: "black" } radius: 10
            Text {
                anchors.centerIn: parent
                text: "•".repeat(root.pinValue.length) + "○".repeat(6 - root.pinValue.length)
                font.pixelSize: 48; font.letterSpacing: 12
            }
        }
        Row {
            spacing: 20
            Button { label: "Feloldás"; onClicked: root.submitPin() }
            Button { label: "Mégse"; onClicked: { root.page = "list"; root.pinValue = ""; } }
        }
    }

    // ---- Chat list ----
    ListView {
        id: threadList
        visible: root.page === "list"
        anchors { left: parent.left; right: parent.right; top: bar.bottom; bottom: statusLine.visible ? statusLine.top : parent.bottom; margins: 20 }
        clip: true
        model: root.threads
        boundsBehavior: Flickable.StopAtBounds
        header: Column {
            width: threadList.width
            visible: root.historyPin && !root.historyPinLater
            height: visible ? implicitHeight + 30 : 0
            spacing: 16
            Text {
                width: parent.width
                text: "A titkosított chatek régi üzenetei a Messenger PIN-kódoddal (6 számjegy) tölthetők be."
                font.pixelSize: 28; wrapMode: Text.Wrap
            }
            Row {
                spacing: 20
                Button { label: "PIN megadása"; onClicked: { root.pinValue = ""; root.page = "pin"; } }
                Button { label: "Most nem"; onClicked: root.historyPinLater = true }
            }
        }
        delegate: Item {
            width: threadList.width
            height: 140
            MouseArea { anchors.fill: parent; onClicked: root.openChat(modelData.id) }
            Text {
                id: tname
                anchors { left: parent.left; right: when.left; top: parent.top; topMargin: 18; rightMargin: 20 }
                text: (modelData.unread ? "● " : "") + modelData.name
                font.pixelSize: 34; font.bold: modelData.unread; elide: Text.ElideRight
            }
            Text {
                id: when
                anchors { right: parent.right; top: tname.top }
                text: root.shortDate(modelData.ts)
                font.pixelSize: 28
            }
            Text {
                anchors { left: parent.left; right: parent.right; top: tname.bottom; topMargin: 10 }
                text: modelData.snippet
                font.pixelSize: 28; color: "#333"; elide: Text.ElideRight; maximumLineCount: 1
            }
            Rectangle { anchors { left: parent.left; right: parent.right; bottom: parent.bottom } height: 1; color: "#888" }
        }
    }

    // ---- Chat ----
    ListView {
        id: chatList
        visible: root.page === "chat"
        anchors { left: parent.left; right: parent.right; top: bar.bottom; bottom: composer.top; margins: 20 }
        clip: true
        spacing: 18
        // A ListModel updated in place: a refresh only adds new messages, so the bubbles,
        // their loaded pictures and the scroll position stay as they are.
        model: ListModel { id: messageModel }
        boundsBehavior: Flickable.StopAtBounds
        header: Text {
            width: chatList.width
            visible: !!(root.chat && root.chat.encrypted) && root.historyPin
            height: visible ? implicitHeight + 20 : 0
            text: "Titkosított chat: csak azok az üzenetek látszanak, amik a bejelentkezés óta érkeztek."
            font.pixelSize: 22; color: "#555"; wrapMode: Text.Wrap
        }
        delegate: Item {
            width: chatList.width
            height: bubble.height
            Rectangle {
                id: bubble
                anchors { right: model.me ? parent.right : undefined; left: model.me ? undefined : parent.left }
                width: model.images > 0 ? chatList.width * 0.8 : Math.min(chatList.width * 0.8, Math.max(body.implicitWidth, meta.implicitWidth) + 40)
                height: meta.height + pictures.height + body.height + 34
                radius: 18
                color: model.me ? "#e8e8e8" : "white"
                border { width: 2; color: "black" }
                Text {
                    id: meta
                    anchors { left: parent.left; top: parent.top; margins: 14; leftMargin: 20 }
                    text: (model.me ? "" : model.from + " · ") + root.shortDate(model.ts)
                    font.pixelSize: 22; color: "#555"
                }
                // Pictures come shrunk and grey from the server, one request each.
                Column {
                    id: pictures
                    // Inside the Repeater, model and index are the picture's, not the message's.
                    property string msgId: model.id
                    property int imageCount: model.images || 0
                    anchors { left: parent.left; right: parent.right; top: meta.bottom; topMargin: model.images > 0 ? 10 : 0; leftMargin: 20; rightMargin: 20 }
                    spacing: 10
                    Repeater {
                        model: pictures.imageCount
                        Image {
                            width: pictures.width
                            height: status === Image.Ready ? width * implicitHeight / Math.max(1, implicitWidth) : 120
                            fillMode: Image.PreserveAspectFit
                            asynchronous: true
                            sourceSize.width: width
                            source: root.chat ? root.apiUrl + "/media/" + root.chat.id + "/" + encodeURIComponent(pictures.msgId) + "/" + index : ""
                            Text {
                                anchors.centerIn: parent
                                visible: parent.status !== Image.Ready
                                text: parent.status === Image.Error ? "[A kép nem tölthető be]" : "Kép betöltése…"
                                font.pixelSize: 24; color: "#555"
                            }
                        }
                    }
                }
                Text {
                    id: body
                    anchors { left: parent.left; right: parent.right; top: pictures.bottom; topMargin: 6; leftMargin: 20; rightMargin: 20 }
                    visible: text !== ""
                    height: visible ? implicitHeight : 0
                    text: model.text
                    textFormat: Text.PlainText
                    font.pixelSize: 30; wrapMode: Text.Wrap
                }
            }
        }
    }

    Rectangle {
        id: composer
        visible: root.page === "chat"
        anchors { left: parent.left; right: parent.right; bottom: statusLine.visible ? statusLine.top : keyboard.top; margins: 20 }
        height: visible ? Math.max(90, draftText.height + 30) : 0
        border { width: 3; color: "black" } radius: 12
        Text {
            id: draftText
            anchors { left: parent.left; right: sendButton.left; verticalCenter: parent.verticalCenter; leftMargin: 20; rightMargin: 20 }
            text: root.draft === "" ? "Üzenet…" : root.draft
            color: root.draft === "" ? "#888" : "black"
            font.pixelSize: 32; wrapMode: Text.Wrap; maximumLineCount: 4; elide: Text.ElideLeft
        }
        Button {
            id: sendButton
            anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter }
            label: "Küldés"
            onClicked: root.send()
        }
    }

    Keyboard {
        id: keyboard
        visible: root.page === "chat" || root.page === "pin" || (root.page === "login" && root.currentFields().length > 0)
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 20 }
        height: visible ? 520 : 0
        onTyped: function(text) { root.typeChar(text) }
        onErased: root.eraseChar()
    }

    // ---- Logout confirmation ----
    Rectangle {
        id: confirmLogout
        visible: false
        anchors.fill: parent
        color: "white"
        MouseArea { anchors.fill: parent }
        Column {
            anchors.centerIn: parent
            width: parent.width - 160
            spacing: 30
            Text {
                width: parent.width
                text: "Kijelentkezel? A szerver törli a fiókhoz tartozó adatokat és üzeneteket, utána újra be kell lépni."
                font.pixelSize: 34; wrapMode: Text.Wrap
            }
            Row {
                spacing: 20
                Button {
                    label: "Kijelentkezés"
                    onClicked: {
                        confirmLogout.visible = false;
                        root.threads = [];
                        root.request("POST", "/logout", {}, root.applyState);
                    }
                }
                Button { label: "Mégse"; onClicked: confirmLogout.visible = false }
            }
        }
    }

    component Button: Rectangle {
        property alias label: caption.text
        property bool selected: false
        signal clicked
        width: caption.width + 50; height: 70
        color: selected ? "black" : "white"
        border { width: 3; color: "black" } radius: 10
        Text { id: caption; anchors.centerIn: parent; font.pixelSize: 30; color: parent.selected ? "white" : "black" }
        MouseArea { anchors.fill: parent; onClicked: parent.clicked() }
    }
}
