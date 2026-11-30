import QtQuick 2.5

// Our own keys, Hungarian QWERTZ as on a real keyboard: 0 at the left of the
// number row, ö ü ó, ő ú, é á ű, í, z and y swapped. "Nagy" capitalizes the next
// letter; tapped twice it stays on (caps lock). "?123" switches to symbols.
// Whether the tablet's keyboard reaches an AppLoad app is not known, so apps use
// this one. Nothing on it moves, so it doesn't ghost.
Item {
    id: keyboard
    signal typed(string text)
    signal erased

    property int shift: 0 // 0 off, 1 the next letter, 2 caps lock
    property bool symbols: false
    readonly property bool shifted: shift > 0

    // One key: [label, shifted label, width in keys, action]; action "" types the label.
    function k(t, s, w, action) { return { t: t, s: s === undefined ? t.toUpperCase() : s, w: w || 1, a: action || "" } }
    function keys(text, shifted) {
        var out = []
        for (var i = 0; i < text.length; i++) out.push(k(text[i], shifted ? shifted[i] : undefined))
        return out
    }

    readonly property var letters: [
        keys("0123456789öüó", "§'\"+!%/=()ÖÜÓ"),
        keys("qwertzuiopőú").concat([k("Törlés", "Törlés", 1, "erase")]),
        [k("", "", 0.5, "none")].concat(keys("asdfghjkléáű")),
        [k("Nagy", "Nagy", 1.5, "shift")].concat(keys("íyxcvbnm,.-", "ÍYXCVBNM?:_")),
        [k("?123", "?123", 2, "symbols"), k("@"), k("szóköz", "szóköz", 7, "space"), k(":"), k("?"), k("!")]
    ]
    readonly property var symbolRows: [
        keys("!\"#$%&'()=?+*"),
        keys("_~^`|\\{}[]<>").concat([k("Törlés", "Törlés", 1, "erase")]),
        [k("", "", 0.5, "none")].concat(keys("@€§°;:×÷„”«»")),
        [k("", "", 1.5, "none")].concat(keys("–—…•·äßñç¡¿")),
        [k("abc", "abc", 2, "symbols"), k("@"), k("szóköz", "szóköz", 7, "space"), k("/"), k(".com", ".com"), k("-")]
    ]
    readonly property var rows: symbols ? symbolRows : letters

    readonly property int gap: 10
    readonly property real keyWidth: (width - 12 * gap) / 13
    readonly property real keyHeight: (height - 4 * gap) / 5

    function span(units) {
        return units * keyWidth + (Math.ceil(units) - 1) * gap
    }

    function press(key) {
        if (key.a === "none") return
        if (key.a === "erase") return keyboard.erased()
        if (key.a === "space") return keyboard.typed(" ")
        if (key.a === "shift") {
            shift = (shift + 1) % 3
            return
        }
        if (key.a === "symbols") {
            symbols = !symbols
            shift = 0
            return
        }
        keyboard.typed(shifted && !symbols ? key.s : key.t)
        if (shift === 1) shift = 0
    }

    Column {
        width: parent.width
        spacing: keyboard.gap

        Repeater {
            model: keyboard.rows
            Row {
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: keyboard.gap
                Repeater {
                    model: modelData
                    PillButton {
                        width: keyboard.span(modelData.w); height: keyboard.keyHeight
                        radius: 22
                        // A blank key keeps its place: the row's offset, as on a real keyboard.
                        opacity: modelData.a === "none" ? 0 : 1
                        enabled: modelData.a !== "none"
                        fontSize: modelData.t.length > 1 ? 30 : 40
                        selected: modelData.a === "shift" && keyboard.shift > 0
                        label: modelData.a === "shift" && keyboard.shift === 2 ? "NAGY"
                            : keyboard.shifted && !keyboard.symbols ? modelData.s : modelData.t
                        onClicked: keyboard.press(modelData)
                    }
                }
            }
        }
    }
}
