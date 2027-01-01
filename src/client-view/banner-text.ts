/** What a system does to a ship that is not made for it, and what helps. */
export function hazardText(level: number, rating: number, damagePerSec: number, hasShield: boolean): string {
  return `Hazard ${level} here, and your ship is made for ${rating}. It loses ${Math.round(damagePerSec)} ${hasShield ? 'shield' : 'hull'} a second. Dock or leave.`;
}
