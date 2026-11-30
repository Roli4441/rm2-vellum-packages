import QtQuick 2.5
import "Dates.js" as Dates
import "Average.js" as Average

// Subjects with their averages; tapping one opens every grade in it.
Item {
    id: page
    property var viewData
    property string openSubject: ""
    property bool calculating: false // the subject's average calculator instead of its grades
    signal open(string name)

    readonly property var current: {
        const hits = viewData.subjects.filter(s => s.name === openSubject)
        return hits.length ? hits[0] : null
    }

    onOpenSubjectChanged: {
        grades.page = 0
        calculating = false
    }

    Pager {
        anchors.fill: parent
        visible: page.current === null
        items: page.viewData.subjects
        perPage: 8
        rowHeight: 170
        delegate: Item {
            // Delegates live in this file's scope; the row is on the Pager's Loader.
            readonly property var row: parent.row
            anchors.fill: parent

            Rectangle {
                anchors { fill: parent; bottomMargin: 18 }
                radius: 28
                border { width: 3; color: "black" }

                Label {
                    anchors { left: parent.left; leftMargin: 30; right: average.left; rightMargin: 20; top: parent.top; topMargin: 16 }
                    elide: Text.ElideRight
                    text: row.name
                    font.pixelSize: 42
                    font.weight: Font.DemiBold
                }
                Row {
                    anchors { left: parent.left; leftMargin: 30; bottom: parent.bottom; bottomMargin: 16 }
                    spacing: 10
                    Repeater {
                        model: row.grades.filter(g => !g.kind).slice(0, 12)
                        Rectangle {
                            width: Math.max(56, box.implicitWidth + 20); height: 56
                            radius: 14
                            border { width: modelData.weight > 100 ? 5 : 2; color: "black" }
                            Label {
                                id: box
                                anchors.centerIn: parent
                                text: modelData.value.length > 4 ? modelData.value.substring(0, 1) : modelData.value
                                font.pixelSize: modelData.value.length > 2 ? 26 : 34
                                font.weight: modelData.weight > 100 ? Font.Bold : Font.Normal
                            }
                        }
                    }
                }
                Rectangle {
                    id: average
                    anchors { right: parent.right; rightMargin: 26; verticalCenter: parent.verticalCenter }
                    width: 150; height: 96
                    radius: 26
                    color: "black"
                    Label {
                        anchors.centerIn: parent
                        text: Average.format(row.average)
                        font.pixelSize: 44
                        font.weight: Font.Bold
                        color: "white"
                    }
                }
                MouseArea { anchors.fill: parent; onClicked: page.open(row.name) }
            }
        }
    }

    Item {
        anchors.fill: parent
        visible: page.current !== null

        PillButton {
            id: back
            anchors { left: parent.left; top: parent.top }
            width: 220; height: 88
            label: "‹ Vissza"
            onClicked: page.calculating ? page.calculating = false : page.open("")
        }
        PillButton {
            anchors { left: back.right; leftMargin: 20; top: parent.top }
            width: 300; height: 88
            selected: page.calculating
            label: "Átlagszámoló"
            onClicked: page.calculating = !page.calculating
        }
        Rectangle {
            id: subjectAverage
            anchors { right: parent.right; top: parent.top }
            width: 170; height: 88
            radius: 26
            color: "black"
            Label {
                anchors.centerIn: parent
                text: page.current ? Average.format(page.current.average) : ""
                font.pixelSize: 44
                font.weight: Font.Bold
                color: "white"
            }
        }
        Label {
            id: subjectName
            anchors { left: parent.left; right: parent.right; top: back.bottom; topMargin: 24 }
            elide: Text.ElideRight
            text: page.current ? page.current.name : ""
            font.pixelSize: 56
            font.weight: Font.Bold
        }
        Label {
            id: summary
            anchors { left: parent.left; top: subjectName.bottom; topMargin: 6 }
            text: page.current ? page.current.grades.length + " jegy · a vastag keretes jegy többet számít" : ""
            font.pixelSize: 30
        }

        AverageCalculator {
            anchors { left: parent.left; right: parent.right; top: summary.bottom; topMargin: 30; bottom: parent.bottom }
            visible: page.calculating
            grades: page.current ? page.current.grades : []
        }

        Pager {
            id: grades
            anchors { left: parent.left; right: parent.right; top: summary.bottom; topMargin: 30; bottom: parent.bottom }
            visible: !page.calculating
            items: page.current ? page.current.grades : []
            perPage: 5
            rowHeight: 200
            delegate: Item {
                readonly property var row: parent.row
                anchors.fill: parent

                Rectangle {
                    anchors { fill: parent; bottomMargin: 18 }
                    radius: 28
                    border { width: 3; color: "black" }

                    Rectangle {
                        id: mark
                        anchors { left: parent.left; leftMargin: 24; verticalCenter: parent.verticalCenter }
                        width: 128; height: 128
                        radius: 24
                        color: row.kind ? "black" : "white"
                        border { width: row.weight > 100 ? 8 : 3; color: "black" }
                        Label {
                            anchors.centerIn: parent
                            width: parent.width - 12
                            horizontalAlignment: Text.AlignHCenter
                            elide: Text.ElideRight
                            text: row.value
                            font.pixelSize: row.value.length > 3 ? 28 : 64
                            font.weight: Font.Bold
                            color: row.kind ? "white" : "black"
                        }
                    }
                    Column {
                        anchors { left: mark.right; leftMargin: 30; right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter }
                        spacing: 8
                        Label {
                            width: parent.width
                            elide: Text.ElideRight
                            text: [row.kind, row.text !== row.value ? row.text : "", row.topic || row.mode]
                                .filter(t => t).join(" · ")
                            font.pixelSize: 38
                            font.weight: Font.DemiBold
                        }
                        Label {
                            width: parent.width
                            elide: Text.ElideRight
                            text: [row.topic && row.mode ? row.mode : "", row.weight ? "súly: " + row.weight + "%" : ""]
                                .filter(t => t).join(" · ")
                            font.pixelSize: 30
                        }
                        Label {
                            width: parent.width
                            elide: Text.ElideRight
                            text: [Dates.short(row.date), row.teacher,
                                   row.recorded && row.recorded !== row.date ? "beírva: " + Dates.short(row.recorded) : ""]
                                .filter(t => t).join(" · ")
                            font.pixelSize: 30
                        }
                    }
                }
            }
        }
    }
}
