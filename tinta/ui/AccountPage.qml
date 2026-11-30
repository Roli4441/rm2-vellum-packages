import QtQuick 2.5

// Reached only by tapping the logo. The final button sits on the far side of
// the screen from the one that asked, so a double tap can't confirm.
Item {
    id: page
    property var viewData
    property bool confirming: false
    signal back
    signal ask
    signal keep
    signal logout

    Column {
        width: parent.width
        spacing: 28
        visible: !page.confirming

        Label {
            width: parent.width
            elide: Text.ElideRight
            text: page.viewData ? page.viewData.student.name : ""
            font.pixelSize: 56
            font.weight: Font.Bold
        }
        Label {
            width: parent.width
            elide: Text.ElideRight
            text: page.viewData ? page.viewData.student.school : ""
            font.pixelSize: 38
        }
        Item { width: 1; height: 40 }
        PillButton {
            width: 340; height: 104
            fontSize: 40
            label: "Vissza"
            onClicked: page.back()
        }
    }
    PillButton {
        anchors { left: parent.left; bottom: parent.bottom }
        visible: !page.confirming
        width: 480; height: 96
        fontSize: 36
        label: "Kijelentkezés"
        onClicked: page.ask()
    }

    Column {
        anchors { left: parent.left; right: parent.right; top: parent.top }
        spacing: 28
        visible: page.confirming

        Label {
            width: parent.width
            wrapMode: Text.WordWrap
            text: "Biztosan kijelentkezel?"
            font.pixelSize: 56
            font.weight: Font.Bold
        }
        Label {
            width: parent.width
            wrapMode: Text.WordWrap
            text: "A tablet törli a belépést és a mentett adatokat. Újra használni csak belépés után tudod."
            font.pixelSize: 38
            lineHeight: 1.25
        }
        Item { width: 1; height: 40 }
        PillButton {
            width: 340; height: 104
            fontSize: 40
            selected: true
            label: "Mégse"
            onClicked: page.keep()
        }
    }
    PillButton {
        anchors { right: parent.right; bottom: parent.bottom }
        visible: page.confirming
        width: 480; height: 96
        fontSize: 36
        label: "Igen, kilépek"
        onClicked: page.logout()
    }
}
