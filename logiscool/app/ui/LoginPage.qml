import QtQuick 2.5

// MyLogiscool login with our own keys. When "remember" is on, the app keeps
// the password in its settings file and logs in again by itself whenever the
// Logiscool token runs out.
Item {
    id: page
    property string message: ""
    property bool busy: false
    property string username: ""
    property bool remember: true
    signal submit(string username, string password, bool remember)
    signal cancel

    property int current: 0 // the field the keys type into
    property var values: ["", ""]
    property bool showPassword: false

    onVisibleChanged: {
        if (visible) { values = [username, ""]; current = username === "" ? 0 : 1 }
        else { values = [values[0], ""]; showPassword = false }
    }

    function edit(change) {
        var next = values.slice()
        next[current] = change(next[current])
        values = next
    }

    Column {
        width: parent.width
        spacing: 26

        Label {
            width: parent.width
            wrapMode: Text.WordWrap
            text: page.message !== "" ? page.message
                : "Lépj be a MyLogiscool (my.logiscool.com) felhasználóneveddel és jelszavaddal."
            font.pixelSize: 34
            lineHeight: 1.2
        }
        LoginField {
            width: parent.width
            caption: "Felhasználónév"
            value: page.values[0]
            active: page.current === 0
            onPicked: page.current = 0
        }
        Item {
            width: parent.width
            height: 160
            LoginField {
                anchors { left: parent.left; right: reveal.left; rightMargin: 20 }
                caption: "Jelszó"
                value: page.values[1]
                secret: !page.showPassword
                active: page.current === 1
                onPicked: page.current = 1
            }
            PillButton {
                id: reveal
                anchors { right: parent.right; bottom: parent.bottom }
                width: 240; height: 108
                label: page.showPassword ? "Elrejt" : "Mutasd"
                onClicked: page.showPassword = !page.showPassword
            }
        }
        Row {
            spacing: 20
            PillButton {
                width: 90; height: 90
                label: page.remember ? "✓" : ""
                fontSize: 50
                onClicked: page.remember = !page.remember
            }
            Label {
                anchors.verticalCenter: parent.verticalCenter
                width: page.width - 110
                wrapMode: Text.WordWrap
                text: "Jelszó megjegyzése a tableten, hogy lejáratkor magától újra belépjen"
                font.pixelSize: 30
            }
        }
        Row {
            anchors.horizontalCenter: parent.horizontalCenter
            spacing: 30
            PillButton {
                width: 300; height: 110
                fontSize: 38
                label: "Mégse"
                onClicked: page.cancel()
            }
            PillButton {
                width: 420; height: 110
                fontSize: 42
                selected: true
                label: page.busy ? "Belépés..." : "Belépés"
                onClicked: if (!page.busy) page.submit(page.values[0].trim(), page.values[1], page.remember)
            }
        }
    }

    Keyboard {
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: 560
        onTyped: function(text) { page.edit(function(value) { return value + text }) }
        onErased: page.edit(function(value) { return value.slice(0, -1) })
    }
}
