"""Draw app/icon.png (256x256): a bold outlined envelope with an unread dot."""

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

body = QRectF(20, 76, 196, 136)
p.drawRoundedRect(body, 18, 18)

flap = QPainterPath(QPointF(body.left() + 14, body.top() + 14))
flap.lineTo(body.center().x(), body.top() + 86)
flap.lineTo(body.right() - 14, body.top() + 14)
p.drawPath(flap)

# Unread dot with a white ring, so it reads as separate from the envelope edge.
p.setPen(QPen(QColor("white"), 12))
p.setBrush(QColor("black"))
p.drawEllipse(QPointF(body.right() - 6, body.top() + 4), 34, 34)
p.end()

out = pathlib.Path(__file__).with_name("icon.png")
img.save(str(out))
print(f"saved {out}")
