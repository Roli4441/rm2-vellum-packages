import QtQuick 2.5

// The tablet logs in on its own. The password goes to the backend once and is
// dropped when the page closes; only the token KRÉTA gives back is kept.
Item {
    id: page
    property bool expired: false
    property bool busy: false
    signal submit(string institute, string username, string password)

    property int current: 0 // the field the keys type into
    property var values: ["", "", ""]
    property bool showPassword: false

    onVisibleChanged: if (!visible) {
        values = [values[0], values[1], ""]
        showPassword = false
    }

    function edit(change) {
        const next = values.slice()
        next[current] = change(next[current])
        values = next
    }

    Column {
        width: parent.width
        spacing: 26

        Label {
            width: parent.width
            wrapMode: Text.WordWrap
            text: page.expired ? "Lejárt a belépés, lépj be újra a KRÉTA-fiókoddal."
                : "Lépj be a KRÉTA-fiókoddal. A jelszót a tablet nem menti el."
            font.pixelSize: 34
            lineHeight: 1.25
        }
        LoginField {
            width: parent.width
            caption: "Iskola"
            hint: "a KRÉTA-cím eleje, pl. pelda-gimi"
            value: page.values[0]
            active: page.current === 0
            onPicked: page.current = 0
        }
        LoginField {
            width: parent.width
            caption: "Felhasználónév"
            hint: "általában az oktatási azonosító"
            value: page.values[1]
            active: page.current === 1
            onPicked: page.current = 1
        }
        Item {
            width: parent.width
            height: 160
            LoginField {
                anchors { left: parent.left; right: reveal.left; rightMargin: 20 }
                caption: "Jelszó"
                value: page.values[2]
                secret: !page.showPassword
                active: page.current === 2
                onPicked: page.current = 2
            }
            PillButton {
                id: reveal
                anchors { right: parent.right; bottom: parent.bottom }
                width: 240; height: 108
                label: page.showPassword ? "Elrejt" : "Mutasd"
                onClicked: page.showPassword = !page.showPassword
            }
        }
        PillButton {
            anchors.horizontalCenter: parent.horizontalCenter
            width: 520; height: 110
            fontSize: 42
            selected: true
            label: page.busy ? "Belépés..." : "Belépés"
            onClicked: if (!page.busy) page.submit(page.values[0], page.values[1], page.values[2])
        }
    }

    Keyboard {
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: 560
        onTyped: text => page.edit(value => value + text)
        onErased: page.edit(value => value.slice(0, -1))
    }
}
