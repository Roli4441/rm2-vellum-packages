import QtQuick 2.5

// Our own keys: whether the tablet's keyboard reaches an AppLoad app is not
// known. Nothing on it moves, so it doesn't ghost.
Item {
    id: keyboard
    signal typed(string text)
    signal erased

    property bool shifted: false
    property bool symbols: false
    readonly property var rows: symbols
        ? ["1234567890", "áéíóöőúüű", "-_.@!?#$%&", "*+=/:;,'\"()"]
        : ["1234567890", "qwertzuiop", "asdfghjkl", "yxcvbnm.-_"]
    readonly property int gap: 12
    readonly property real keyWidth: (width - 9 * gap) / 10
    readonly property real keyHeight: (height - 4 * gap) / 5

    function span(units) {
        return units * keyWidth + (units - 1) * gap
    }

    Column {
        width: parent.width
        spacing: keyboard.gap

        Repeater {
            model: keyboard.rows
            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: keyboard.gap
                Repeater {
                    model: modelData.split("")
                    PillButton {
                        width: keyboard.keyWidth; height: keyboard.keyHeight
                        radius: 22
                        fontSize: 42
                        label: keyboard.shifted ? modelData.toUpperCase() : modelData
                        onClicked: {
                            keyboard.typed(label)
                            keyboard.shifted = false
                        }
                    }
                }
            }
        }
        Row {
            spacing: keyboard.gap
            PillButton {
                width: keyboard.span(2); height: keyboard.keyHeight
                radius: 22
                fontSize: 34
                visible: !keyboard.symbols
                selected: keyboard.shifted
                label: "Nagybetű"
                onClicked: keyboard.shifted = !keyboard.shifted
            }
            PillButton {
                width: keyboard.span(keyboard.symbols ? 4 : 2); height: keyboard.keyHeight
                radius: 22
                fontSize: 34
                label: keyboard.symbols ? "abc" : "?123 áé"
                onClicked: {
                    keyboard.symbols = !keyboard.symbols
                    keyboard.shifted = false
                }
            }
            PillButton {
                width: keyboard.span(4); height: keyboard.keyHeight
                radius: 22
                fontSize: 34
                label: "szóköz"
                onClicked: keyboard.typed(" ")
            }
            PillButton {
                width: keyboard.span(2); height: keyboard.keyHeight
                radius: 22
                fontSize: 34
                label: "Törlés"
                onClicked: keyboard.erased()
            }
        }
    }
}
