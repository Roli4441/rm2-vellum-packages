import QtQuick 2.5
import "Dates.js" as Dates

// One lesson: who, where, what about, and the homework and tests tied to it.
Item {
    id: page
    property var lesson
    property var day
    signal back

    readonly property bool cancelled: lesson.state === "cancelled"
    // [caption, value]; empty values are left out.
    readonly property var facts: [
        ["Állapot", cancelled ? "Elmarad" : lesson.state === "substitute" ? "Helyettesítés" : ""],
        ["Tanár", lesson.teacher], ["Terem", lesson.room], ["Csoport", lesson.group || ""],
        ["Téma", lesson.topic || ""],
    ].filter(f => f[1])
    // [title, text] cards; a cache from before this page has none of these.
    readonly property var notes: (lesson.homeworkDue || []).map(text => ["Házi erre az órára", text])
        .concat(lesson.homeworkGiven ? [["Ezen az órán feladott házi", lesson.homeworkGiven]] : [])
        .concat(lesson.exam ? [["Számonkérés", lesson.exam]] : [])

    PillButton {
        id: backButton
        anchors { left: parent.left; top: parent.top }
        width: 220; height: 88
        label: "‹ Vissza"
        onClicked: page.back()
    }

    Column {
        anchors { left: parent.left; right: parent.right; top: backButton.bottom; topMargin: 24 }
        spacing: 22

        Label {
            width: parent.width
            elide: Text.ElideRight
            text: page.lesson.subject || ""
            font.pixelSize: 60
            font.weight: Font.Bold
            font.strikeout: page.cancelled
        }
        Label {
            width: parent.width
            wrapMode: Text.WordWrap
            text: page.day.date ? page.lesson.number + ". óra · " + page.lesson.start + "–" + page.lesson.end + " · "
                                  + page.day.label + ", " + Dates.short(page.day.date) : ""
            font.pixelSize: 36
        }
        Column {
            width: parent.width
            spacing: 12
            Repeater {
                model: page.facts
                Row {
                    width: parent.width
                    Label {
                        width: 220
                        text: modelData[0]
                        font.pixelSize: 34
                        font.weight: Font.DemiBold
                    }
                    Label {
                        width: parent.width - 220
                        wrapMode: Text.WordWrap
                        maximumLineCount: 3
                        elide: Text.ElideRight
                        text: modelData[1]
                        font.pixelSize: 34
                    }
                }
            }
        }
        Label {
            visible: page.notes.length === 0
            text: "Ehhez az órához nincs házi vagy számonkérés."
            font.pixelSize: 32
        }
        Repeater {
            model: page.notes
            Rectangle {
                width: parent.width
                height: noteText.y + noteText.height + 26
                radius: 28
                border { width: modelData[0] === "Számonkérés" ? 6 : 3; color: "black" }
                Label {
                    id: noteTitle
                    anchors { left: parent.left; leftMargin: 30; top: parent.top; topMargin: 22 }
                    text: modelData[0]
                    font.pixelSize: 32
                    font.weight: Font.DemiBold
                }
                Label {
                    id: noteText
                    anchors { left: parent.left; leftMargin: 30; right: parent.right; rightMargin: 30; top: noteTitle.bottom; topMargin: 10 }
                    wrapMode: Text.WordWrap
                    maximumLineCount: 6
                    elide: Text.ElideRight
                    text: modelData[1]
                    font.pixelSize: 34
                    lineHeight: 1.2
                }
            }
        }
    }
}
