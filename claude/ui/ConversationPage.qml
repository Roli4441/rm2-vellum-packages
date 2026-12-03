import QtQuick 2.5

// One conversation. It never scrolls smoothly: the arrows jump a page, which
// e-ink draws once, cleanly.
Item {
    id: page
    property var conversation
    property bool canSend: true
    signal reply
    signal saveReply(string id)
    signal saveFile(string path)

    readonly property real step: view.height * 0.9
    readonly property int pageCount: Math.max(1, Math.ceil((view.contentHeight - 1) / step))
    readonly property bool atEnd: view.contentY >= view.contentHeight - view.height - 2
    readonly property int pageIndex: atEnd ? pageCount - 1 : Math.min(pageCount - 1, Math.floor(view.contentY / step))

    function toEnd() {
        view.contentY = Math.max(0, view.contentHeight - view.height)
    }

    // A conversation opens at its end, and a growing answer stays in view
    // until the arrows take over.
    property bool follow: true
    property string shownId: ""
    onConversationChanged: {
        const id = conversation ? conversation.uuid : ""
        if (id !== shownId || (conversation && conversation.streaming))
            follow = true
        shownId = id
        if (follow)
            Qt.callLater(toEnd)
    }

    Flickable {
        id: view
        anchors { left: parent.left; right: parent.right; top: parent.top; bottom: bar.top; bottomMargin: 24 }
        clip: true
        interactive: false
        contentHeight: column.height
        onContentHeightChanged: if (page.follow) page.toEnd()

        Column {
            id: column
            width: view.width
            spacing: 36
            Repeater {
                model: page.conversation ? page.conversation.messages : []
                MessageItem {
                    width: column.width
                    message: modelData
                    streaming: page.conversation.streaming === true && index === page.conversation.messages.length - 1
                    onSaveReply: id => page.saveReply(id)
                    onSaveFile: path => page.saveFile(path)
                }
            }
        }
    }

    Label {
        anchors.centerIn: view
        visible: !page.conversation
        text: "Betöltés..."
        font.pixelSize: 36
    }

    Row {
        id: bar
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: 100
        spacing: 20
        PillButton {
            width: 380; height: parent.height
            selected: true
            fontSize: 38
            visible: page.canSend
            label: page.conversation && page.conversation.streaming ? "Claude ír..." : "Válasz írása"
            onClicked: if (!(page.conversation && page.conversation.streaming)) page.reply()
        }
        Item { width: bar.width - 380 - 2 * 130 - 160 - 4 * bar.spacing; height: 1 }
        Label {
            width: 160
            anchors.verticalCenter: parent.verticalCenter
            horizontalAlignment: Text.AlignRight
            text: (page.pageIndex + 1) + " / " + page.pageCount
            font.pixelSize: 34
        }
        PillButton {
            width: 130; height: parent.height
            fontSize: 52
            label: "‹"
            enabled: view.contentY > 1
            onClicked: {
                page.follow = false
                view.contentY = Math.max(0, view.contentY - page.step)
            }
        }
        PillButton {
            width: 130; height: parent.height
            fontSize: 52
            label: "›"
            enabled: view.contentY < view.contentHeight - view.height - 2
            onClicked: {
                page.follow = false
                view.contentY = Math.min(Math.max(0, view.contentHeight - view.height), view.contentY + page.step)
            }
        }
    }
}
