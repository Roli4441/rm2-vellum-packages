import QtQuick 2.5
import "Dates.js" as Dates

Pager {
    property var viewData
    items: viewData.exams.map(e => ({ when: e.date, kind: "Számonkérés", subject: e.subject, text: e.topic || e.kind }))
        .concat(viewData.homework.map(h => ({ when: h.due, kind: "Házi", subject: h.subject, text: h.text })))
        .sort((a, b) => a.when < b.when ? -1 : a.when > b.when ? 1 : 0)
    perPage: 7
    rowHeight: 190
    delegate: Item {
        // Delegates live in this file's scope; the row is on the Pager's Loader.
        readonly property var row: parent.row
        anchors.fill: parent

        Rectangle {
            anchors { fill: parent; bottomMargin: 18 }
            radius: 28
            border { width: 3; color: "black" }

            Label {
                anchors { left: parent.left; leftMargin: 30; right: tag.left; rightMargin: 20; top: parent.top; topMargin: 18 }
                elide: Text.ElideRight
                text: row.subject
                font.pixelSize: 40
                font.weight: Font.DemiBold
            }
            Rectangle {
                id: tag
                anchors { right: parent.right; rightMargin: 26; top: parent.top; topMargin: 18 }
                width: tagText.width + 40; height: 52
                radius: 26
                color: row.kind === "Házi" ? "white" : "black"
                border { width: 3; color: "black" }
                Label {
                    id: tagText
                    anchors.centerIn: parent
                    text: row.kind + " · " + Dates.short(row.when)
                    font.pixelSize: 28
                    color: row.kind === "Házi" ? "black" : "white"
                }
            }
            Label {
                anchors { left: parent.left; leftMargin: 30; right: parent.right; rightMargin: 30; top: parent.top; topMargin: 84 }
                maximumLineCount: 2
                wrapMode: Text.WordWrap
                elide: Text.ElideRight
                text: row.text
                font.pixelSize: 32
            }
        }
    }
}
