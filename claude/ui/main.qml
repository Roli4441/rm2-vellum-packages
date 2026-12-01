import QtQuick 2.5
import net.asivery.AppLoad 1.0

// Claude on e-ink, in Tinta's look: Outfit, the ink stroke, rounded cards.
// Black on white, no animation, page jumps instead of scrolling.
Rectangle {
    id: root
    anchors.fill: parent
    color: "white"

    signal close
    // Closing the app only unloads this page; the backend keeps running and
    // greets the next frontend (AppLoad reuses a running backend). Calling
    // endpoint.terminate() here crashed xochitl now and then: AppLoad's socket
    // thread then tears the app down a second time, off the GUI thread, racing
    // the main thread over the same socket map and QML objects (SIGSEGV or
    // "double free or corruption", and systemd restarts the whole UI).
    function unloading() {}

    readonly property int msgHello: 1
    readonly property int msgOpen: 2
    readonly property int msgSend: 3
    readonly property int msgDraft: 4
    readonly property int msgLibrary: 5
    readonly property int msgSaveReply: 6
    readonly property int msgSaveFile: 7
    readonly property int msgRestartUI: 8
    readonly property int msgCodeList: 9
    readonly property int msgCodeOpen: 10
    readonly property int msgCodeSend: 11
    readonly property int msgCodeNew: 12
    readonly property int msgState: 100
    readonly property int msgConversation: 101
    readonly property int msgLibraryList: 102
    readonly property int msgNotice: 103
    readonly property int msgDraftState: 104
    readonly property int msgPart: 105
    readonly property int msgOptions: 106
    readonly property int msgCodeState: 107

    // list, conversation, compose, library
    property string screen: "list"
    // chat: claude.ai conversations; code: Claude Code sessions
    property string mode: "chat"
    property var codeState: ({ status: "", conversations: [], environments: [], repos: [], environment: "", repo: "", model: "" })
    // The choice for the next new session, starting from the last one used.
    property string codeEnv: ""
    property string codeRepo: ""
    property string codeModel: ""
    readonly property var modelOptions: options.models.map(m => ({ id: m.id, name: m.name.replace(/^Claude /, "") }))
    // What the compose screen offers for a new conversation or session.
    readonly property var pickers: mode === "code"
        ? [{ title: "Hol", value: codeEnv, options: codeState.environments || [] },
           { title: "Repó", value: codeRepo, options: [{ id: "", name: "Nincs" }].concat(codeState.repos || []) },
           { title: "Modell", value: codeModel, options: [{ id: "", name: "Alapért." }].concat(modelOptions) }]
        : [{ title: "Modell", value: newModel, options: [{ id: "", name: "Alapértelmezett" }].concat(modelOptions) },
           { title: "Projekt", value: newProject, options: [{ id: "", name: "Nincs" }].concat(options.projects.map(p => ({ id: p.uuid, name: p.name }))) }]
    function pick(index, value) {
        if (mode === "code") {
            if (index === 0) codeEnv = value
            else if (index === 1) codeRepo = value
            else codeModel = value
        } else if (index === 0) newModel = value
        else newProject = value
    }
    readonly property var shownState: mode === "code" ? codeState : listState
    readonly property bool isCode: root.conversation !== null && root.conversation.code === true
    property var listState: ({ status: "syncing", conversations: [] })
    property var conversation: null
    property string openId: "" // the conversation on screen, "" for a new one
    property var libraryDocs: []
    property var notice: null // { text, error, restart }
    property bool confirmRestart: false
    property var draft: ({ conversation: "", text: "", strokes: [], pdfs: [] })
    property string partial: "" // a long message arrives in pieces
    // Models, projects and usage from claude.ai; newModel/newProject is the
    // choice for the next new conversation, starting from the last one used.
    property var options: ({ models: [], projects: [], model: "", project: "", usage: "" })
    property string newModel: ""
    property string newProject: ""

    function send(type, payload) {
        endpoint.sendMessage(type, payload === undefined ? "" : JSON.stringify(payload))
    }
    function openConversation(id) {
        root.openId = id
        root.conversation = null
        root.notice = null
        root.screen = "conversation"
        root.send(root.mode === "code" ? root.msgCodeOpen : root.msgOpen, { uuid: id })
    }
    function compose() {
        // A draft for another conversation is kept until it's sent or cleared.
        if (root.draft.conversation !== root.openId)
            root.draft = { conversation: root.openId, text: "", strokes: [], pdfs: [] }
        root.notice = null
        root.screen = "compose"
    }
    function saveDraft() {
        root.send(root.msgDraft, root.draft)
    }

    // AppLoad greets the backend while this file is still loading, so its first
    // answer can arrive before onMessageReceived is connected and get lost.
    Component.onCompleted: root.send(root.msgHello)

    FontLoader { source: "fonts/Outfit-Regular.ttf" }
    FontLoader { source: "fonts/Outfit-SemiBold.ttf" }
    FontLoader { source: "fonts/Outfit-Bold.ttf" }

    AppLoad {
        id: endpoint
        applicationID: "hu.roli.claude"
        onMessageReceived: (type, contents) => {
            if (type === root.msgPart) {
                root.partial += contents
                return
            }
            const data = JSON.parse(root.partial + contents)
            root.partial = ""
            switch (type) {
            case root.msgState:
                root.listState = data
                break
            case root.msgConversation:
                // A new conversation whose first message didn't go: back to the draft.
                if (data.deleted) {
                    if (data.uuid === root.openId || root.openId === "") {
                        root.openId = ""
                        root.conversation = null
                        root.draft.conversation = ""
                        root.screen = "compose"
                    }
                    break
                }
                // A send from the new-conversation screen learns its id here.
                if (root.openId === "" && root.screen === "conversation") {
                    root.openId = data.uuid
                    if (root.draft.conversation === "")
                        root.draft.conversation = data.uuid
                }
                if (data.uuid === root.openId)
                    root.conversation = data
                break
            case root.msgCodeState:
                root.codeState = data
                if (root.screen !== "compose") {
                    const envs = data.environments || []
                    root.codeEnv = data.environment || (envs.length ? envs[0].id : "")
                    root.codeRepo = data.repo || ""
                    root.codeModel = data.model || ""
                }
                break
            case root.msgOptions:
                root.options = data
                // Don't undo a choice being made on the compose screen.
                if (root.screen !== "compose") {
                    root.newModel = data.model
                    root.newProject = data.project
                }
                break
            case root.msgLibraryList:
                root.libraryDocs = data.docs
                break
            case root.msgNotice:
                root.notice = data
                root.confirmRestart = false
                break
            case root.msgDraftState:
                root.draft = {
                    conversation: data.conversation || "",
                    text: data.text || "",
                    strokes: data.strokes || [],
                    pdfs: data.pdfs || []
                }
                break
            }
        }
    }

    Item {
        id: header
        anchors { left: parent.left; right: parent.right; top: parent.top; margins: 56 }
        height: 190

        Label {
            id: title
            anchors { left: parent.left; right: actions.left; rightMargin: 24 }
            height: 96
            verticalAlignment: Text.AlignVCenter
            elide: Text.ElideRight
            text: root.screen === "list" ? (root.mode === "code" ? "Claude Code" : "Claude")
                : root.screen === "compose" ? (root.openId !== "" ? "Válasz" : root.mode === "code" ? "Új munkamenet" : "Új beszélgetés")
                : root.screen === "library" ? "PDF csatolása"
                : root.conversation ? root.conversation.name : "Beszélgetés"
            font.pixelSize: root.screen === "conversation" ? 56 : 76
            font.weight: Font.Bold
        }
        Row {
            id: actions
            anchors { right: parent.right; top: parent.top }
            spacing: 16
            PillButton {
                width: 180; height: 88
                visible: root.screen === "list"
                label: root.mode === "code" ? "Chat" : "Code"
                onClicked: {
                    root.mode = root.mode === "code" ? "chat" : "code"
                    if (root.mode === "code" && root.codeState.status === "")
                        root.send(root.msgCodeList)
                }
            }
            PillButton {
                width: 240; height: 88
                visible: root.screen === "list"
                label: root.shownState.status === "syncing" ? "Frissítés..." : "Frissítés"
                onClicked: if (root.shownState.status !== "syncing")
                    root.send(root.mode === "code" ? root.msgCodeList : root.msgHello)
            }
            PillButton {
                width: 200; height: 88
                visible: root.screen !== "list"
                label: "Vissza"
                onClicked: {
                    root.notice = null
                    if (root.screen === "library")
                        root.screen = "compose"
                    else if (root.screen === "compose" && root.openId !== "")
                        root.screen = "conversation"
                    else
                        root.screen = "list"
                }
            }
        }
        InkStroke {
            id: stroke
            anchors { left: parent.left; top: title.bottom; topMargin: 16 }
            width: parent.width * 0.58
        }
        Label {
            anchors { left: parent.left; right: parent.right; top: stroke.bottom; topMargin: 14 }
            elide: Text.ElideRight
            text: root.screen === "list"
                ? (root.shownState.error ? root.shownState.error
                    : [root.shownState.updatedAt ? "Frissítve: " + root.shownState.updatedAt : "", root.options.usage]
                        .filter(s => s).join(" · "))
                : root.screen === "conversation" && root.isCode ? root.conversation.model
                : root.screen === "conversation" && root.conversation && root.conversation.streaming ? "Claude ír..."
                : root.screen === "conversation" && root.conversation ? root.conversation.model || ""
                : ""
            font.pixelSize: 30
        }
    }

    Rectangle {
        id: noticeBar
        anchors { left: parent.left; right: parent.right; top: header.bottom; leftMargin: 56; rightMargin: 56; topMargin: 20 }
        height: visible ? 110 : 0
        visible: root.notice !== null
        radius: 28
        color: root.notice && root.notice.error ? "black" : "white"
        border { width: 3; color: "black" }

        Label {
            anchors { left: parent.left; leftMargin: 32; right: noticeButtons.left; rightMargin: 16; verticalCenter: parent.verticalCenter }
            text: root.confirmRestart ? "Újraindítja a felületet, az app bezárul." : root.notice ? root.notice.text : ""
            color: root.notice && root.notice.error ? "white" : "black"
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideRight
            font.pixelSize: 30
        }
        Row {
            id: noticeButtons
            anchors { right: parent.right; rightMargin: 16; verticalCenter: parent.verticalCenter }
            spacing: 12
            PillButton {
                width: 300; height: 78
                fontSize: 30
                visible: root.notice !== null && root.notice.restart === true
                label: root.confirmRestart ? "Igen, indítsd újra" : "Megjelenítés most"
                onClicked: {
                    if (root.confirmRestart)
                        root.send(root.msgRestartUI)
                    root.confirmRestart = !root.confirmRestart
                }
            }
            PillButton {
                width: 78; height: 78
                fontSize: 36
                selected: root.notice !== null && root.notice.error === true
                label: "×"
                onClicked: {
                    root.notice = null
                    root.confirmRestart = false
                }
            }
        }
    }

    Item {
        id: content
        anchors { left: parent.left; right: parent.right; top: noticeBar.bottom; bottom: parent.bottom }
        anchors { leftMargin: 56; rightMargin: 56; topMargin: 32; bottomMargin: 40 }

        ListPage {
            anchors.fill: parent
            visible: root.screen === "list"
            listState: root.shownState
            createLabel: root.mode === "code" ? "Új munkamenet" : "Új beszélgetés"
            onOpen: id => root.openConversation(id)
            onCreate: {
                root.openId = ""
                root.conversation = null
                root.compose()
            }
        }
        ConversationPage {
            anchors.fill: parent
            visible: root.screen === "conversation"
            conversation: root.conversation
            canSend: root.listState.status !== "no_key"
            onReply: root.compose()
            onSaveReply: id => root.send(root.msgSaveReply, { conversation: root.openId, message: id })
            onSaveFile: path => root.send(root.msgSaveFile, { conversation: root.openId, path: path })
        }
        ComposePage {
            id: composer
            anchors.fill: parent
            visible: root.screen === "compose"
            active: root.screen === "compose"
            draft: root.draft
            isNew: root.openId === ""
            canAttach: !root.isCode && !(root.mode === "code" && root.openId === "")
            pickers: root.pickers
            onPick: (index, value) => root.pick(index, value)
            onChanged: d => {
                root.draft = d
                draftTimer.restart()
            }
            onAttach: {
                root.libraryDocs = []
                root.send(root.msgLibrary)
                root.screen = "library"
            }
            onSubmit: (text, image) => {
                draftTimer.stop()
                if (root.isCode) {
                    root.send(root.msgCodeSend, { conversation: root.openId, text: text, image: image })
                    root.screen = "conversation"
                    return
                }
                if (root.mode === "code" && root.openId === "") {
                    root.send(root.msgCodeNew, { environment: root.codeEnv, repo: root.codeRepo, model: root.codeModel, text: text, image: image })
                    root.conversation = null
                    root.screen = "conversation"
                    return
                }
                root.send(root.msgSend, {
                    conversation: root.openId,
                    text: text,
                    image: image,
                    pdfs: root.draft.pdfs.map(p => p.id),
                    model: root.openId === "" ? root.newModel : "",
                    project: root.openId === "" ? root.newProject : ""
                })
                if (root.openId === "")
                    root.conversation = null
                root.screen = "conversation"
            }
        }
        LibraryPage {
            anchors.fill: parent
            visible: root.screen === "library"
            docs: root.libraryDocs
            picked: root.draft.pdfs
            onToggle: doc => {
                const rest = root.draft.pdfs.filter(p => p.id !== doc.id)
                const pdfs = rest.length === root.draft.pdfs.length ? rest.concat([doc]) : rest
                root.draft = { conversation: root.draft.conversation, text: root.draft.text, strokes: root.draft.strokes, pdfs: pdfs }
                draftTimer.restart()
            }
            onDone: root.screen = "compose"
        }
    }

    // Writing is saved a moment after it stops, so nothing is lost on close.
    Timer {
        id: draftTimer
        interval: 1500
        onTriggered: root.saveDraft()
    }
}
