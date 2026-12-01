import QtQuick 2.5

// Writing to Claude: by hand on the sheet, or typed; both go together. The
// draft is reported on every change and kept by the backend until it's sent.
Item {
    id: page
    property var draft
    property bool active: false
    signal changed(var draft)
    signal attach
    signal submit(string text, string image)

    // A new conversation or session picks its settings here: each picker is
    // { title, value, options: [{ id, name }] }. A tap opens a menu of all its
    // options over the page, paged like every list here, and a tap on one picks it.
    property bool isNew: false
    property bool canAttach: true // Claude Code sessions take no PDFs
    property var pickers: []
    signal pick(int index, string value)

    function optionName(p) {
        const o = p.options.find(x => x.id === p.value)
        const name = o ? o.name : (p.options.length ? p.options[0].name : "")
        const max = page.pickers.length > 2 ? 12 : 18
        return name.length > max ? name.slice(0, max - 1) + "…" : name
    }
    // The picker whose menu is open, -1 when none.
    property int menu: -1
    readonly property var menuPicker: menu >= 0 && menu < pickers.length ? pickers[menu] : null
    onVisibleChanged: if (!visible) menu = -1
    onIsNewChanged: if (!isNew) menu = -1

    property bool typing: false
    property bool ownChange: false

    readonly property bool empty: draft.text.trim() === "" && ink.count === 0 && draft.pdfs.length === 0

    function report(text, strokes) {
        page.ownChange = true
        page.changed({ conversation: draft.conversation, text: text, strokes: strokes, pdfs: draft.pdfs })
    }

    // A draft from the backend (or a fresh one) replaces the sheet; our own
    // reports don't, or every stroke would redraw everything.
    onDraftChanged: {
        if (ownChange) {
            ownChange = false
            return
        }
        ink.load(draft.strokes ? draft.strokes.slice() : [])
    }

    Row {
        id: choices
        anchors { left: parent.left; right: parent.right; top: parent.top }
        height: page.isNew && page.pickers.length ? 80 : 0
        visible: height > 0
        spacing: 20
        Repeater {
            model: page.pickers
            PillButton {
                width: (choices.width - (page.pickers.length - 1) * choices.spacing) / page.pickers.length
                height: choices.height
                fontSize: page.pickers.length > 2 ? 28 : 30
                label: modelData.title + ": " + page.optionName(modelData)
                onClicked: {
                    menuList.page = 0
                    page.menu = index
                }
            }
        }
    }

    Row {
        id: modes
        anchors { left: parent.left; right: parent.right; top: choices.bottom; topMargin: choices.visible ? 20 : 0 }
        height: 92
        spacing: 16
        PillButton {
            width: 220; height: parent.height
            selected: !page.typing
            label: "Toll"
            onClicked: page.typing = false
        }
        PillButton {
            width: 260; height: parent.height
            selected: page.typing
            label: "Billentyű"
            onClicked: page.typing = true
        }
        Item { width: modes.width - 220 - 260 - 300 - 3 * modes.spacing; height: 1 }
        PillButton {
            width: 300; height: parent.height
            label: page.typing ? "Szöveg törlése" : "Lap törlése"
            onClicked: {
                if (page.typing) {
                    page.report("", ink.strokes)
                } else {
                    ink.clear()
                    page.report(page.draft.text, [])
                }
            }
        }
    }

    Row {
        id: attachments
        anchors { left: parent.left; right: parent.right; top: modes.bottom; topMargin: 20 }
        height: page.canAttach ? 80 : 0
        visible: page.canAttach
        spacing: 20
        PillButton {
            id: attachButton
            width: 300; height: parent.height
            fontSize: 30
            label: "PDF csatolása"
            onClicked: page.attach()
        }
        Label {
            width: attachments.width - attachButton.width - attachments.spacing
            anchors.verticalCenter: parent.verticalCenter
            elide: Text.ElideRight
            text: page.draft.pdfs.length ? page.draft.pdfs.map(p => p.name).join(", ") : "Nincs csatolt PDF"
            font.pixelSize: 30
            font.italic: page.draft.pdfs.length === 0
        }
    }

    // Typed text, shown in both modes so nothing is forgotten.
    Rectangle {
        id: textBox
        anchors { left: parent.left; right: parent.right; top: attachments.bottom; topMargin: 20 }
        height: page.typing ? 360 : (page.draft.text !== "" ? 110 : 0)
        visible: height > 0
        radius: 28
        border { width: page.typing ? 5 : 3; color: "black" }
        clip: true
        Label {
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 28 }
            wrapMode: Text.Wrap
            text: page.draft.text === "" ? "Írj ide..." : page.draft.text + (page.typing ? "|" : "")
            font.pixelSize: page.typing ? 38 : 30
            font.italic: page.draft.text === ""
            // Anchored at the bottom and clipped, so the end stays in view.
        }
        MouseArea { anchors.fill: parent; onClicked: page.typing = true }
    }

    Rectangle {
        id: sheet
        anchors { left: parent.left; right: parent.right; top: textBox.bottom; topMargin: textBox.visible ? 20 : 0; bottom: send.top; bottomMargin: 24 }
        visible: !page.typing
        radius: 28
        border { width: 3; color: "black" }
        InkCanvas {
            id: ink
            anchors { fill: parent; margins: 6 }
            onStrokeFinished: page.report(page.draft.text, ink.strokes)
        }
        Label {
            anchors.centerIn: parent
            visible: ink.count === 0
            text: "Írj ide tollal"
            font.pixelSize: 40
            font.italic: true
        }
    }

    Keyboard {
        id: keys
        anchors { left: parent.left; right: parent.right; top: textBox.bottom; topMargin: 24; bottom: newline.top; bottomMargin: 16 }
        visible: page.typing
        onTyped: text => page.report(page.draft.text + text, ink.strokes)
        onErased: page.report(page.draft.text.slice(0, -1), ink.strokes)
    }
    PillButton {
        id: newline
        anchors { left: parent.left; bottom: send.top; bottomMargin: 24 }
        width: 300; height: 84
        visible: page.typing
        fontSize: 30
        label: "Új sor"
        onClicked: page.report(page.draft.text + "\n", ink.strokes)
    }

    PillButton {
        id: send
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: 110
        selected: !page.empty
        fontSize: 42
        label: "Küldés"
        onClicked: {
            if (page.empty)
                return
            const image = ink.count > 0 ? ink.toDataURL("image/png") : ""
            page.submit(page.draft.text, image)
        }
    }

    // The open picker's options, over the whole page so nothing else is tappable.
    Rectangle {
        id: menuPanel
        // A little past the edges, so no border of the page below peeks out.
        anchors { fill: parent; margins: -8 }
        visible: page.menuPicker !== null
        color: "white"
        MouseArea { anchors.fill: parent } // swallows taps meant for the page below
        Item {
            anchors { fill: parent; margins: 8 }

            Label {
                id: menuTitle
                anchors { left: parent.left; verticalCenter: menuClose.verticalCenter }
                text: page.menuPicker ? page.menuPicker.title + " választása" : ""
                font.pixelSize: 44
                font.weight: Font.Bold
            }
            PillButton {
                id: menuClose
                anchors { right: parent.right; top: parent.top }
                width: 220; height: 88
                label: "Bezár"
                onClicked: page.menu = -1
            }
            Pager {
                id: menuList
                anchors { left: parent.left; right: parent.right; top: menuClose.bottom; topMargin: 28; bottom: parent.bottom }
                items: page.menuPicker ? page.menuPicker.options : []
                rowHeight: 128
                // Room for the page buttons at the bottom.
                perPage: Math.max(1, Math.floor((height - 112) / rowHeight))
                delegate: Component {
                    Item {
                        readonly property bool current: page.menuPicker !== null
                            && (row.id === page.menuPicker.value
                                || (row.id === page.menuPicker.options[0].id && !page.menuPicker.options.some(o => o.id === page.menuPicker.value)))
                        Card {
                            anchors { fill: parent; bottomMargin: 20 }
                            selected: parent.current
                            onClicked: {
                                const i = page.menu
                                page.menu = -1
                                page.pick(i, row.id)
                            }
                            Label {
                                anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter; leftMargin: 36; rightMargin: 36 }
                                elide: Text.ElideRight
                                text: row.name
                                font.pixelSize: 36
                                font.weight: parent.selected ? Font.Bold : Font.Normal
                                color: parent.selected ? "white" : "black"
                            }
                        }
                    }
                }
            }
        }
    }
}
