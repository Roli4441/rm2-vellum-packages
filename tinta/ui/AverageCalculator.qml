import QtQuick 2.5
import "Average.js" as Average

// "What if": grades added here only change the numbers on this page.
Item {
    id: calc
    property var grades: [] // the subject's real grades
    property var extra: []
    property int weight: 100

    readonly property var all: grades.concat(extra)
    readonly property var needed: Average.fivesNeeded(all, 100)

    onVisibleChanged: if (!visible) extra = []

    Column {
        width: parent.width
        spacing: 30

        Row {
            spacing: 24
            Repeater {
                model: [["Most", Average.average(calc.grades), false], ["Ezekkel", Average.average(calc.all), true]]
                Rectangle {
                    width: 300; height: 170
                    radius: 28
                    color: modelData[2] ? "black" : "white"
                    border { width: 3; color: "black" }
                    Column {
                        anchors.centerIn: parent
                        Label {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: Average.format(modelData[1])
                            font.pixelSize: 76
                            font.weight: Font.Bold
                            color: modelData[2] ? "white" : "black"
                        }
                        Label {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: modelData[0]
                            font.pixelSize: 30
                            color: modelData[2] ? "white" : "black"
                        }
                    }
                }
            }
        }
        Label {
            width: parent.width
            wrapMode: Text.WordWrap
            text: calc.needed ? Average.format(calc.needed.target) + " eléréséhez még " + calc.needed.count
                                + " db 100%-os ötös kell."
                : Average.average(calc.all) >= 4.5 ? "4,50 fölött vagy, ez ötös felé áll."
                : "Ebből a tárgyból még nincs olyan jegyed, ami beleszámít az átlagba."
            font.pixelSize: 36
            font.weight: Font.DemiBold
            lineHeight: 1.2
        }

        Label {
            text: "Súly"
            font.pixelSize: 32
        }
        Row {
            spacing: 16
            Repeater {
                model: [50, 100, 200, 300]
                PillButton {
                    width: 200; height: 90
                    fontSize: 36
                    selected: calc.weight === modelData
                    label: modelData + "%"
                    onClicked: calc.weight = modelData
                }
            }
        }
        Label {
            text: "Koppints a jegyre, amit kapnál:"
            font.pixelSize: 32
        }
        Row {
            spacing: 20
            Repeater {
                model: [1, 2, 3, 4, 5]
                PillButton {
                    width: (calc.width - 4 * 20) / 5; height: 150
                    radius: 28
                    fontSize: 72
                    label: modelData
                    onClicked: calc.extra = calc.extra.concat([{ mark: modelData, weight: calc.weight }])
                }
            }
        }

        Label {
            visible: calc.extra.length > 0
            text: "Hozzáadva (koppints rá, ha törölnéd):"
            font.pixelSize: 32
        }
        Flow {
            width: parent.width
            spacing: 14
            Repeater {
                model: calc.extra
                Rectangle {
                    width: 110; height: 96
                    radius: 20
                    border { width: modelData.weight > 100 ? 7 : 3; color: "black" }
                    Column {
                        anchors.centerIn: parent
                        Label {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: modelData.mark
                            font.pixelSize: 44
                            font.weight: Font.Bold
                        }
                        Label {
                            anchors.horizontalCenter: parent.horizontalCenter
                            text: modelData.weight + "%"
                            font.pixelSize: 22
                        }
                    }
                    MouseArea {
                        anchors.fill: parent
                        onClicked: {
                            const next = calc.extra.slice()
                            next.splice(index, 1)
                            calc.extra = next
                        }
                    }
                }
            }
        }
    }
    PillButton {
        anchors { left: parent.left; bottom: parent.bottom }
        visible: calc.extra.length > 0
        width: 360; height: 88
        label: "Mind törlése"
        onClicked: calc.extra = []
    }
}
