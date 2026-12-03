import QtQuick 2.5
import "Theme.js" as Theme

// Every screen's top: big title, the ink stroke, one status line, buttons on the right.
// Put PillButtons inside it; they line up at the top right.
Item {
    id: header
    property string title
    property string status
    property int titleSize: Theme.titleSize
    // The time at the right of the status line: an app fills the screen, so the
    // tablet's own clock is hidden. Redrawn once a minute.
    property bool clock: true
    property string now: Qt.formatTime(new Date(), "HH:mm")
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
        anchors { left: parent.left; right: clockText.left; rightMargin: 20; top: stroke.bottom; topMargin: 14 }
        elide: Text.ElideRight
        text: header.status
        font.pixelSize: Theme.statusSize
    }
    Label {
        id: clockText
        anchors { right: parent.right; top: stroke.bottom; topMargin: 14 }
        visible: header.clock
        width: visible ? implicitWidth : 0
        text: header.now
        font.pixelSize: Theme.statusSize
        font.weight: Font.DemiBold
    }
    Timer {
        // Ticks often, draws rarely: the text only changes when the minute does.
        interval: 5000; repeat: true; running: header.clock
        onTriggered: header.now = Qt.formatTime(new Date(), "HH:mm")
    }
}
