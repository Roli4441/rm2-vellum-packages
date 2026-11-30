import QtQuick 2.5

// The PDFs in the tablet's library; tap to attach or drop one.
Item {
    id: page
    property var docs: []
    property var picked: []
    signal toggle(var doc)
    signal done

    function isPicked(id) {
        return page.picked.some(p => p.id === id)
    }

    Pager {
        anchors { left: parent.left; right: parent.right; top: parent.top; bottom: doneButton.top; bottomMargin: 24 }
        items: page.docs
        perPage: 9
        rowHeight: 128
        delegate: Item {
            readonly property bool on: page.isPicked(row.id)
            Rectangle {
                anchors { fill: parent; bottomMargin: 14 }
                radius: 28
                color: parent.on ? "black" : "white"
                border { width: 3; color: "black" }
                Label {
                    anchors { left: parent.left; leftMargin: 32; right: date.left; rightMargin: 20; verticalCenter: parent.verticalCenter }
                    elide: Text.ElideRight
                    text: (parent.parent.on ? "✓  " : "") + row.name
                    color: parent.parent.on ? "white" : "black"
                    font.pixelSize: 36
                }
                Label {
                    id: date
                    anchors { right: parent.right; rightMargin: 32; verticalCenter: parent.verticalCenter }
                    text: row.modified
                    color: parent.parent.on ? "white" : "black"
                    font.pixelSize: 26
                }
                MouseArea { anchors.fill: parent; onClicked: page.toggle({ id: row.id, name: row.name }) }
            }
        }
    }

    Label {
        anchors.centerIn: parent
        visible: page.docs.length === 0
        text: "Nincs PDF a könyvtárban (vagy még töltődik)."
        font.pixelSize: 34
    }

    PillButton {
        id: doneButton
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: 110
        selected: true
        fontSize: 42
        label: page.picked.length ? "Kész (" + page.picked.length + " csatolva)" : "Kész"
        onClicked: page.done()
    }
}
