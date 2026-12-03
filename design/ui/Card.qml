import QtQuick 2.5
import "Theme.js" as Theme

// A rounded, outlined block; a tap anywhere on it is clicked(). Inverted when selected.
Rectangle {
    id: card
    property bool selected: false
    signal clicked

    radius: Theme.radius
    color: selected ? Theme.ink : Theme.paper
    // Thicker while a finger is on it, so a tap shows before the next screen draws.
    border { width: touch.pressed ? Theme.line * 3 : Theme.line; color: Theme.ink }

    MouseArea { id: touch; anchors.fill: parent; onClicked: card.clicked() }
}
