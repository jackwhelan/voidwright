/** What must stay readable when names on the star map run into each other. Higher wins. */
export const LABEL_RANK = { here: 100, selected: 95, hovered: 90, danger: 85, find: 80, marked: 75, region: 70, stop: 65, cluster: 60, place: 50, star: 40, ring: 30, unknown: 10 } as const;

export interface MapLabel {
  /** Where its middle goes, in pixels. */
  x: number;
  y: number;
  text: string;
  color: string;
  rank: number;
  /** Another place it may go when the first is taken, such as the other side of a star. */
  orAt?: { x: number; y: number };
}

interface Box {
  left: number;
  right: number;
  top: number;
  bottom: number;
}

const HEIGHT = 15;
const GAP = 3;

/**
 * Which labels fit on the map, and where. The most important go first, and one that would
 * cover another moves to its second place or is left out. What you have chosen is always shown.
 */
export function placeLabels(labels: readonly MapLabel[], widthOf: (text: string) => number): MapLabel[] {
  const taken: Box[] = [];
  const out: MapLabel[] = [];
  // Sorting keeps the order of equals, so names do not flicker from frame to frame.
  for (const l of [...labels].sort((a, b) => b.rank - a.rank)) {
    const half = widthOf(l.text) / 2 + GAP;
    const boxAt = (x: number, y: number): Box => ({ left: x - half, right: x + half, top: y - HEIGHT / 2, bottom: y + HEIGHT / 2 });
    const free = (b: Box) => !taken.some((t) => b.left < t.right && b.right > t.left && b.top < t.bottom && b.bottom > t.top);
    let at = { x: l.x, y: l.y };
    let box = boxAt(at.x, at.y);
    if (!free(box) && l.orAt) {
      const other = boxAt(l.orAt.x, l.orAt.y);
      if (free(other)) [at, box] = [l.orAt, other];
    }
    if (l.rank < LABEL_RANK.hovered && !free(box)) continue;
    taken.push(box);
    out.push({ ...l, ...at });
  }
  return out;
}
