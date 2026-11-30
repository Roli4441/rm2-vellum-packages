import QtQuick 2.5

Rectangle {
    id: row
    property var lesson
    signal picked
    readonly property bool cancelled: lesson.state === "cancelled"
    readonly property bool substitute: lesson.state === "substitute"
    // A long day gets lower rows, so it still fits above the tabs.
    readonly property bool compact: height < 120
    // What to bring or expect; a cache from before these has neither.
    readonly property var tags: (lesson.exam ? ["Dolgozat"] : [])
        .concat(lesson.homeworkDue && lesson.homeworkDue.length ? ["Házi"] : [])

    // The height the page gives each row, down to the smallest readable one.
    function fit(space, count, spacing) {
        return Math.max(100, Math.min(132, Math.floor(space / Math.max(1, count)) - spacing))
    }

    width: parent.width
    height: 132
    radius: 28
    border { width: 3; color: "black" }

    Rectangle {
        id: badge
        anchors { left: parent.left; leftMargin: 26; verticalCenter: parent.verticalCenter }
        width: 80; height: 80
        radius: 22
        color: row.cancelled ? "white" : "black"
        border { width: 3; color: "black" }
        Label {
            anchors.centerIn: parent
            text: row.lesson.number
            font.pixelSize: 44
            font.weight: Font.Bold
            color: row.cancelled ? "black" : "white"
        }
    }
    Label {
        anchors { left: badge.right; leftMargin: 28; right: clock.left; rightMargin: 16; top: parent.top; topMargin: row.compact ? 8 : 22 }
        elide: Text.ElideRight
        text: row.lesson.subject
        font.pixelSize: 42
        font.weight: Font.DemiBold
        font.strikeout: row.cancelled
    }
    Label {
        anchors { left: badge.right; leftMargin: 28; right: tagRow.left; rightMargin: 16; bottom: parent.bottom; bottomMargin: row.compact ? 8 : 20 }
        elide: Text.ElideRight
        text: (row.cancelled ? "Elmarad" : row.substitute ? "Helyettesítés: " + row.lesson.teacher : row.lesson.teacher)
              + (row.lesson.room ? " · " + row.lesson.room : "")
        font.pixelSize: 30
        font.weight: row.substitute || row.cancelled ? Font.DemiBold : Font.Normal
    }
    Label {
        id: clock
        anchors { right: parent.right; rightMargin: 28; top: parent.top; topMargin: row.compact ? 12 : 28 }
        text: row.lesson.start + "–" + row.lesson.end
        font.pixelSize: 30
    }
    Row {
        id: tagRow
        anchors { right: parent.right; rightMargin: 26; bottom: parent.bottom; bottomMargin: row.compact ? 8 : 16 }
        spacing: 10
        Repeater {
            model: row.tags
            Rectangle {
                width: tagText.width + 32; height: 44
                radius: 22
                color: modelData === "Dolgozat" ? "black" : "white"
                border { width: 3; color: "black" }
                Label {
                    id: tagText
                    anchors.centerIn: parent
                    text: modelData
                    font.pixelSize: 26
                    font.weight: Font.DemiBold
                    color: modelData === "Dolgozat" ? "white" : "black"
                }
            }
        }
    }
    MouseArea { anchors.fill: parent; onClicked: row.picked() }
}
