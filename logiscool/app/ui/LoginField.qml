import QtQuick 2.5

// A box the on-screen keys type into; tapping it makes it the active one.
Item {
    id: field
    property string caption
    property string hint
    property string value
    property bool secret: false
    property bool active: false
    signal picked

    height: 160

    Label {
        id: caption
        text: field.caption
        font.pixelSize: 32
        font.weight: Font.DemiBold
    }
    Rectangle {
        anchors { left: parent.left; right: parent.right; top: caption.bottom; topMargin: 10; bottom: parent.bottom }
        radius: 28
        border { width: field.active ? 7 : 3; color: "black" }

        Row {
            anchors { left: parent.left; leftMargin: 30; verticalCenter: parent.verticalCenter }
            spacing: 4
            Label {
                id: shown
                anchors.verticalCenter: parent.verticalCenter
                // The end stays in view, where the typing is.
                width: Math.min(implicitWidth, field.width - 80)
                elide: Text.ElideLeft
                text: field.value === "" ? field.hint
                    : field.secret ? Array(field.value.length + 1).join("•") : field.value
                font.pixelSize: field.value === "" ? 32 : 44
                font.italic: field.value === ""
            }
            Rectangle {
                anchors.verticalCenter: parent.verticalCenter
                visible: field.active && field.value !== ""
                width: 4; height: 54
                color: "black"
            }
        }
        MouseArea { anchors.fill: parent; onClicked: field.picked() }
    }
}
