import QtQuick 2.5

// Tinta's header mark, the pen's line and dab, without the animation.
Item {
    height: 28

    Rectangle {
        id: line
        anchors.verticalCenter: parent.verticalCenter
        width: parent.width - 34
        height: 10
        radius: 5
        color: "black"
    }
    Rectangle {
        anchors { left: line.right; leftMargin: 8; verticalCenter: parent.verticalCenter }
        width: 26; height: 26
        radius: 13
        color: "black"
    }
}
