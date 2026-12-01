"""Draw app/icon.png (256x256): a bold outlined speech bubble with three dots."""

import pathlib

from PySide6.QtCore import QPointF, QRectF, Qt
from PySide6.QtGui import QColor, QGuiApplication, QImage, QPainter, QPainterPath, QPen

SIZE = 256
STROKE = 16

app = QGuiApplication([])
img = QImage(SIZE, SIZE, QImage.Format_ARGB32)
img.fill(QColor("white"))
p = QPainter(img)
p.setRenderHint(QPainter.Antialiasing)
p.setPen(QPen(QColor("black"), STROKE, Qt.SolidLine, Qt.RoundCap, Qt.RoundJoin))

bubble = QPainterPath()
bubble.addRoundedRect(QRectF(24, 36, 208, 150), 60, 60)
tail = QPainterPath(QPointF(70, 170))
tail.lineTo(52, 226)
tail.lineTo(120, 184)
p.drawPath(bubble.united(tail))

p.setPen(Qt.NoPen)
p.setBrush(QColor("black"))
for x in (84, 128, 172):
    p.drawEllipse(QPointF(x, 111), 14, 14)
p.end()

out = pathlib.Path(__file__).with_name("icon.png")
img.save(str(out))
print(f"saved {out}")
