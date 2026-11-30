"""Draw app/icon.png (256x256): an open book with a code bracket on it."""

import pathlib

from PySide6.QtCore import QPointF, Qt
from PySide6.QtGui import QColor, QGuiApplication, QImage, QPainter, QPainterPath, QPen

SIZE = 256
app = QGuiApplication([])
img = QImage(SIZE, SIZE, QImage.Format_ARGB32)
img.fill(QColor("white"))
p = QPainter(img)
p.setRenderHint(QPainter.Antialiasing)
p.setPen(QPen(QColor("black"), 14, Qt.SolidLine, Qt.RoundCap, Qt.RoundJoin))

# Open book: two pages meeting at the spine.
for side in (-1, 1):
    page = QPainterPath()
    page.moveTo(128, 70)
    page.cubicTo(128 + side * 40, 48, 128 + side * 80, 50, 128 + side * 108, 62)
    page.lineTo(128 + side * 108, 196)
    page.cubicTo(128 + side * 80, 184, 128 + side * 40, 186, 128, 208)
    page.closeSubpath()
    p.drawPath(page)
p.drawLine(QPointF(128, 70), QPointF(128, 208))

# "< >" on the pages.
p.setPen(QPen(QColor("black"), 12, Qt.SolidLine, Qt.RoundCap, Qt.RoundJoin))
p.drawPolyline([QPointF(88, 104), QPointF(62, 128), QPointF(88, 152)])
p.drawPolyline([QPointF(168, 104), QPointF(194, 128), QPointF(168, 152)])
p.end()

out = pathlib.Path(__file__).with_name("icon.png")
img.save(str(out))
print(f"saved {out}")
