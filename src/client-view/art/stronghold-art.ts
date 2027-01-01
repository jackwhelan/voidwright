import comb from './strongholds/comb.webp';
import combRuin from './strongholds/comb-ruin.webp';
import crown from './strongholds/crown.webp';
import crownRuin from './strongholds/crown-ruin.webp';
import husk from './strongholds/husk.webp';
import huskRuin from './strongholds/husk-ruin.webp';

/** Each look whole, and with all its pylons and hangars gone. scripts/strongholds draws them. */
const FILES = { comb: [comb, combRuin], crown: [crown, crownRuin], husk: [husk, huskRuin] };
/** How far the pictures reach from the middle, in the units of `pylonAt`. */
const REACH = 1.3;
/** How much of the whole picture belongs to a part, in the same units. */
const PART = { pylon: 0.27, hangar: 0.3 };

export type StrongholdLook = keyof typeof FILES;

/** Pictures of strongholds. They are too much work for a phone to draw itself, so they are files, loaded when one is first seen. */
export class StrongholdArt {
  private images = new Map<string, HTMLImageElement>();
  private made: { key: string; canvas: HTMLCanvasElement } | null = null;

  private image(file: string): HTMLImageElement | null {
    let img = this.images.get(file);
    if (!img) {
      img = new Image();
      img.src = file;
      this.images.set(file, img);
    }
    return img.complete && img.naturalWidth > 0 ? img : null;
  }

  /** Draws one at x, y with the parts that still stand. Returns false until its pictures are there. */
  draw(ctx: CanvasRenderingContext2D, look: StrongholdLook, parts: { at: [number, number]; pylon: boolean; stands: boolean }[], x: number, y: number, size: number): boolean {
    const [whole, ruin] = FILES[look].map((f) => this.image(f));
    if (!whole || !ruin) return false;
    const key = `${look}|${parts.map((p) => +p.stands).join('')}`;
    if (this.made?.key !== key) this.made = { key, canvas: this.compose(whole, ruin, parts) };
    const half = size * REACH;
    ctx.drawImage(parts.every((p) => p.stands) ? whole : this.made.canvas, x - half, y - half, half * 2, half * 2);
    return true;
  }

  /** The ruin, with what is around each standing part taken from the whole one. */
  private compose(whole: HTMLImageElement, ruin: HTMLImageElement, parts: { at: [number, number]; pylon: boolean; stands: boolean }[]): HTMLCanvasElement {
    const px = whole.naturalWidth;
    const canvas = this.made?.canvas ?? document.createElement('canvas');
    canvas.width = canvas.height = px;
    const ctx = canvas.getContext('2d')!;
    ctx.drawImage(ruin, 0, 0);
    const piece = document.createElement('canvas');
    const unit = px / 2 / REACH;
    for (const p of parts) {
      if (!p.stands) continue;
      const r = Math.round((p.pylon ? PART.pylon : PART.hangar) * unit);
      const [cx, cy] = p.at.map((v) => Math.round(px / 2 + v * unit));
      piece.width = piece.height = r * 2;
      const soft = piece.getContext('2d')!;
      const mask = soft.createRadialGradient(r, r, r * 0.8, r, r, r);
      mask.addColorStop(0, '#000');
      mask.addColorStop(1, 'transparent');
      soft.fillStyle = mask;
      soft.fillRect(0, 0, r * 2, r * 2);
      // Its place is emptied first, or the ruin would show through around it.
      ctx.globalCompositeOperation = 'destination-out';
      ctx.drawImage(piece, cx - r, cy - r);
      soft.globalCompositeOperation = 'source-in';
      soft.drawImage(whole, r - cx, r - cy);
      ctx.globalCompositeOperation = 'lighter';
      ctx.drawImage(piece, cx - r, cy - r);
      ctx.globalCompositeOperation = 'source-over';
    }
    return canvas;
  }
}
