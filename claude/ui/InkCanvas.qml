import QtQuick 2.5

// Handwriting. Each stroke is a flat [x, y, x, y, ...] list; only the newest
// segments are drawn on a move, so the pen keeps up on e-ink.
Canvas {
    id: canvas
    property var strokes: []
    property int count: 0 // strokes.length, which QML can't watch
    signal strokeFinished

    property var pending: [] // segments not drawn yet: [x1, y1, x2, y2]
    property bool redrawAll: true

    function load(list) {
        strokes = list || []
        count = strokes.length
        pending = []
        redrawAll = true
        requestPaint()
    }
    function clear() {
        load([])
    }

    renderStrategy: Canvas.Immediate
    onWidthChanged: { redrawAll = true; requestPaint() }
    onHeightChanged: { redrawAll = true; requestPaint() }

    onPaint: {
        const ctx = getContext("2d")
        ctx.lineCap = "round"
        ctx.lineJoin = "round"
        ctx.lineWidth = 4
        ctx.strokeStyle = "black"
        if (redrawAll) {
            // White, not transparent: Claude sees the PNG as it is.
            ctx.fillStyle = "white"
            ctx.fillRect(0, 0, width, height)
            for (const s of strokes) {
                if (s.length < 2)
                    continue
                ctx.beginPath()
                ctx.moveTo(s[0], s[1])
                if (s.length === 2)
                    ctx.lineTo(s[0] + 0.5, s[1])
                for (let i = 2; i < s.length; i += 2)
                    ctx.lineTo(s[i], s[i + 1])
                ctx.stroke()
            }
            redrawAll = false
            pending = []
            return
        }
        ctx.beginPath()
        for (const seg of pending) {
            ctx.moveTo(seg[0], seg[1])
            ctx.lineTo(seg[2], seg[3])
        }
        ctx.stroke()
        pending = []
    }

    function begin(x, y) {
        strokes.push([Math.round(x), Math.round(y)])
        pending.push([x, y, x + 0.5, y])
        requestPaint()
    }
    function extend(x, y) {
        const s = strokes[strokes.length - 1]
        x = Math.round(x)
        y = Math.round(y)
        const lx = s[s.length - 2], ly = s[s.length - 1]
        if (Math.abs(x - lx) + Math.abs(y - ly) < 2)
            return
        s.push(x, y)
        pending.push([lx, ly, x, y])
        requestPaint()
    }
    function end() {
        count = strokes.length
        strokeFinished()
    }

    MouseArea {
        anchors.fill: parent
        property bool down: false
        onPressed: mouse => {
            down = true
            canvas.begin(mouse.x, mouse.y)
        }
        onPositionChanged: mouse => {
            if (down)
                canvas.extend(mouse.x, mouse.y)
        }
        onReleased: {
            down = false
            canvas.end()
        }
    }
}
