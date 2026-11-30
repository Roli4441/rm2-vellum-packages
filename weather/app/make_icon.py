"""Draw app/icon.png (256x256): a bold outlined sun half behind a cloud."""

import math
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

# Sun with rays, top right.
sun = QPointF(160, 92)
p.drawEllipse(sun, 44, 44)
for i in range(8):
    a = math.radians(i * 45)
    p.drawLine(QPointF(sun.x() + 64 * math.cos(a), sun.y() + 64 * math.sin(a)),
               QPointF(sun.x() + 84 * math.cos(a), sun.y() + 84 * math.sin(a)))

# Cloud in front, filled white so it covers the sun.
cloud = QPainterPath()
cloud.moveTo(52, 214)
cloud.arcTo(QRectF(22, 150, 64, 64), 270, -180)
cloud.arcTo(QRectF(62, 106, 100, 100), 180, -150)
cloud.arcTo(QRectF(140, 140, 74, 74), 90, -180)
cloud.closeSubpath()
p.setBrush(QColor("white"))
p.drawPath(cloud)
p.end()

out = pathlib.Path(__file__).with_name("icon.png")
img.save(str(out))
print(f"saved {out}")
