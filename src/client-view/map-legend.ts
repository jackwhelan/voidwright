/** What the signs on the star map mean, drawn as the map draws them. */
const SIGNS: [string, string][] = [
  ['<circle cx="12" cy="12" r="4" fill="#ffd27a"/><circle cx="12" cy="12" r="9" stroke="#4cc9c0" stroke-width="2"/>', 'You are here'],
  ['<circle cx="12" cy="12" r="10" stroke="#4cc9c0" stroke-width="1.6"/>', 'How far you can jump'],
  ['<circle cx="12" cy="12" r="10" stroke="#e5a445" stroke-dasharray="4 3" stroke-width="1.6"/>', 'How far your scanner reaches'],
  ['<circle cx="12" cy="12" r="3.5" fill="#ffd27a"/><path d="M12 2l10 10-10 10L2 12z" stroke="#5de0d6" stroke-width="1.6"/>', 'Jump relay. Relays reach far for little fuel'],
  ['<path d="M1 12h22" stroke="#5de0d6" stroke-width="2" stroke-dasharray="5 3"/>', 'Two relays that are linked'],
  ['<circle cx="12" cy="12" r="3" fill="#ffd27a"/><circle cx="12" cy="12" r="8.5" stroke="#f2cc8f" stroke-dasharray="2.5 2.5" stroke-width="1.6"/>', '8 planets or more. The number after a name counts planets'],
  ['<circle cx="12" cy="12" r="4.5" fill="#e5a445"/>', 'Your outpost. Green for a colony'],
  ['<path d="M6 3h11v18l-5.5-5L6 21z" fill="#f2cc8f"/>', 'Your bookmark'],
  ['<path d="M12 2l1.8 13H19v4H5v-4h5.200z" fill="#ffd98a"/>', 'A monument'],
  ['<path d="M12 3l9 8h-3v9H6v-9H3z" fill="#a9c1dc"/>', 'A colony run by others, which buys supplies and building goods'],
  ['<path d="M12 3l9 9-9 9-9-9z" stroke="#d9b8ff" stroke-width="2"/>', 'Very rare ore. A dashed circle means it is somewhere inside'],
  ['<path d="M7 12l2.5-4.3h5L17 12l-2.5 4.3h-5z" stroke="#e06fa8" stroke-width="1.8"/><path d="M1.5 12L6.8 3h10.4l5.3 9-5.3 9H6.8z" stroke="#e06fa8" stroke-width="1.4"/>', 'Hive stronghold. A dashed circle means it is somewhere inside'],
  ['<path d="M6 4l3.500 16M11 3l3.500 17M16 4l3 14" stroke="#ff8a5c" stroke-width="2.4"/>', 'A named Hive hunter. A dashed circle means it is somewhere inside'],
  ['<circle cx="6" cy="18" r="4.500" fill="#a8e6ff"/><path d="M9 15L21 3M6 11l6-6M14 18l6-6" stroke="#a8e6ff" stroke-width="1.6"/>', 'A comet, and where it goes next'],
  ['<path d="M12 4v16M5 8l14 8M19 8L5 16" stroke="#a8e6ff" stroke-width="1.8"/>', 'Ice a comet left: more Deuterium and Helion-3'],
  ['<circle cx="12" cy="12" r="5" fill="#ff9f6b"/><circle cx="12" cy="12" r="10" stroke="#ff9f6b" stroke-width="1.6"/>', 'A star that is about to burst. Shield what you have inside the dashed circle'],
  ['<circle cx="12" cy="12" r="3.5" fill="#7c92ac" opacity=".7"/>', 'Not explored yet. Press Scan to add it'],
  ['<circle cx="12" cy="12" r="10" fill="#e0584a" opacity=".45"/>', 'Hazard 2 or more. Amber is milder, and green is safe'],
];

export const mapLegendHtml = (): string => `
  <div class="vw-panel-head"><span class="vw-section-label">What the signs mean</span><button id="btn-legend-close" class="vw-btn vw-btn-ghost" type="button">Close</button></div>
  <ul>${SIGNS.map(([sign, text]) => `<li><svg viewBox="0 0 24 24" width="26" height="26" fill="none" aria-hidden="true">${sign}</svg><span>${text}</span></li>`).join('')}</ul>
  <p class="vw-muted-note">Zoom in to see more names. Hazard says how hard a place wears down your ship, from 0 to 5.</p>`;

/** The "?" on the map. Returns what closes the legend, which answers whether it was open. */
export function bindMapLegend(): () => boolean {
  const button = document.getElementById('btn-map-legend');
  const box = document.getElementById('map-legend');
  const show = (on: boolean) => {
    if (on && box && !box.firstElementChild) {
      box.innerHTML = mapLegendHtml();
      box.querySelector('#btn-legend-close')!.addEventListener('click', () => show(false));
    }
    box?.classList.toggle('hidden', !on);
    button?.setAttribute('aria-expanded', String(on));
  };
  const isOpen = () => box?.classList.contains('hidden') === false;
  button?.addEventListener('click', () => show(!isOpen()));
  return () => {
    const was = isOpen();
    if (was) show(false);
    return was;
  };
}
