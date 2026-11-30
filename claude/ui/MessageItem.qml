import QtQuick 2.5

// One message: who, what Claude did on the way (folded to one line), the
// text, and what can be saved from it.
Column {
    id: item
    property var message
    property bool streaming: false
    signal saveReply(string id)
    signal saveFile(string path)

    readonly property bool mine: message.sender === "human"
    spacing: 14

    Row {
        spacing: 16
        Rectangle {
            width: 18; height: 18; radius: 9
            anchors.verticalCenter: parent.verticalCenter
            color: item.mine ? "white" : "black"
            border { width: 3; color: "black" }
        }
        Label {
            text: item.mine ? "Te" : "Claude"
            font.pixelSize: 32
            font.weight: Font.Bold
        }
    }
    Label {
        width: parent.width
        visible: item.message.notes.length > 0
        wrapMode: Text.Wrap
        text: item.message.notes.join(" · ")
        font.pixelSize: 26
        font.italic: true
    }
    Label {
        width: parent.width
        visible: item.message.attachments.length > 0
        wrapMode: Text.Wrap
        text: "Csatolva: " + item.message.attachments.join(", ")
        font.pixelSize: 26
    }
    Rectangle {
        width: parent.width
        height: body.height + 48
        radius: 28
        color: "white"
        border { width: item.mine ? 0 : 3; color: "black" }
        Label {
            id: body
            x: item.mine ? 0 : 32
            y: 24
            width: parent.width - (item.mine ? 0 : 64)
            wrapMode: Text.Wrap
            textFormat: Text.MarkdownText
            text: item.message.text !== "" ? item.message.text
                : item.streaming ? "*Claude gondolkodik...*"
                : item.mine ? "*(csak kézírás vagy csatolmány)*" : ""
            font.pixelSize: 34
            lineHeight: 1.15
        }
    }
    Flow {
        width: parent.width
        spacing: 14
        visible: !item.mine && !item.streaming && item.message.uuid !== ""
        PillButton {
            width: 340; height: 76
            fontSize: 28
            visible: item.message.text !== ""
            label: "Mentés PDF-be"
            onClicked: item.saveReply(item.message.uuid)
        }
        Repeater {
            model: item.message.files.filter(f => f.pdf)
            PillButton {
                width: item.width; height: 76
                fontSize: 28
                label: "Könyvtárba: " + modelData.name
                onClicked: item.saveFile(modelData.path)
            }
        }
    }
}
