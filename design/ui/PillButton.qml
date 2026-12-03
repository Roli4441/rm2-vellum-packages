import QtQuick 2.5
import "Theme.js" as Theme

Rectangle {
    id: button
    property string label
    property int fontSize: Theme.buttonFont
    property bool selected: false
    // Inverted while a finger is on it: the only sign on e-ink that the tap landed.
    readonly property bool lit: selected !== (touch.pressed && enabled)
    signal clicked

    // Wide enough for its label unless the user of it sets a width.
    implicitWidth: caption.implicitWidth + height + 16
    implicitHeight: Theme.buttonHeight
    radius: height / 2
    color: lit ? Theme.ink : Theme.paper
    // A button that can do nothing now (first page's ‹) keeps its place with a hairline.
    border { width: enabled ? Theme.line : 1; color: Theme.ink }

    Label {
        id: caption
        anchors.centerIn: parent
        text: button.label
        font.pixelSize: button.fontSize
        font.weight: button.selected ? Font.Bold : Font.Normal
        color: button.lit ? Theme.paper : Theme.ink
    }
    MouseArea { id: touch; anchors.fill: parent; onClicked: button.clicked() }
}
