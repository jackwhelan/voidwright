import { HULL_LIST, HULLS, MODULES } from '../sim-core/catalog';
import { computeShipStats } from '../sim-core/queries';
import { RULES } from '../sim-core/rules';
import { CORE_SLOTS, fittedParts, flownShip, isStarter, partAt, partsFor, shipWith, withPart } from '../sim-core/ships';
import type { ModuleDef, PartPlace, PlayerState, Ship, SimCommand, SimStateSnapshot } from '../sim-core/types';
import { escapeHtml, pooledCount } from './empire-ui';
import { icon, moduleIcon } from './icons';
import { weaponPower } from './weapon-text';

const CORE_NAMES = { drive: 'Drive', shield: 'Shield', scanner: 'Scanner' } as const;

export const newFittingPlace = (): PartPlace => ({ slot: 'drive', index: 0 });

const placeName = (at: PartPlace): string =>
  at.slot === 'mount' ? `Mount ${at.index + 1}` : at.slot === 'bay' ? `Bay ${at.index + 1}` : CORE_NAMES[at.slot];

const placesOf = (ship: Ship): PartPlace[] => [
  ...CORE_SLOTS.map((slot) => ({ slot, index: 0 })),
  ...ship.mounts.map((_, index) => ({ slot: 'mount' as const, index })),
  ...ship.bays.map((_, index) => ({ slot: 'bay' as const, index })),
];

/** The picked place, or the first one if the ship flown has no such place: it may have fewer than the last one. */
export const resolvePlace = (ship: Ship, picked: PartPlace): PartPlace =>
  placesOf(ship).find((x) => x.slot === picked.slot && x.index === picked.index) ?? newFittingPlace();

/** A ship's name, with its number if the pilot has several of its kind. */
export function shipName(p: PlayerState, ship: Ship): string {
  const same = p.ships.filter((s) => s.chassis === ship.chassis);
  return HULLS[ship.chassis].name + (same.length > 1 ? ` #${same.indexOf(ship) + 1}` : '');
}

/** What an empty place means for the ship. */
function emptyText(ship: Ship, at: PartPlace): string {
  const has = (kind: string) => fittedParts(ship).some((id) => MODULES[id].slot === kind);
  if (at.slot === 'bay') return has('tank') ? 'Empty. Another tank adds all of its fuel.' : `Empty. Your ship has a basic tank for ${MODULES.tank_t1.fuelCapacity} fuel, until you fit one.`;
  if (at.slot !== 'mount') return `Your ship has the free ${MODULES[`${at.slot}_t1`].name}, until you fit something better.`;
  const basic = [!has('weapon') && MODULES.weapon_t1.name, !has('mining') && MODULES.mining_t1.name].filter(Boolean);
  return basic.length > 0 ? `Empty. Your ship works with the free ${basic.join(' and ')}, until you fit your own.` : 'Empty. Another mining laser adds part of its speed.';
}

/** What a part would change here, for the kinds that add up. */
function changeText(snap: SimStateSnapshot, ship: Ship, at: PartPlace, m: ModuleDef): string {
  if (m.slot !== 'mining' && m.slot !== 'tank') return '';
  // An upgrade uses up the module it is made from, which may be in another place on this ship.
  const used = m.from && !snap.player.parts[m.id] && !shipWith(snap.player, m.id, ship.id) && !snap.player.parts[m.from] && partAt(ship, at) !== m.from;
  const slot = m.slot === 'tank' ? 'bay' : 'mount';
  const index = used ? ship[`${slot}s`].indexOf(m.from!) : -1;
  const left = index >= 0 ? withPart(ship, { slot, index }, '') : ship;
  const next = computeShipStats(withPart(left, at, m.id), snap.player.tuning, snap.unlockedResearch);
  return m.slot === 'tank'
    ? `Your ship would hold ${next.maxFuel} fuel. Now ${snap.stats.maxFuel}.`
    : `Your ship would mine ${next.miningYieldPerSec.toFixed(2)} a second. Now ${snap.stats.miningYieldPerSec.toFixed(2)}.`;
}

function partCard(snap: SimStateSnapshot, ship: Ship, at: PartPlace, m: ModuleDef, hasMarket: boolean): string {
  const p = snap.player;
  const fitted = partAt(ship, at) === m.id;
  const spare = p.parts[m.id] ?? 0;
  const other = shipWith(p, m.id, ship.id);
  const from = m.from ? MODULES[m.from] : null;
  const canBuy = hasMarket && p.credits >= m.cost && (!from || (p.ownedModules.includes(from.id) && pooledCount(snap, 'hive_core', true) >= m.cores!));
  const button = (act: string, text: string, kind: string, on = true) =>
    `<button type="button" class="vw-btn vw-btn-xs ${kind}" data-part-act="${act}" data-part-id="${escapeHtml(m.id)}" ${on ? '' : 'disabled'}>${escapeHtml(text)}</button>`;
  const get = m.builtOnly
    ? button('make', 'Make in Workshop', 'vw-btn-amber')
    : button('buy', `${from ? 'Upgrade' : 'Buy & Fit'} · ${m.cost.toLocaleString()} cr`, 'vw-btn-amber', canBuy);
  const action = fitted
    ? button('off', 'Take Off', 'vw-btn-ghost')
    : spare > 0
      ? button('fit', 'Fit', 'vw-btn-accent')
      : other
        ? button('fit', `Move from ${shipName(p, other)}`, 'vw-btn-accent') + get
        : get;
  const change = fitted ? '' : changeText(snap, ship, at, m);
  return `
    <div class="vw-item-card ${fitted ? 'equipped' : ''}">
      <div>
        <div class="vw-item-top"><span class="vw-with-ico vw-item-name">${moduleIcon(m)}${escapeHtml(m.name)}</span><span class="vw-mono-dim">${spare > 0 ? `${spare} spare · ` : ''}T${m.tier}</span></div>
        ${m.weaponType ? `<p class="vw-item-desc">${weaponPower(m)} · range ${m.weaponRange}</p>` : ''}
        <p class="vw-item-desc">${escapeHtml(m.description)}</p>
        ${change ? `<p class="vw-item-desc text-teal">${change}</p>` : ''}
        ${from && !fitted && !spare ? `<p class="vw-item-desc">Made from your ${escapeHtml(from.name)} and ${m.cores} Hive cores. You have ${pooledCount(snap, 'hive_core', true)} here.</p>` : ''}
      </div>
      ${action}
    </div>`;
}

/** The slots of the ship being flown, and the parts for the one that is picked. */
export function renderFittingHtml(snap: SimStateSnapshot, picked: PartPlace, hasMarket: boolean): string {
  const ship = flownShip(snap.player);
  const places = placesOf(ship);
  const at = resolvePlace(ship, picked);
  const tile = (x: PartPlace) => {
    const m = MODULES[partAt(ship, x)];
    const on = x.slot === at.slot && x.index === at.index;
    return `
      <button type="button" class="vw-slot-tile ${on ? 'active' : ''} ${m ? '' : 'empty'}" data-place="${x.slot}" data-place-index="${x.index}" aria-pressed="${on}">
        <span class="vw-mono-dim">${placeName(x)}</span>
        <span class="vw-slot-part">${m ? `${moduleIcon(m)}<span>${escapeHtml(m.name)}</span>` : x.slot === 'mount' || x.slot === 'bay' ? 'Empty' : 'Basic'}</span>
      </button>`;
  };
  const group = (label: string, note: string, of: PartPlace[]) =>
    `<div class="vw-section-label">${label}</div>${note ? `<p class="vw-muted-note">${note}</p>` : ''}<div class="vw-slot-tiles">${of.map(tile).join('')}</div>`;
  const parts = partsFor(ship, at).filter((m) => !isStarter(m.id));
  const gun = at.slot === 'mount' ? ship.mounts.findIndex((id, i) => i !== at.index && MODULES[id]?.slot === 'weapon') : -1;
  const kinds = [...new Set(parts.map((m) => m.slot))];
  const heading = { mining: 'MINING LASERS', weapon: 'WEAPONS' } as Record<string, string>;
  return `
    <div class="vw-slot-group" data-testid="ship-slots">
      ${group('CORE', '', places.filter((x) => x.slot !== 'mount' && x.slot !== 'bay'))}
      ${group('MOUNTS', 'One weapon, and mining lasers. The second laser adds 35% of its speed, the third 20%, a fourth 10%.', places.filter((x) => x.slot === 'mount'))}
      ${group('BAYS', 'Fuel tanks. Their fuel adds up.', places.filter((x) => x.slot === 'bay'))}
    </div>
    <div class="vw-slot-group" data-testid="slot-parts">
      <div class="vw-section-label">${placeName(at).toUpperCase()}</div>
      ${partAt(ship, at) ? '' : `<p class="vw-muted-note">${escapeHtml(emptyText(ship, at))}</p>`}
      ${gun >= 0 ? `<p class="vw-muted-note">A ship uses one weapon, and yours is on mount ${gun + 1}.</p>` : ''}
      ${hasMarket ? '' : '<p class="vw-muted-note">You can fit parts you own here. Buying them needs a market.</p>'}
      ${kinds
        .map(
          (kind) => `
        ${kinds.length > 1 ? `<div class="vw-mono-dim">${heading[kind]}</div>` : ''}
        <div class="vw-slot-row">${parts.filter((m) => m.slot === kind).map((m) => partCard(snap, ship, at, m, hasMarket)).join('')}</div>`,
        )
        .join('')}
    </div>`;
}

export function bindFittingEvents(
  root: HTMLElement,
  shipId: number,
  picked: PartPlace,
  on: { pick: (at: PartPlace) => void; dispatch: (cmd: SimCommand) => void; make: (id: string) => void },
): void {
  root.querySelectorAll<HTMLButtonElement>('[data-place]').forEach((b) =>
    b.addEventListener('click', () => on.pick({ slot: b.dataset.place as PartPlace['slot'], index: Number(b.dataset.placeIndex) })),
  );
  root.querySelectorAll<HTMLButtonElement>('[data-part-act]').forEach((b) =>
    b.addEventListener('click', () => {
      const id = b.dataset.partId!;
      const act = b.dataset.partAct;
      if (act === 'make') on.make(id);
      else if (act === 'buy') on.dispatch({ type: 'BUY_MODULE', moduleId: id, ...picked });
      else on.dispatch({ type: 'FIT_PART', shipId, partId: act === 'off' ? null : id, ...picked });
    }),
  );
}

/** Every ship the pilot owns, and those they can get. */
export function renderHangarHtml(snap: SimStateSnapshot): string {
  const p = snap.player;
  const full = p.ships.length >= RULES.fitting.maxShips;
  // A newer server may know ships that this version does not.
  const own = p.ships.filter((ship) => HULLS[ship.chassis]).map((ship) => {
    const flying = ship.id === p.shipId;
    const hull = flying ? p.hull / snap.stats.maxHull : 1 - (ship.damage ?? 0);
    const parts = fittedParts(ship).map((id) => MODULES[id].name);
    return `
      <div class="vw-item-card ${flying ? 'equipped' : ''}">
        <div>
          <div class="vw-hull-head">
            ${icon(ship.chassis, 'lg')}
            <div>
              <div class="vw-item-top"><span class="vw-item-name">${escapeHtml(shipName(p, ship))}</span><span class="vw-mono-dim">${Math.round(hull * 100)}% hull</span></div>
              <p class="vw-item-desc">${parts.length > 0 ? escapeHtml(parts.join(', ')) : 'Only its basic parts'}</p>
            </div>
          </div>
        </div>
        ${
          flying
            ? '<button type="button" class="vw-btn vw-btn-ghost" disabled>You Fly This</button>'
            : `<button type="button" class="vw-btn vw-btn-accent" data-board="${ship.id}" data-bring="1">Board and Bring My Parts</button>
               <button type="button" class="vw-btn" data-board="${ship.id}">Board As It Is</button>`
        }
      </div>`;
  });
  const shop = HULL_LIST.filter((h) => h.cost > 0).map((h) => {
    const owned = p.ownedHulls.includes(h.id);
    return `
      <div class="vw-item-card">
        <div>
          <div class="vw-hull-head">
            ${icon(h.id, 'lg')}
            <div>
              <div class="vw-item-top"><span class="vw-item-name">${escapeHtml(h.name)}</span><span class="vw-mono-dim">${escapeHtml(h.role)}</span></div>
              <p class="vw-item-desc">${escapeHtml(h.description)}</p>
            </div>
          </div>
          <div class="vw-kv-grid" style="margin-top:8px">
            <div><div class="vw-kv-label">HULL</div>${h.maxHull} HP</div>
            <div><div class="vw-kv-label">CARGO</div>${h.cargoCapacity} m³</div>
            <div><div class="vw-kv-label">SPEED</div>${h.baseSpeed} u/s</div>
            <div><div class="vw-kv-label">JUMP MULT</div>×${h.jumpRangeMult.toFixed(2)}</div>
            <div><div class="vw-kv-label">MOUNTS</div>${h.mounts}</div>
            <div><div class="vw-kv-label">BAYS</div>${h.bays}</div>
          </div>
        </div>
        <button type="button" class="vw-btn vw-btn-amber" data-get-hull="${escapeHtml(h.id)}" ${!h.builtOnly && (full || p.credits < h.cost) ? 'disabled' : ''}>
          ${h.builtOnly ? 'Make in Workshop' : `${owned ? 'Buy Another' : 'Commission'} · ${h.cost.toLocaleString()} cr`}
        </button>
      </div>`;
  });
  return `
    <div class="vw-section-label" style="margin-top:12px">YOUR SHIPS (${p.ships.length} OF ${RULES.fitting.maxShips})</div>
    <p class="vw-muted-note">Each ship keeps its own parts, tuning and damage. If you bring your parts, what is on the other ship becomes spare.</p>
    <div class="vw-grid-2" data-testid="hangar">${own.join('')}</div>
    <div class="vw-section-label" style="margin-top:12px">GET A SHIP</div>
    <p class="vw-muted-note">You board your first ship of a kind at once, with your parts. Another waits in your hangar.</p>
    <div class="vw-grid-2">${shop.join('')}</div>`;
}

export function bindHangarEvents(root: HTMLElement, p: PlayerState, dispatch: (cmd: SimCommand) => void, make: (id: string) => void): void {
  root.querySelectorAll<HTMLButtonElement>('[data-board]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'BOARD_SHIP', shipId: Number(b.dataset.board), bringParts: b.dataset.bring === '1' })),
  );
  root.querySelectorAll<HTMLButtonElement>('[data-get-hull]').forEach((b) =>
    b.addEventListener('click', () => {
      const h = HULLS[b.dataset.getHull as keyof typeof HULLS];
      if (h.builtOnly) make(h.id);
      else dispatch({ type: 'BUY_HULL', hullId: h.id, ...(p.ownedHulls.includes(h.id) ? { another: true } : {}) });
    }),
  );
}
