export type Point = { x: number; y: number };
export type ShapeTool = 'rectangle' | 'arrow';
export type ShapeAnnotation = { kind: ShapeTool; from: Point; to: Point };
export type Annotation = ShapeAnnotation | { kind: 'text'; at: Point; text: string };

export function drawAnnotation(ctx: CanvasRenderingContext2D, mark: Annotation) {
  ctx.lineWidth = 3;
  ctx.lineCap = 'round';
  ctx.lineJoin = 'round';
  ctx.strokeStyle = '#ff453a';
  ctx.fillStyle = ctx.strokeStyle;
  if (mark.kind === 'text') {
    ctx.font = '600 22px "Segoe UI", "Microsoft YaHei UI", sans-serif';
    ctx.textBaseline = 'top';
    ctx.fillText(mark.text, mark.at.x, mark.at.y + 2);
    return;
  }
  const { from, to } = mark;
  if (mark.kind === 'rectangle') {
    ctx.strokeRect(from.x, from.y, to.x - from.x, to.y - from.y);
    return;
  }
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  const length = Math.hypot(dx, dy);
  if (length === 0) return;
  const head = Math.min(15, length * 0.45);
  const back = { x: to.x - dx / length * head, y: to.y - dy / length * head };
  const wing = { x: -dy / length * head * 0.48, y: dx / length * head * 0.48 };
  ctx.beginPath();
  ctx.moveTo(from.x, from.y);
  ctx.lineTo(back.x, back.y);
  ctx.stroke();
  ctx.beginPath();
  ctx.moveTo(to.x, to.y);
  ctx.lineTo(back.x + wing.x, back.y + wing.y);
  ctx.lineTo(back.x - wing.x, back.y - wing.y);
  ctx.closePath();
  ctx.fill();
}
