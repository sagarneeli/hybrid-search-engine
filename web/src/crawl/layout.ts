import type { Page } from "./state";

export interface Node extends Page { x: number; y: number; vx: number; vy: number }

const gap = 22, edge = 30;

/** A small force layout: links pull, dots push, and each site has its own area. It cools down and stops. */
export function layout(width: number, height: number) {
  const nodes: Node[] = [];
  let heat = 0;
  const clamp = (v: number, most: number) => Math.min(most - edge, Math.max(edge, v));

  function set(pages: Page[]) {
    for (const page of pages.slice(nodes.length)) {
      const parent = nodes.find((n) => n.url === page.from);
      const home = homes().get(page.site) ?? { x: width / 2, y: height / 2 };
      const turn = nodes.length * 2.4; // The golden angle spreads new dots evenly.
      const { x, y } = parent ?? home;
      nodes.push({ ...page, x: clamp(x + 30 * Math.cos(turn), width), y: clamp(y + 30 * Math.sin(turn), height), vx: 0, vy: 0 });
      heat = 1;
    }
  }

  function homes() {
    const names = [...new Set(nodes.map((n) => n.site))].sort();
    return new Map(names.map((name, i) => {
      const turn = (i / names.length) * 2 * Math.PI - Math.PI / 2;
      const far = names.length > 1 ? 0.31 : 0;
      return [name, { x: width * (0.5 + far * Math.cos(turn)), y: height * (0.5 + far * Math.sin(turn)) }];
    }));
  }

  /** Moves every dot a little. Returns false once the map is at rest. */
  function step(): boolean {
    if (heat < 0.02) return false;
    heat *= 0.975;
    const home = homes();
    for (const a of nodes) {
      const h = home.get(a.site)!;
      a.vx += (h.x - a.x) * 0.03 * heat;
      a.vy += (h.y - a.y) * 0.03 * heat;
      const parent = nodes.find((n) => n.url === a.from);
      for (const b of nodes) {
        if (a === b) continue;
        const dx = a.x - b.x, dy = a.y - b.y, d = Math.max(1, Math.hypot(dx, dy));
        const push = (260 * heat) / (d * d) - (b === parent ? (d - 40) * 0.04 * heat : 0);
        a.vx += (dx / d) * push;
        a.vy += (dy / d) * push;
      }
    }
    for (const n of nodes) {
      n.x = clamp(n.x + (n.vx *= 0.7), width);
      n.y = clamp(n.y + (n.vy *= 0.7), height);
    }
    nodes.forEach((a, i) => {
      for (const b of nodes.slice(i + 1)) {
        const dx = b.x - a.x || 0.1, dy = b.y - a.y, d = Math.hypot(dx, dy);
        if (d >= gap) continue;
        const by = (gap - d) / 2 / d;
        a.x = clamp(a.x - dx * by, width); a.y = clamp(a.y - dy * by, height);
        b.x = clamp(b.x + dx * by, width); b.y = clamp(b.y + dy * by, height);
      }
    });
    return true;
  }
  return { nodes, set, step };
}
