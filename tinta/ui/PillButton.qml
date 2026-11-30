import QtQuick 2.5

Rectangle {
    id: button
    property string label
    property int fontSize: 36
    property bool selected: false
    signal clicked

    radius: height / 2
    color: selected ? "black" : "white"
    border { width: 3; color: "black" }

    Label {
        anchors.centerIn: parent
        text: button.label
        font.pixelSize: button.fontSize
        font.weight: button.selected ? Font.Bold : Font.Normal
        color: button.selected ? "white" : "black"
    }
    MouseArea { anchors.fill: parent; onClicked: button.clicked() }
}
