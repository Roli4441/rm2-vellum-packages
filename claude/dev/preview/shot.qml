import QtQuick
import QtQuick.Window

// One PNG per screen at the rM2's resolution.
Window {
    id: win
    width: 1404; height: 1872; visible: true
    Loader {
        id: app
        anchors.fill: parent
        source: "qrc:/ui/main.qml"
    }

    function load(name) {
        const xhr = new XMLHttpRequest()
        xhr.open("GET", Qt.resolvedUrl(name), false)
        xhr.send()
        return JSON.parse(xhr.responseText)
    }
    function find(item, pred) {
        if (pred(item)) return item
        for (let i = 0; i < item.children.length; i++) {
            const hit = find(item.children[i], pred)
            if (hit) return hit
        }
        return null
    }
    function reset(a) {
        a.notice = null
        a.confirmRestart = false
        a.listState = load("state.json")[0].contents
        a.options = {
            models: [{ id: "claude-fable-5-2", name: "Claude Fable 5.2" }, { id: "claude-opus-5-5", name: "Claude Opus 5.5" }],
            projects: [{ uuid: "p1", name: "SZBI Diákönkormányzat" }, { uuid: "p2", name: "Történelem érettségi" },
                       { uuid: "p3", name: "reMarkable appok" }, { uuid: "p4", name: "Fizika házi" }],
            model: "claude-opus-5-5", project: "",
            usage: "5 óra: 4% (00:49-ig) · Hét: 25% (11-28 04:59-ig)"
        }
        a.mode = "chat"
        a.newModel = "claude-opus-5-5"
        a.newProject = "p1"
    }

    readonly property var conv: load("conversation.json")
    readonly property var shots: [
        ["list", a => {}],
        ["conversation", a => {
            a.openId = "c1"; a.conversation = conv; a.screen = "conversation"
        }],
        ["conversation-top", a => {
            a.openId = "c1"; a.conversation = conv; a.screen = "conversation"
            find(a, i => i.follow !== undefined).follow = false
            find(a, i => i.contentY !== undefined && i.interactive === false).contentY = 0
        }],
        ["streaming", a => {
            const c = JSON.parse(JSON.stringify(conv))
            c.messages.push({ uuid: "", sender: "human", text: "És mi volt a márciusi ifjak 12 pontja?", notes: [], attachments: [], files: [] })
            c.messages.push({ uuid: "", sender: "assistant", text: "A **12 pont** a pesti forradalom", notes: [], attachments: [], files: [] })
            c.streaming = true
            a.openId = "c1"; a.conversation = c; a.screen = "conversation"
        }],
        ["compose-pen", a => {
            a.openId = "c1"
            a.draft = { conversation: "c1", text: "", strokes: [], pdfs: [{ id: "d1", name: "Történelem 10 – tankönyv" }] }
            a.screen = "compose"
            // Writing through the same calls the pen makes.
            const ink = find(a, i => i.strokeFinished !== undefined)
            const word = [[60, 120, 60, 260], [60, 120, 140, 120], [60, 190, 120, 190],
                          [180, 260, 180, 170], [180, 190, 240, 170], [280, 260, 280, 170], [280, 130, 282, 132]]
            for (const s of word) {
                ink.begin(s[0], s[1])
                for (let t = 1; t <= 10; t++)
                    ink.extend(s[0] + (s[2] - s[0]) * t / 10, s[1] + (s[3] - s[1]) * t / 10)
                ink.end()
            }
        }],
        ["compose-keys", a => {
            a.openId = ""
            a.draft = { conversation: "", text: "Mi a különbség az\nidőjárás és az éghajlat között?", strokes: [], pdfs: [] }
            a.screen = "compose"
            find(a, i => i.typing !== undefined && i.ownChange !== undefined).typing = true
        }],
        ["compose-project-menu", a => {
            a.openId = ""
            a.draft = { conversation: "", text: "", strokes: [], pdfs: [] }
            a.screen = "compose"
            find(a, i => i.menu !== undefined && i.menuPicker !== undefined).menu = 1
        }],
        ["library", a => {
            a.draft = { conversation: "c1", text: "", strokes: [], pdfs: [{ id: "d2", name: "Fizika feladatgyűjtemény" }] }
            a.screen = "library"
        }],
        ["saved", a => {
            a.openId = "c1"; a.conversation = conv; a.screen = "conversation"
            a.notice = { text: "Elmentve a könyvtárba: Reformkor összefoglaló", restart: true }
        }],
        ["error", a => {
            a.screen = "list"
            a.listState = { status: "error", error: "Nincs kapcsolat a claude.ai-jal. Van Wi-Fi?", conversations: a.listState.conversations }
            a.notice = { text: "A claude.ai most lassításra kér. Próbáld újra pár perc múlva.", error: true }
        }],
        ["code-list", a => {
            a.mode = "code"
            a.codeState = { status: "ready", updatedAt: "20:10",
                environments: [{ id: "e1", name: "Full Network" }, { id: "e2", name: "Default" }],
                repos: [{ id: "https://github.com/Roli4441/szbi-installer", name: "szbi-installer" }],
                environment: "", repo: "", model: "", conversations: [
                { uuid: "cse_1", name: "Hibajavítás a telepítőben", updatedAt: "Dolgozik · Felhő · 2026-11-25 20:05" },
                { uuid: "cse_2", name: "README frissítése", updatedAt: "Rád vár · Gép · 2026-11-25 19:40" },
                { uuid: "cse_3", name: "Session review és dokumentumok", updatedAt: "Kész · Felhő · 2026-11-24 18:02" }] }
        }],
        ["code-session", a => {
            a.mode = "code"
            a.openId = "cse_1"
            a.conversation = { uuid: "cse_1", name: "Hibajavítás a telepítőben", code: true, streaming: true,
                model: "Code · Felhő · Opus 5.5 · Dolgozik", messages: [
                { uuid: "u1", sender: "human", text: "Javítsd ki, hogy a telepítő ne álljon le, ha nincs net.", notes: [], attachments: [], files: [] },
                { uuid: "a1", sender: "assistant", text: "Megnéztem: a letöltésnél nincs időkorlát. Hozzáadom, és újrapróbálkozást teszek bele.", notes: ["Gondolkodás", "Fájl olvasása ×3", "Fájl szerkesztése", "Parancs"], attachments: [], files: [] }] }
            a.screen = "conversation"
        }],
        ["code-new", a => {
            a.mode = "code"
            a.codeState = { status: "ready", conversations: [],
                environments: [{ id: "e1", name: "Full Network" }, { id: "e2", name: "Gép: laptop" }],
                repos: [{ id: "https://github.com/Roli4441/szbi-installer", name: "szbi-installer" }] }
            a.codeEnv = "e1"; a.codeRepo = "https://github.com/Roli4441/szbi-installer"; a.codeModel = "claude-opus-5-5"
            a.openId = ""
            a.conversation = null
            a.draft = { conversation: "", text: "", strokes: [], pdfs: [] }
            a.screen = "compose"
        }],
        ["code-reply", a => {
            a.mode = "code"
            a.openId = "cse_1"
            a.conversation = { uuid: "cse_1", name: "Hibajavítás", code: true, model: "Code · Felhő · Opus 5.5 · Kész", messages: [] }
            a.draft = { conversation: "cse_1", text: "", strokes: [], pdfs: [] }
            a.screen = "compose"
        }],
        ["no-key", a => {
            a.screen = "list"
            a.listState = { status: "no_key", conversations: [] }
        }],
    ]
    property int step: 0
    Timer {
        id: ticker
        interval: 400; running: true; repeat: true
        onTriggered: {
            const shot = shots[step]
            const a = app.item
            if (shot[0] === "compose-pen") {
                // A fresh sheet, as after a conversation change.
                a.screen = "list"
            }
            win.reset(a)
            a.screen = "list"
            find(a, i => i.menu !== undefined && i.menuPicker !== undefined).menu = -1
            shot[1](a)
            const last = step === shots.length - 1
            const out = Qt.application.arguments[Qt.application.arguments.length - 1]
            const name = shot[0]
            Qt.callLater(() => win.contentItem.grabToImage(r => {
                r.saveToFile(out + "/" + name + ".png")
                if (last) Qt.quit()
            }))
            step++
            if (step >= shots.length) ticker.running = false
        }
    }
}
