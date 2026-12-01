import QtQuick 2.5
import "Theme.js" as Theme

// The header mark: the pen's line and dab, without the animation.
Item {
    height: 28

    Rectangle {
        id: line
        anchors.verticalCenter: parent.verticalCenter
        width: parent.width - 34
        height: 10
        radius: 5
        color: Theme.ink
    }
    Rectangle {
        anchors { left: line.right; leftMargin: 8; verticalCenter: parent.verticalCenter }
        width: 26; height: 26
        radius: 13
        color: Theme.ink
    }
}
