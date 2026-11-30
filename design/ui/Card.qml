import QtQuick 2.5
import "Theme.js" as Theme

// A rounded, outlined block; a tap anywhere on it is clicked(). Inverted when selected.
Rectangle {
    id: card
    property bool selected: false
    signal clicked

    radius: Theme.radius
    color: selected ? Theme.ink : Theme.paper
    border { width: Theme.line; color: Theme.ink }

    MouseArea { anchors.fill: parent; onClicked: card.clicked() }
}
