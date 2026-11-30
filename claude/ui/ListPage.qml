import QtQuick 2.5

// The claude.ai conversations, newest first, a page at a time.
Item {
    id: page
    property var listState
    signal open(string id)
    signal create
    property bool canCreate: true
    property string createLabel: "Új beszélgetés"

    readonly property bool noKey: listState.status === "no_key"

    PillButton {
        id: newButton
        anchors { left: parent.left; right: parent.right; top: parent.top }
        height: page.canCreate ? 110 : 0
        visible: !page.noKey && page.canCreate
        selected: true
        fontSize: 40
        label: page.createLabel
        onClicked: page.create()
    }

    Column {
        anchors { left: parent.left; right: parent.right; top: parent.top }
        visible: page.noKey
        spacing: 28
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            text: "Még nincs belépés a tableten."
            font.pixelSize: 44
            font.weight: Font.Bold
        }
        Label {
            width: parent.width
            wrapMode: Text.Wrap
            textFormat: Text.MarkdownText
            font.pixelSize: 32
            lineHeight: 1.2
            text: "1. A gépeden nyisd meg a claude.ai-t, és lépj be.\n\n" +
                  "2. F12 → Application → Cookies → claude.ai: másold ki a **sessionKey** értékét.\n\n" +
                  "3. A gépen futtasd:\n\n" +
                  "`ssh root@10.11.99.1 /home/root/xovi/exthome/appload/claude/backend/entry set-key`\n\n" +
                  "és illeszd be a kulcsot, majd Enter.\n\n" +
                  "4. Nyomd meg a Frissítés gombot."
        }
    }

    Pager {
        anchors { left: parent.left; right: parent.right; top: newButton.bottom; topMargin: page.canCreate ? 28 : 0; bottom: parent.bottom }
        visible: !page.noKey
        items: page.listState.conversations || []
        perPage: 9
        rowHeight: 136
        delegate: Item {
            Rectangle {
                anchors { fill: parent; bottomMargin: 14 }
                radius: 28
                border { width: 3; color: "black" }
                Label {
                    anchors { left: parent.left; leftMargin: 32; right: parent.right; rightMargin: 32; top: parent.top; topMargin: 14 }
                    elide: Text.ElideRight
                    text: row.name
                    font.pixelSize: 38
                    font.weight: Font.DemiBold
                }
                Label {
                    anchors { left: parent.left; leftMargin: 32; bottom: parent.bottom; bottomMargin: 12 }
                    text: row.updatedAt
                    font.pixelSize: 26
                }
                MouseArea { anchors.fill: parent; onClicked: page.open(row.uuid) }
            }
        }
    }

    Label {
        anchors.centerIn: parent
        visible: !page.noKey && (page.listState.conversations || []).length === 0
        text: page.listState.status === "syncing" || page.listState.status === "" ? "Betöltés..."
            : page.createLabel === "Új munkamenet" ? "Nincs aktív munkamenet." : "Még nincs beszélgetés."
        font.pixelSize: 36
    }
}
