import { useEffect, useRef, useState, type PointerEvent } from "react";
import { siteName } from "../sites";
import { layout, type Node } from "./layout";
import type { Page } from "./state";

/** Draws pages as dots joined by the links that led to them. The list of pages says the same in words. */
export function PageMap({ pages }: { pages: Page[] }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const map = useRef<ReturnType<typeof layout>>(undefined);
  const frame = useRef(0);
  const latest = useRef(pages);
  latest.current = pages;
  const [near, setNear] = useState<Node>();

  const run = useRef(() => {
    cancelAnimationFrame(frame.current);
    if (!canvas.current || !map.current) return;
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) {
      while (map.current.step());
      draw(canvas.current, map.current.nodes);
      return;
    }
    const tick = () => {
      const moving = map.current!.step();
      draw(canvas.current!, map.current!.nodes);
      if (moving) frame.current = requestAnimationFrame(tick);
    };
    tick();
  });

  useEffect(() => {
    const box = canvas.current!;
    const resized = new ResizeObserver(() => {
      const { clientWidth: width, clientHeight: height } = box;
      if (!width) return;
      box.width = width * devicePixelRatio;
      box.height = height * devicePixelRatio;
      map.current = layout(width, height);
      map.current.set(latest.current);
      run.current();
    });
    resized.observe(box);
    const theme = new MutationObserver(() => run.current());
    theme.observe(document.documentElement, { attributeFilter: ["data-theme"] });
    return () => { resized.disconnect(); theme.disconnect(); cancelAnimationFrame(frame.current); };
  }, []);
  useEffect(() => { map.current?.set(pages); run.current(); }, [pages]);

  const point = (e: PointerEvent) => {
    const at = e.currentTarget.getBoundingClientRect();
    const far = (n: Node) => Math.hypot(n.x - e.clientX + at.left, n.y - e.clientY + at.top);
    const closest = map.current?.nodes.reduce<Node | undefined>((a, b) => (a && far(a) <= far(b) ? a : b), undefined);
    setNear(closest && far(closest) < 18 ? closest : undefined);
  };
  return (
    <div className="map">
      <canvas ref={canvas} role="img" aria-label={`Map of ${pages.length} pages and the links between them. The same pages are in the list.`}
        onPointerMove={point} onPointerDown={point} onPointerLeave={() => setNear(undefined)} />
      {near && <output aria-hidden style={{ insetInlineStart: near.x, insetBlockStart: near.y }}>{near.title}</output>}
    </div>
  );
}

function draw(canvas: HTMLCanvasElement, nodes: Node[]) {
  const c = canvas.getContext("2d");
  if (!c) return;
  const style = getComputedStyle(canvas);
  const color = (name: string) => style.getPropertyValue(name);
  c.setTransform(devicePixelRatio, 0, 0, devicePixelRatio, 0, 0);
  c.clearRect(0, 0, canvas.width, canvas.height);

  c.strokeStyle = color("--leader");
  c.setLineDash([1.5, 3.5]);
  c.lineCap = "round";
  c.lineWidth = 1.5;
  c.beginPath();
  for (const n of nodes) {
    const from = nodes.find((p) => p.url === n.from);
    if (from) { c.moveTo(from.x, from.y); c.lineTo(n.x, n.y); }
  }
  c.stroke();
  c.setLineDash([]);
  c.lineWidth = 2;
  c.strokeStyle = color("--sheet");
  for (const n of nodes) {
    // Start pages are larger.
    c.fillStyle = color("--link");
    c.beginPath();
    c.arc(n.x, n.y, n.from ? 5.5 : 8.5, 0, 2 * Math.PI);
    c.fill();
    c.stroke();
  }
  c.font = `600 17px ${color("--serif")}`;
  c.textAlign = "center";
  c.lineWidth = 5;
  c.lineJoin = "round";
  for (const site of new Set(nodes.map((n) => n.site))) {
    const own = nodes.filter((n) => n.site === site);
    const half = c.measureText(siteName(site)).width / 2 + 6;
    const x = Math.min(canvas.clientWidth - half, Math.max(half, own.reduce((sum, n) => sum + n.x, 0) / own.length));
    const y = Math.max(18, Math.min(...own.map((n) => n.y)) - 15);
    c.strokeText(siteName(site), x, y);
    c.fillStyle = color("--ink");
    c.fillText(siteName(site), x, y);
  }
}
