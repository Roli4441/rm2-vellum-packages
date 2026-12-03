import QtQuick 2.5

// Fixed-size pages with two big buttons; never a flick list.
Item {
    id: pager
    property var items: []
    property int perPage: 8
    property int rowHeight: 130
    property Component delegate
    property int page: 0
    readonly property int pageCount: Math.max(1, Math.ceil(items.length / perPage))

    onItemsChanged: page = Math.min(page, pageCount - 1)

    Column {
        width: parent.width
        Repeater {
            model: pager.items.slice(pager.page * pager.perPage, (pager.page + 1) * pager.perPage)
            Loader {
                width: parent.width
                height: pager.rowHeight
                sourceComponent: pager.delegate
                property var row: modelData
            }
        }
    }
    Row {
        anchors { right: parent.right; bottom: parent.bottom }
        spacing: 20
        visible: pager.pageCount > 1
        Label {
            anchors.verticalCenter: parent.verticalCenter
            text: (pager.page + 1) + " / " + pager.pageCount
            font.pixelSize: 34
        }
        Repeater {
            model: [["‹", -1], ["›", 1]]
            PillButton {
                width: 120; height: 84
                fontSize: 52
                label: modelData[0]
                enabled: modelData[1] < 0 ? pager.page > 0 : pager.page < pager.pageCount - 1
                onClicked: pager.page = Math.max(0, Math.min(pager.pageCount - 1, pager.page + modelData[1]))
            }
        }
    }
}
