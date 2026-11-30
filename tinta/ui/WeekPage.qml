import QtQuick 2.5
import "Dates.js" as Dates

// One day of the shown week or of the week after it.
Item {
    id: page
    property var viewData
    signal openLesson(var lesson, var day)
    property bool next: false
    // A cache from before the next week has none: then there is no switch.
    readonly property bool hasNext: !!(viewData.nextWeek && viewData.nextWeek.days && viewData.nextWeek.days.length)
    readonly property var days: next && hasNext ? viewData.nextWeek.days : viewData.days
    readonly property string weekLabel: next && hasNext ? viewData.nextWeek.label : viewData.weekLabel
    function todayIndex() {
        const found = viewData.days.findIndex(day => day.date >= viewData.today)
        return found < 0 ? 0 : found
    }
    property int dayIndex: todayIndex()
    readonly property var day: days[Math.min(dayIndex, days.length - 1)]

    Row {
        id: picker
        width: parent.width
        height: 88
        spacing: 12
        Repeater {
            model: page.days
            PillButton {
                width: (picker.width - 4 * picker.spacing) / page.days.length
                height: picker.height
                label: modelData.label.substring(0, 3)
                selected: index === page.dayIndex
                onClicked: page.dayIndex = index
            }
        }
    }
    Item {
        id: weekLine
        anchors { left: parent.left; right: parent.right; top: picker.bottom; topMargin: 18 }
        height: 72
        Label {
            anchors { left: parent.left; right: weekButton.left; rightMargin: 16; verticalCenter: parent.verticalCenter }
            elide: Text.ElideRight
            text: page.day.label + ", " + Dates.short(page.day.date) + (page.weekLabel ? " · " + page.weekLabel : "")
            font.pixelSize: 36
            font.weight: Font.DemiBold
        }
        PillButton {
            id: weekButton
            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
            width: 340; height: parent.height
            fontSize: 30
            visible: page.hasNext
            label: page.next ? "‹ Előző hét" : "Következő hét ›"
            onClicked: {
                page.next = !page.next
                page.dayIndex = page.next ? 0 : page.todayIndex()
            }
        }
    }
    Column {
        id: lessons
        anchors { left: parent.left; right: parent.right; top: weekLine.bottom; topMargin: 18 }
        spacing: 18
        Label {
            visible: page.day.lessons.length === 0
            text: "Ezen a napon nincs órád."
            font.pixelSize: 40
        }
        Repeater {
            model: page.day.lessons
            LessonRow {
                lesson: modelData
                height: fit(page.height - lessons.y, page.day.lessons.length, lessons.spacing)
                onPicked: page.openLesson(modelData, page.day)
            }
        }
    }
}
