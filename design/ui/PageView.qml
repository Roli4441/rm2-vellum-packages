import QtQuick 2.5
import "Theme.js" as Theme

// Long content that never scrolls smoothly: the arrows jump nine tenths of a page,
// which e-ink draws once, cleanly. Children go into a full-width Column.
// Put extra buttons in `toolbar`; they sit at the bottom left.
Item {
    id: view
    default property alias content: column.data
    property alias toolbar: tools.data
    property alias spacing: column.spacing

    readonly property real step: flick.height * 0.9
    readonly property int pageCount: Math.max(1, Math.ceil((flick.contentHeight - flick.height) / step) + 1)
    readonly property bool atEnd: flick.contentY >= flick.contentHeight - flick.height - 2
    readonly property int pageIndex: atEnd ? pageCount - 1 : Math.min(pageCount - 1, Math.round(flick.contentY / step))

    function toTop() { flick.contentY = 0 }
    function turn(pages) {
        flick.contentY = Math.max(0, Math.min(Math.max(0, flick.contentHeight - flick.height), flick.contentY + pages * step))
    }

    Flickable {
        id: flick
        anchors { left: parent.left; right: parent.right; top: parent.top; bottom: bar.top; bottomMargin: 24 }
        clip: true
        interactive: false
        contentHeight: column.height
        Column {
            id: column
            width: flick.width
            spacing: Theme.gap
        }
    }

    Row {
        id: tools
        anchors { left: parent.left; bottom: parent.bottom }
        height: Theme.buttonHeight
        spacing: 16
    }
    Row {
        id: bar
        anchors { right: parent.right; bottom: parent.bottom }
        height: Theme.buttonHeight
        spacing: 20
        Label {
            anchors.verticalCenter: parent.verticalCenter
            visible: view.pageCount > 1
            text: (view.pageIndex + 1) + " / " + view.pageCount
            font.pixelSize: 34
        }
        PillButton {
            width: 130; height: parent.height
            fontSize: 52
            visible: view.pageCount > 1
            label: "‹"
            enabled: view.pageIndex > 0
            onClicked: view.turn(-1)
        }
        PillButton {
            width: 130; height: parent.height
            fontSize: 52
            visible: view.pageCount > 1
            label: "›"
            enabled: !view.atEnd
            onClicked: view.turn(1)
        }
    }
}
