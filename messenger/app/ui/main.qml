import QtQuick 2.15
import "Theme.js" as Theme
import "Cache.js" as Cache

// AppLoad frontend for rm-messenger on the VM. API_URL is filled in by build.py.
// Login, chat list and chat view all live here; the on-screen keyboard is our own,
// because whether the tablet's keyboard reaches an AppLoad app is not known.
AppWindow {
    id: root

    readonly property string apiUrl: "@API_URL@"

    // "loading", "login", "list", "chat", "pin"
    property string page: "loading"
    property var acct: ({})
    property var threads: []
    property var chat: null
    // The chat the user asked for last; an answer for any other one is dropped.
    property string wantedChat: ""
    property string status: ""
    property bool busy: false
    // In a chat: the keyboard and the draft are up.
    property bool writing: false
    property bool confirmLogout: false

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

    readonly property int unreadCount: {
        var n = 0;
        for (var i = 0; i < threads.length; i++) if (threads[i].unread) n++;
        return n;
    }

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
        // A new captcha only with a new step: while a step runs, the poll must not reload the picture.
        if (!st.busy && (!acct.step || !st.step || acct.step.step_id !== st.step.step_id)) captchaStamp = Date.now();
        acct = st;
        if (st.state === "logged_out" || st.state === "login") {
            if (page !== "login") { loginValues = ({}); activeField = ""; }
            page = "login";
            writing = false;
            wantedChat = "";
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
            // Same list: keep the model, so the page doesn't redraw every half minute.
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
        if (first) { messageModel.clear(); draft = ""; writing = false; }
        if (first || chat.name !== d.name || chat.encrypted !== d.encrypted)
            chat = { id: d.id, name: d.name, encrypted: d.encrypted };
        page = "chat";
        var atEnd = first || chatList.atYEnd;
        var lastBefore = messageModel.count ? messageModel.get(messageModel.count - 1).id : "";
        syncMessages(d.messages || []);
        var lastAfter = messageModel.count ? messageModel.get(messageModel.count - 1).id : "";
        // Follow new messages only when already at the bottom; never jump while reading older ones.
        if (first || (atEnd && lastAfter !== lastBefore)) toEnd();
    }

    function toEnd() { Qt.callLater(chatList.positionViewAtEnd); }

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
        wantedChat = id;
        var hit = Cache.load(cacheKey + "thread/" + id);
        if (hit && (!chat || chat.id !== id)) showChat(hit.value);
        request("GET", "/thread/" + id, null, function(d) {
            // The server can take long; by now the user may be back on the list or in another chat.
            if (root.wantedChat !== id) return;
            showChat(d);
            status = "";
            Cache.save(cacheKey + "thread/" + id, d);
            Cache.prune(cacheKey + "thread/", 30);
        }, quiet, function(msg) {
            if (root.wantedChat !== id) return;
            status = hit ? offline(msg, hit.saved) : msg;
        });
    }

    function leaveChat() {
        wantedChat = "";
        page = "list";
        chat = null;
        writing = false;
        refreshThreads();
    }

    function send() {
        var text = draft.trim();
        if (!chat || text === "" || busy) return;
        status = "Küldés…";
        var id = chat.id;
        request("POST", "/thread/" + id + "/send", { text: text }, function() {
            if (!root.chat || root.chat.id !== id) return;
            // Only what was sent goes; anything typed meanwhile stays.
            if (draft.trim() === text) { draft = ""; writing = false; }
            openChat(id);
            toEnd();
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

    Header {
        id: header
        title: root.page === "chat" && root.chat ? root.chat.name
             : "Messenger" + (root.page === "list" && root.unreadCount > 0 ? " (" + root.unreadCount + ")" : "")
        titleSize: root.page === "chat" ? 60 : Theme.titleSize
        status: root.busy && root.status === "" ? "Betöltés…" : root.status

        PillButton {
            visible: root.page === "list" || root.page === "loading"
            label: "Frissítés"
            onClicked: root.page === "list" ? root.refreshThreads() : root.loadState()
        }
        PillButton { visible: root.page === "list"; label: "Kilépés"; onClicked: root.confirmLogout = true }
        PillButton {
            visible: root.page === "chat" || root.page === "pin"
            label: "Vissza"
            onClicked: {
                if (root.page === "pin") { root.page = "list"; root.pinValue = ""; }
                else root.leaveChat();
            }
        }
        PillButton { label: "Bezár"; onClicked: root.close() }
    }

    Item {
        id: body
        anchors { left: parent.left; right: parent.right; top: header.bottom; bottom: parent.bottom }
        anchors { leftMargin: Theme.margin; rightMargin: Theme.margin; topMargin: 24; bottomMargin: 40 }

        Label {
            anchors.centerIn: parent
            visible: root.page === "loading"
            text: root.busy ? "Betöltés…" : "Nincs mentett adat. Wifin nyomd meg a Frissítést."
            font.pixelSize: 36
        }

        // ---- Login ----
        PageView {
            id: loginPage
            visible: root.page === "login"
            anchors { left: parent.left; right: parent.right; top: parent.top; bottom: keyboard.top; bottomMargin: keyboard.visible ? 20 : 0 }

            Label {
                width: parent.width
                visible: !root.acct.step && !root.acct.busy
                text: "Jelentkezz be a Facebook-fiókoddal. A jelszót a szerver egyszer használja a belépéshez, nem tárolja."
                wrapMode: Text.Wrap
            }
            PillButton {
                visible: !root.acct.step && !root.acct.busy
                label: "Bejelentkezés"
                selected: true
                onClicked: { root.status = "Kapcsolódás…"; root.request("POST", "/login/start", {}, root.applyState); }
            }

            Label {
                width: parent.width
                visible: !!(root.acct.step && root.acct.step.instructions)
                text: root.acct.step ? (root.acct.step.instructions || "") : ""
                wrapMode: Text.Wrap
            }
            Label {
                width: parent.width
                visible: !!(root.acct.step && root.acct.step.display_and_wait && root.acct.step.display_and_wait.data)
                text: root.acct.step && root.acct.step.display_and_wait ? (root.acct.step.display_and_wait.data || "") : ""
                font.pixelSize: Theme.headingSize; font.weight: Font.Bold; wrapMode: Text.Wrap
            }

            // A captcha step: the server keeps the image, the tablet loads it from there.
            Image {
                visible: !!root.acct.captcha && !root.acct.busy
                source: visible ? root.apiUrl + "/login/captcha?t=" + root.captchaStamp : ""
                width: Math.min(loginPage.width, sourceSize.width * 3)
                height: visible && sourceSize.width > 0 ? width * sourceSize.height / sourceSize.width : 0
                fillMode: Image.PreserveAspectFit
                cache: false
            }

            Repeater {
                model: root.currentFields()
                Column {
                    id: fieldCol
                    width: loginPage.width
                    spacing: 8
                    property var field: modelData
                    Label { text: fieldCol.field.name || fieldCol.field.id; font.pixelSize: 30; font.weight: Font.Bold }
                    Label {
                        width: parent.width
                        visible: !!fieldCol.field.description
                        text: fieldCol.field.description || ""
                        font.pixelSize: Theme.smallSize; wrapMode: Text.Wrap
                    }
                    // A select field is a set of buttons, anything else is a box the keyboard types into.
                    Flow {
                        width: parent.width
                        spacing: 16
                        visible: !!(fieldCol.field.options && fieldCol.field.options.length)
                        Repeater {
                            model: fieldCol.field.options || []
                            PillButton {
                                label: modelData
                                selected: (root.loginValues[fieldCol.field.id] || "") === modelData
                                onClicked: { var v = Object.assign({}, root.loginValues); v[fieldCol.field.id] = modelData; root.loginValues = v; }
                            }
                        }
                    }
                    Rectangle {
                        visible: !(fieldCol.field.options && fieldCol.field.options.length)
                        width: parent.width; height: Theme.buttonHeight
                        radius: Theme.radius
                        // The field being typed into has the thick frame.
                        border { width: root.activeField === fieldCol.field.id ? Theme.line * 2 : Theme.line; color: Theme.ink }
                        Label {
                            anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter; margins: 28 }
                            property string value: root.loginValues[fieldCol.field.id] || ""
                            // The end of a long value is what is being typed.
                            text: (fieldCol.field.type === "password" ? "•".repeat(value.length) : value.slice(-60))
                                + (root.activeField === fieldCol.field.id ? "|" : "")
                            font.pixelSize: 34; elide: Text.ElideRight
                        }
                        MouseArea { anchors.fill: parent; onClicked: root.activeField = fieldCol.field.id }
                    }
                }
            }

            Row {
                spacing: 20
                visible: !!root.acct.step || !!root.acct.busy
                PillButton { visible: !root.acct.busy; label: "Tovább"; selected: true; onClicked: root.submitLogin() }
                PillButton {
                    label: "Mégse"
                    onClicked: root.request("POST", "/login/cancel", {}, function(st) { root.loginValues = ({}); root.applyState(st); })
                }
            }
        }

        // ---- Messenger PIN for the encrypted history backup ----
        Column {
            visible: root.page === "pin"
            anchors { left: parent.left; right: parent.right; top: parent.top }
            spacing: Theme.gap
            Label {
                width: parent.width
                text: "Add meg a Messenger PIN-kódodat (6 számjegy, ezzel mentetted a titkosított chateket). A szerver csak egyszer használja, utána nem kéri."
                wrapMode: Text.Wrap
            }
            Rectangle {
                width: 460; height: 110
                radius: Theme.radius
                border { width: Theme.line * 2; color: Theme.ink }
                Row {
                    anchors.centerIn: parent
                    spacing: 22
                    // Dots drawn as shapes: Outfit has no ● ○ glyphs.
                    Repeater {
                        model: 6
                        Rectangle {
                            width: 34; height: 34; radius: 17
                            color: index < root.pinValue.length ? Theme.ink : Theme.paper
                            border { width: Theme.line; color: Theme.ink }
                        }
                    }
                }
            }
            Row {
                spacing: 20
                PillButton { label: "Feloldás"; selected: root.pinValue.length === 6; onClicked: root.submitPin() }
                PillButton { label: "Mégse"; onClicked: { root.page = "list"; root.pinValue = ""; } }
            }
        }

        // ---- Chat list ----
        Column {
            id: pinBanner
            visible: root.page === "list" && root.historyPin && !root.historyPinLater
            width: parent.width
            height: visible ? implicitHeight + Theme.gap : 0
            spacing: 16
            Label {
                width: parent.width
                text: "A titkosított chatek régi üzenetei a Messenger PIN-kódoddal (6 számjegy) tölthetők be."
                font.pixelSize: 28; wrapMode: Text.Wrap
            }
            Row {
                spacing: 20
                PillButton { label: "PIN megadása"; onClicked: { root.pinValue = ""; root.page = "pin"; } }
                PillButton { label: "Most nem"; onClicked: root.historyPinLater = true }
            }
        }
        Pager {
            anchors { left: parent.left; right: parent.right; top: pinBanner.bottom; bottom: parent.bottom }
            visible: root.page === "list"
            items: root.threads
            perPage: pinBanner.visible ? 8 : 9
            rowHeight: 156
            delegate: Item {
                Card {
                    anchors { fill: parent; bottomMargin: 14 }
                    onClicked: root.openChat(row.id)
                    // Unread: a dot before the name. Drawn, because Outfit has no ● glyph.
                    Rectangle {
                        id: dot
                        anchors { left: parent.left; leftMargin: 28; verticalCenter: tname.verticalCenter }
                        width: row.unread ? 16 : 0; height: 16; radius: 8
                        color: Theme.ink
                    }
                    Label {
                        id: tname
                        anchors { left: dot.right; leftMargin: row.unread ? 14 : 0; right: when.left; rightMargin: 20; top: parent.top; topMargin: 18 }
                        text: row.name
                        font.pixelSize: 36
                        font.weight: row.unread ? Font.Bold : Font.Normal
                        elide: Text.ElideRight
                    }
                    Label {
                        id: when
                        anchors { right: parent.right; rightMargin: 28; verticalCenter: tname.verticalCenter }
                        text: root.shortDate(row.ts)
                        font.pixelSize: Theme.smallSize
                    }
                    Label {
                        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 28; bottomMargin: 18 }
                        text: row.snippet || ""
                        font.pixelSize: 28
                        font.weight: row.unread ? Font.DemiBold : Font.Normal
                        elide: Text.ElideRight; maximumLineCount: 1
                    }
                }
            }
        }
        Label {
            anchors.centerIn: parent
            visible: root.page === "list" && root.threads.length === 0 && !root.busy
            text: "Még nincs beszélgetés."
            font.pixelSize: 36
        }

        // ---- Chat ----
        ListView {
            id: chatList
            visible: root.page === "chat"
            anchors { left: parent.left; right: parent.right; top: parent.top; bottom: chatTools.top; bottomMargin: 20 }
            clip: true
            interactive: false   // no flicking on e-ink; the buttons below jump a page
            spacing: 18
            // A ListModel updated in place: a refresh only adds new messages, so the bubbles,
            // their loaded pictures and the position stay as they are.
            model: ListModel { id: messageModel }
            header: Label {
                width: chatList.width
                visible: !!(root.chat && root.chat.encrypted) && root.historyPin
                height: visible ? contentHeight + 20 : 0
                text: "Titkosított chat: csak azok az üzenetek látszanak, amik a bejelentkezés óta érkeztek."
                font.pixelSize: Theme.smallSize; wrapMode: Text.Wrap
            }
            delegate: Item {
                width: chatList.width
                height: bubble.height
                Rectangle {
                    id: bubble
                    // Mine on the right with a thick frame, theirs on the left with a thin one.
                    anchors { right: model.me ? parent.right : undefined; left: model.me ? undefined : parent.left }
                    width: model.images > 0 ? chatList.width * 0.8 : Math.min(chatList.width * 0.8, Math.max(msgText.implicitWidth, meta.implicitWidth) + 48)
                    height: meta.height + pictures.height + msgText.height + 38
                    radius: Theme.radius
                    border { width: model.me ? Theme.line * 2 : Theme.line; color: Theme.ink }
                    Label {
                        id: meta
                        anchors { left: parent.left; top: parent.top; margins: 14; leftMargin: 24 }
                        text: (model.me ? "Én" : model.from) + " · " + root.shortDate(model.ts)
                        font.pixelSize: 24
                        font.weight: Font.DemiBold
                    }
                    // Pictures come shrunk and grey from the server, one request each.
                    Column {
                        id: pictures
                        // Inside the Repeater, model and index are the picture's, not the message's.
                        property string msgId: model.id
                        property int imageCount: model.images || 0
                        anchors { left: parent.left; right: parent.right; top: meta.bottom; topMargin: model.images > 0 ? 10 : 0; leftMargin: 24; rightMargin: 24 }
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
                                Label {
                                    anchors.centerIn: parent
                                    visible: parent.status !== Image.Ready
                                    text: parent.status === Image.Error ? "[A kép nem tölthető be]" : "Kép betöltése…"
                                    font.pixelSize: Theme.smallSize
                                }
                            }
                        }
                    }
                    Label {
                        id: msgText
                        anchors { left: parent.left; right: parent.right; top: pictures.bottom; topMargin: 6; leftMargin: 24; rightMargin: 24 }
                        visible: text !== ""
                        height: visible ? implicitHeight : 0
                        text: model.text
                        wrapMode: Text.Wrap
                    }
                }
            }
        }

        // Paging, writing, sending.
        Item {
            id: chatTools
            visible: root.page === "chat"
            anchors { left: parent.left; right: parent.right; bottom: keyboard.top; bottomMargin: root.writing ? 20 : 0 }
            height: root.writing ? composer.height : Theme.buttonHeight

            Row {
                visible: !root.writing
                spacing: 16
                PillButton {
                    label: "‹ Feljebb"
                    enabled: !chatList.atYBeginning
                    onClicked: chatList.contentY = Math.max(chatList.originY, chatList.contentY - chatList.height * 0.85)
                }
                PillButton {
                    label: "Lejjebb ›"
                    enabled: !chatList.atYEnd
                    onClicked: chatList.contentY = Math.max(chatList.originY,
                        Math.min(chatList.originY + chatList.contentHeight - chatList.height, chatList.contentY + chatList.height * 0.85))
                }
                PillButton { label: "Legújabb"; enabled: !chatList.atYEnd; onClicked: chatList.positionViewAtEnd() }
            }
            PillButton {
                visible: !root.writing
                anchors.right: parent.right
                label: root.draft === "" ? "Írás" : "Írás folytatása"
                selected: true
                onClicked: { root.writing = true; root.toEnd(); }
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
                    text: root.draft === "" ? "Üzenet…" : (root.draft.length > 200 ? "…" + root.draft.slice(-200) : root.draft) + "|"
                    wrapMode: Text.Wrap
                    maximumLineCount: 5
                    elide: Text.ElideRight
                }
                Row {
                    id: sendRow
                    anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter }
                    spacing: 12
                    PillButton { label: "Mégse"; onClicked: root.writing = false }
                    PillButton { label: root.busy ? "Küldés…" : "Küldés"; selected: root.draft.trim() !== ""; onClicked: root.send() }
                }
            }
        }

        Keyboard {
            id: keyboard
            visible: (root.page === "chat" && root.writing) || root.page === "pin"
                || (root.page === "login" && root.currentFields().length > 0)
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
            height: visible ? 520 : 0
            onTyped: function(text) { root.typeChar(text) }
            onErased: root.eraseChar()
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
                text: "Kijelentkezel? A szerver törli a fiókhoz tartozó adatokat, üzeneteket és képeket, utána újra be kell lépni."
                font.pixelSize: 38; wrapMode: Text.Wrap
            }
            Row {
                spacing: 20
                PillButton {
                    label: "Kijelentkezés"
                    selected: true
                    onClicked: {
                        root.confirmLogout = false;
                        root.threads = [];
                        root.request("POST", "/logout", {}, root.applyState);
                    }
                }
                PillButton { label: "Mégse"; onClicked: root.confirmLogout = false }
            }
        }
    }
}
