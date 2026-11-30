import QtQuick 2.5
import "Theme.js" as Theme

Rectangle {
    id: button
    property string label
    property int fontSize: Theme.buttonFont
    property bool selected: false
    signal clicked

    // Wide enough for its label unless the user of it sets a width.
    implicitWidth: caption.implicitWidth + height + 16
    implicitHeight: Theme.buttonHeight
    radius: height / 2
    color: selected ? Theme.ink : Theme.paper
    border { width: Theme.line; color: Theme.ink }

    Label {
        id: caption
        anchors.centerIn: parent
        text: button.label
        font.pixelSize: button.fontSize
        font.weight: button.selected ? Font.Bold : Font.Normal
        color: button.selected ? Theme.paper : Theme.ink
    }
    MouseArea { anchors.fill: parent; onClicked: button.clicked() }
}
