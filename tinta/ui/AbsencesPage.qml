import QtQuick 2.5
import "Dates.js" as Dates

// Missed lessons and lateness, newest first, with the totals on top.
Item {
    id: page
    property var viewData
    // A cache from before this page has no absences yet.
    readonly property var absences: viewData.absences
        || ({ excused: 0, pending: 0, unexcused: 0, lates: 0, lateMinutes: 0, items: [] })
    readonly property var states: ({ excused: "Igazolt", pending: "Igazolandó", unexcused: "Igazolatlan" })

    Row {
        id: summary
        width: parent.width
        spacing: 16
        Repeater {
            model: [[page.absences.excused, "Igazolt"], [page.absences.pending, "Igazolandó"],
                    [page.absences.unexcused, "Igazolatlan"], [page.absences.lates, "Késés"]]
            Rectangle {
                id: box
                readonly property bool dark: index === 2 && modelData[0] > 0 // unexcused ones stand out
                width: (summary.width - 3 * summary.spacing) / 4
                height: 150
                radius: 28
                color: dark ? "black" : "white"
                border { width: 3; color: "black" }
                Column {
                    anchors.centerIn: parent
                    Label {
                        anchors.horizontalCenter: parent.horizontalCenter
                        text: modelData[0]
                        font.pixelSize: 64
                        font.weight: Font.Bold
                        color: box.dark ? "white" : "black"
                    }
                    Label {
                        anchors.horizontalCenter: parent.horizontalCenter
                        text: modelData[1]
                        font.pixelSize: 30
                        color: box.dark ? "white" : "black"
                    }
                }
            }
        }
    }
    Label {
        id: note
        anchors { left: parent.left; right: parent.right; top: summary.bottom; topMargin: 16 }
        wrapMode: Text.WordWrap
        text: page.absences.items.length === 0 ? "Nincs mulasztásod."
            : "Mulasztott órák száma." + (page.absences.lates ? " Késés összesen: " + page.absences.lateMinutes + " perc." : "")
        font.pixelSize: 30
    }

    Pager {
        anchors { left: parent.left; right: parent.right; top: note.bottom; topMargin: 28; bottom: parent.bottom }
        items: page.absences.items
        perPage: 7
        rowHeight: 150
        delegate: Item {
            readonly property var row: parent.row
            anchors.fill: parent

            Rectangle {
                anchors { fill: parent; bottomMargin: 16 }
                radius: 28
                border { width: 3; color: "black" }

                Column {
                    id: when
                    anchors { left: parent.left; leftMargin: 30; verticalCenter: parent.verticalCenter }
                    width: 180
                    Label {
                        text: Dates.short(row.date)
                        font.pixelSize: 38
                        font.weight: Font.DemiBold
                    }
                    Label {
                        text: row.lesson ? row.lesson + ". óra" : "egész nap"
                        font.pixelSize: 30
                    }
                }
                Column {
                    anchors { left: when.right; leftMargin: 20; right: tag.left; rightMargin: 20; verticalCenter: parent.verticalCenter }
                    Label {
                        width: parent.width
                        elide: Text.ElideRight
                        text: row.subject || (row.late ? "Késés" : "Hiányzás")
                        font.pixelSize: 38
                        font.weight: Font.DemiBold
                    }
                    Label {
                        width: parent.width
                        elide: Text.ElideRight
                        text: [row.late ? "Késés, " + row.minutes + " perc" : "Hiányzás", row.reason, row.teacher]
                            .filter(t => t).join(" · ")
                        font.pixelSize: 30
                    }
                }
                Rectangle {
                    id: tag
                    anchors { right: parent.right; rightMargin: 24; verticalCenter: parent.verticalCenter }
                    width: tagText.implicitWidth + 44; height: 64
                    radius: 32
                    color: row.state === "unexcused" ? "black" : "white"
                    border { width: row.state === "pending" ? 6 : 3; color: "black" }
                    Label {
                        id: tagText
                        anchors.centerIn: parent
                        text: page.states[row.state] || ""
                        font.pixelSize: 30
                        font.weight: row.state === "excused" ? Font.Normal : Font.Bold
                        color: row.state === "unexcused" ? "white" : "black"
                    }
                }
            }
        }
    }
}
