import QtQuick 2.5
import "Dates.js" as Dates

// The day's lessons, and at the bottom whatever special days are coming.
Item {
    id: page
    property var viewData
    signal openLesson(var lesson, var day)

    readonly property var day: {
        const days = viewData.days
        for (let i = 0; i < days.length; i++)
            if (days[i].date >= viewData.today)
                return days[i]
        return days[0]
    }
    // A cache from before the calendar has none.
    readonly property var coming: viewData.calendar || []
    // As many as fit under the lessons, at most three.
    readonly property int comingShown: Math.max(0, Math.min(3, coming.length, Math.floor((height - lessons.height - 110) / 50)))

    Column {
        id: lessons
        width: parent.width
        spacing: 18

        Label {
            text: page.day.label + ", " + Dates.short(page.day.date) + (page.viewData.weekLabel ? " · " + page.viewData.weekLabel : "")
            font.pixelSize: 42
            font.weight: Font.DemiBold
        }
        Label {
            visible: page.day.lessons.length === 0
            text: "Ezen a napon nincs órád."
            font.pixelSize: 40
        }
        Repeater {
            model: page.day.lessons
            LessonRow {
                lesson: modelData
                height: fit(page.height - 72, page.day.lessons.length, lessons.spacing)
                onPicked: page.openLesson(modelData, page.day)
            }
        }
    }

    Column {
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        spacing: 12
        visible: page.comingShown > 0

        InkStroke { width: parent.width * 0.3 }
        Label {
            text: "Közelgő napok"
            font.pixelSize: 36
            font.weight: Font.DemiBold
        }
        Repeater {
            model: page.coming.slice(0, page.comingShown)
            Label {
                width: parent.width
                elide: Text.ElideRight
                text: Dates.span(modelData.from, modelData.to) + " · " + modelData.label + " · "
                      + (modelData.from <= page.viewData.today ? "most" : Dates.until(modelData.from, page.viewData.today))
                font.pixelSize: 32
            }
        }
    }
}
