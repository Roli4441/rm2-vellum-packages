import QtQuick 2.5
import "Theme.js" as Theme

// Every screen's top: big title, the ink stroke, one status line, buttons on the right.
// Put PillButtons inside it; they line up at the top right.
Item {
    id: header
    property string title
    property string status
    property int titleSize: Theme.titleSize
    default property alias actions: actionRow.data

    anchors { left: parent.left; right: parent.right; top: parent.top; margins: Theme.margin }
    height: 190

    Label {
        id: titleText
        anchors { left: parent.left; right: actionRow.left; rightMargin: 24 }
        height: Theme.buttonHeight + 8
        verticalAlignment: Text.AlignVCenter
        elide: Text.ElideRight
        text: header.title
        font.pixelSize: header.titleSize
        font.weight: Font.Bold
    }
    Row {
        id: actionRow
        anchors { right: parent.right; top: parent.top }
        spacing: 16
    }
    InkStroke {
        id: stroke
        anchors { left: parent.left; top: titleText.bottom; topMargin: 16 }
        width: parent.width * 0.58
    }
    Label {
        anchors { left: parent.left; right: parent.right; top: stroke.bottom; topMargin: 14 }
        elide: Text.ElideRight
        text: header.status
        font.pixelSize: Theme.statusSize
    }
}
