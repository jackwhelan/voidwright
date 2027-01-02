import { starById } from '../sim-core/galaxy';
import { CRATES, HULL_LIST, HULLS, INSURANCE_POLICIES, MODULES } from '../sim-core/catalog';
import { computeShipStats } from '../sim-core/queries';
import { RULES } from '../sim-core/rules';
import { BAY_SLOTS, CORE_SLOTS, fittedParts, flownShip, hazardRating, isHeavy, isStarter, keepsParts, missingParts, partAt, partsFor, sameLayout, shipWith, withPart } from '../sim-core/ships';
import type { ComputedShipStats, HullId, InsuranceTierId, ModuleDef, PartPlace, PlayerState, Ship, SimCommand, SimStateSnapshot, SlotType } from '../sim-core/types';
import type { Art } from './art/art';
import { lookOf, PART_SPOTS, shipLength, traceShip } from './art/ship-hulls';
import { escapeHtml, pooledCount } from './empire-ui';
import { moduleIcon } from './icons';
import { foldHtml, openRowHtml } from './open-row';
import { renderShipNeedsHtml } from './yard-ui';
import { weaponPower } from './weapon-text';

const CORE_NAMES = { drive: 'Drive', shield: 'Shield', scanner: 'Scanner' } as const;

export interface FittingState {
  /** The slot whose parts are listed. */
  picked: PartPlace | null;
  /** A layout being tried out. Nothing is fitted or paid for until the pilot says so. */
  trial: Ship | null;
  /** A ship in the hangar of the one being flown, instead of that one. */
  shipId?: number;
  /** The part that the guide sent the pilot for. */
  wanted?: string;
}
export const newFittingState = (): FittingState => ({ picked: null, trial: null });

const placeName = (at: PartPlace): string =>
  at.slot === 'mount' ? `Mount ${at.index + 1}` : at.slot === 'bay' ? `Bay ${at.index + 1}` : CORE_NAMES[at.slot];

const placesOf = (ship: Ship): PartPlace[] => [
  ...CORE_SLOTS.map((slot) => ({ slot, index: 0 })),
  ...ship.mounts.map((_, index) => ({ slot: 'mount' as const, index })),
  ...ship.bays.map((_, index) => ({ slot: 'bay' as const, index })),
];

/** Opens the slot for a part that the pilot came for, and suggests that part there. */
export function pickFor(p: PlayerState, state: FittingState, partId: string): void {
  const { slot } = MODULES[partId];
  const ship = flownShip(p);
  const core = CORE_SLOTS.find((x) => x === slot);
  const places = placesOf(ship).filter((x) => (core ? x.slot === core : x.slot === (slot === 'weapon' || slot === 'mining' ? 'mount' : 'bay')));
  state.picked = places.find((x) => MODULES[partAt(ship, x)]?.slot === slot) ?? places.find((x) => !partAt(ship, x)) ?? places[0] ?? null;
  state.trial = null;
  state.wanted = partId;
}

/** A ship's name, with its number if the pilot has several of its kind. */
export function shipName(p: PlayerState, ship: Ship): string {
  const same = p.ships.filter((s) => s.chassis === ship.chassis);
  return HULLS[ship.chassis].name + (same.length > 1 ? ` #${same.indexOf(ship) + 1}` : '');
}

/** What an empty place means for the ship. */
function emptyText(ship: Ship, at: PartPlace): string {
  const has = (kind: string) => fittedParts(ship).some((id) => MODULES[id].slot === kind);
  if (at.slot === 'bay' && HULLS[ship.chassis].builtInFuel) return `Empty. The hull itself holds ${HULLS[ship.chassis].builtInFuel} fuel, and tanks add to that.`;
  if (at.slot === 'bay') return has('tank') ? 'Empty.' : `Empty. Your ship has a basic tank for ${MODULES.tank_t1.fuelCapacity} fuel, until you fit one.`;
  if (at.slot !== 'mount') return `Your ship has the free ${MODULES[`${at.slot}_t1`].name}, until you fit something better.`;
  const basic = [!has('weapon') && MODULES.weapon_t1.name, !has('mining') && !isHeavy(ship.chassis) && MODULES.mining_t1.name].filter(Boolean);
  return basic.length > 0 ? `Empty. Your ship works with the free ${basic.join(' and ')}, until you fit your own.` : 'Empty. Another weapon or mining laser adds part of its strength.';
}

/** What a new pilot looks at first. The rest is behind a fold. */
const FIRST_STATS = ['Jump range', 'Fuel', 'Hold', 'Mining', 'Damage', 'Shield', 'Hull', 'Hazard rating'];

/** Name, value, unit, digits, and whether less is better. */
const STATS: Array<[string, (s: ComputedShipStats) => number, string, number, boolean?]> = [
  ['Jump range', (s) => s.jumpRangeLY, ' LY', 1],
  ['Fuel', (s) => s.maxFuel, '', 0],
  ['Fuel per LY', (s) => s.fuelPerLY, '', 2, true],
  ['Scan range', (s) => s.scanRangeLY, ' LY', 1],
  ['Hazard rating', (s) => s.hazardRating, '', 0],
  ['Shield', (s) => s.maxShield, '', 0],
  ['Shield recharge', (s) => s.shieldRegen, '/s', 1],
  ['Hull', (s) => s.maxHull, '', 0],
  ['Damage', (s) => s.weaponDps, '/s', 0],
  ['Weapon range', (s) => s.weaponRange, '', 0],
  ['Mining', (s) => s.miningYieldPerSec, '/s', 2],
  ['Mining range', (s) => s.miningRange, '', 0],
  ['Hold', (s) => s.cargoCapacity, ' m³', 0],
  ['Speed', (s) => s.maxSpeed, '', 0],
  ['Turning', (s) => s.turnRate, '', 1],
];

export interface StatChange {
  name: string;
  was: string;
  now: string;
  /** 0 if it stays the same. */
  way: -1 | 0 | 1;
}

/** A ship's numbers beside those of another layout. */
export function statChanges(was: ComputedShipStats, now: ComputedShipStats): StatChange[] {
  return STATS.map(([name, read, unit, digits, less]) => {
    const text = (s: ComputedShipStats) => read(s).toFixed(digits) + unit;
    return { name, was: text(was), now: text(now), way: text(was) === text(now) ? 0 : read(now) > read(was) !== !!less ? 1 : -1 };
  });
}

const statsWith = (snap: SimStateSnapshot, ship: Ship) => computeShipStats(ship, snap.player.tuning, snap.unlockedResearch);

/** The layout on trial, if it still differs from the ship that is flown. */
function trialOf(state: FittingState, ship: Ship): Ship | null {
  const t = state.trial;
  return t && t.id === ship.id && t.chassis === ship.chassis && !sameLayout(t, ship) ? t : null;
}

/** Forgets a tried layout that is now fitted, or was for another ship, and a picked slot that this ship lacks. Call it before drawing. */
export function settleTrial(p: PlayerState, state: FittingState): void {
  const ship = flownShip(p);
  state.trial = trialOf(state, ship);
  state.picked = placesOf(ship).find((x) => x.slot === state.picked?.slot && x.index === state.picked.index) ?? null;
}

/** The ship with a part in a place. An upgrade uses up the module it is made from, which may be in another place on it. */
function withNew(p: PlayerState, ship: Ship, at: PartPlace, m: ModuleDef): Ship {
  const used = m.from && !p.parts[m.id] && !shipWith(p, m.id, ship.id) && !p.parts[m.from];
  const old = used && partAt(ship, at) !== m.from ? placesOf(ship).find((x) => partAt(ship, x) === m.from) : undefined;
  return withPart(old ? withPart(ship, old, '') : ship, at, m.id);
}

/** The spares that are left while a layout is tried, with what it takes off the ship. */
function partsLeft(p: PlayerState, real: Ship, trial: Ship): Record<string, number> {
  const left: Record<string, number> = { ...p.parts };
  for (const id of fittedParts(real)) left[id] = (left[id] ?? 0) + 1;
  for (const id of fittedParts(trial)) if (left[id]) left[id]--;
  return left;
}

const isSold = (m: ModuleDef) => !m.builtOnly && !m.from;

/** What to put in the bays of each ship, the most useful first. */
const BAY_PLANS: Record<HullId, SlotType[]> = {
  vesper: ['tank', 'thrusters'],
  kestrel: ['tank', 'hold', 'hold', 'hold', 'armour'],
  aegis: ['tank', 'armour', 'booster'],
  meridian: ['tank', 'tank', 'booster', 'hold', 'thrusters'],
  freighter: ['tank', 'hold', 'hold', 'hold', 'hold', 'thrusters', 'hold', 'armour'],
  halberd: ['armour', 'booster', 'thrusters', 'armour', 'booster'],
  auger: ['hold', 'hold', 'hold', 'thrusters', 'hold', 'booster'],
  rampart: ['armour', 'booster', 'armour', 'booster', 'tank', 'armour'],
  caravan: ['hold', 'hold', 'tank', 'armour', 'hold', 'hold', 'booster', 'hold', 'tank', 'hold'],
  monolith: ['armour', 'booster', 'armour', 'booster', 'tank', 'armour', 'booster', 'armour'],
  haven: ['armour', 'hold', 'booster', 'tank', 'hold', 'armour', 'booster', 'hold', 'tank', 'hold', 'armour', 'booster'],
  leviathan: ['armour', 'booster', 'hold', 'tank', 'armour', 'booster', 'armour', 'booster', 'armour', 'booster', 'tank', 'hold', 'armour', 'booster'],
};

/** A part worth having in an empty slot: the best spare, or else the best one sold. */
export function suggestedPart(p: PlayerState, ship: Ship, at: PartPlace, hasMarket: boolean): string | null {
  if (partAt(ship, at)) return null;
  const has = (kind: string) => fittedParts(ship).some((id) => MODULES[id].slot === kind);
  const hull = HULLS[ship.chassis];
  let parts = partsFor(at, ship.chassis).filter((m) => !isStarter(m.id));
  if (at.slot === 'mount') {
    // One of each first, then more of what the ship is good at. Another weapon is of the type it has.
    const [first, second] = hull.heavy ? ['weapon', 'weapon'] : hull.miningSpeedMult > hull.weaponDamageMult ? ['mining', 'weapon'] : ['weapon', 'mining'];
    const kind = !has(first) ? first : !has(second) ? second : hull.weaponDamageMult > hull.miningSpeedMult ? 'weapon' : 'mining';
    const type = ship.mounts.map((id) => MODULES[id]?.weaponType).find(Boolean) ?? 'autocannon';
    parts = parts.filter((m) => m.slot === kind && (!m.weaponType || m.weaponType === type || (!has('weapon') && p.parts[m.id])));
  }
  if (at.slot === 'bay') {
    const left = [...BAY_PLANS[ship.chassis]];
    for (const id of ship.bays) if (left.includes(MODULES[id]?.slot)) left.splice(left.indexOf(MODULES[id].slot), 1);
    parts = parts.filter((m) => m.slot === left[0]);
  }
  // A spare ward that lets the ship go where it could not is worth more than anything else.
  const warded = ship.bays.some((id) => MODULES[id]?.slot === 'ward');
  const ward = at.slot === 'bay' && !warded ? partsFor(at, ship.chassis).filter((m) => m.slot === 'ward' && p.parts[m.id] && hazardRating(withPart(ship, at, m.id)) > hazardRating(ship)) : [];
  if (ward.length > 0) return ward.sort((a, b) => b.tier - a.tier)[0].id;
  const best = (of: ModuleDef[]) => of.sort((a, b) => b.tier - a.tier)[0]?.id ?? null;
  return best(parts.filter((m) => p.parts[m.id])) ?? (hasMarket ? best(parts.filter((m) => isSold(m))) : null);
}

function partCard(snap: SimStateSnapshot, ship: Ship, trying: boolean, at: PartPlace, m: ModuleDef, hasMarket: boolean, suggested: boolean, canMake: boolean): string {
  const p = snap.player;
  const fitted = partAt(ship, at) === m.id;
  const spare = p.parts[m.id] ?? 0;
  const other = shipWith(p, m.id, ship.id);
  const from = m.from ? MODULES[m.from] : null;
  const canBuy = hasMarket && p.credits >= m.cost && (!from || (p.ownedModules.includes(from.id) && pooledCount(snap, 'hive_core', true) >= m.cores!));
  const button = (act: string, text: string, kind: string, on = true) =>
    `<button type="button" class="vw-btn vw-btn-xs ${kind}" data-part-act="${act}" data-part-id="${escapeHtml(m.id)}" ${on ? '' : 'disabled'}>${escapeHtml(text)}</button>`;
  const tryIt = button('try', 'Try it', 'vw-btn-ghost');
  const get = m.builtOnly
    ? canMake ? button('make', 'Make in the workshop', 'vw-btn-amber') : ''
    : button('buy', `${from ? 'Upgrade' : 'Buy and fit'} · ${m.cost.toLocaleString()} cr`, 'vw-btn-amber', canBuy);
  const actions = fitted
    ? button(trying ? 'try-off' : 'off', 'Take off', 'vw-btn-ghost')
    : trying
      ? button('try', 'Try it', 'vw-btn-accent')
      : spare > 0
        ? button('fit', 'Fit', 'vw-btn-accent') + tryIt
        : other
          ? button('fit', `Move from ${shipName(p, other)}`, 'vw-btn-accent') + get + tryIt
          : get + tryIt;
  const changes = fitted ? [] : statChanges(statsWith(snap, ship), statsWith(snap, trying ? withPart(ship, at, m.id) : withNew(p, ship, at, m))).filter((c) => c.way);
  return `
    <div class="vw-item-card ${fitted ? 'equipped' : ''}" data-part-card="${escapeHtml(m.id)}">
      <div>
        <div class="vw-item-top"><span class="vw-with-ico vw-item-name">${moduleIcon(m)}${escapeHtml(m.name)}</span><span class="vw-mono-dim">${spare > 0 ? `${spare} spare · ` : ''}Tier ${m.tier}</span></div>
        ${suggested ? '<p class="vw-item-desc"><strong class="text-teal">Suggested for this slot</strong></p>' : ''}
        ${m.weaponType ? `<p class="vw-item-desc">${weaponPower(m)} · range ${m.weaponRange}</p>` : ''}
        <p class="vw-item-desc">${escapeHtml(m.description)}</p>
        ${changes.length > 0 ? `<div class="vw-stat-changes">${changes.map((c) => `<span>${c.name} ${c.was} → <strong class="${c.way > 0 ? 'text-success' : 'text-danger'}">${c.now}</strong></span>`).join('')}</div>` : fitted ? '' : '<p class="vw-item-desc">Changes nothing on this ship.</p>'}
        ${from && !fitted && !spare ? `<p class="vw-item-desc">Made from your ${escapeHtml(from.name)} and ${m.cores} Hive cores. You have ${pooledCount(snap, 'hive_core', true)} here.</p>` : ''}
      </div>
      <div class="vw-part-actions">${actions}</div>
    </div>`;
}

/** The way to a part made from another. It is fitted at once, as an upgrade can't be a spare. */
function upgradeHtml(snap: SimStateSnapshot, m: ModuleDef, hasMarket: boolean): string {
  const from = MODULES[m.from!];
  const cores = pooledCount(snap, 'hive_core', true);
  const text = !snap.player.ownedModules.includes(from.id)
    ? `Needs a ${from.name}`
    : cores < m.cores!
      ? `Needs ${m.cores} Hive cores, you have ${cores}`
      : !hasMarket
        ? 'Needs a market'
        : null;
  if (text) return `<span class="vw-mono-dim">${escapeHtml(text)}</span>`;
  return `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-part-act="upgrade" data-part-id="${escapeHtml(m.id)}" ${snap.player.credits < m.cost ? 'disabled' : ''}>Upgrade now · ${m.cost.toLocaleString()} cr, ${m.cores} cores</button>`;
}

/** What is being tried, what it still takes, and the way out. */
function trialHtml(snap: SimStateSnapshot, trial: Ship, hasMarket: boolean, canMake: boolean): string {
  const p = snap.player;
  const missing = Object.entries(missingParts(p, trial)).map(([id, n]) => ({ m: MODULES[id], n }));
  const cost = missing.reduce((sum, { m, n }) => sum + (isSold(m) ? m.cost * n : 0), 0);
  const unsold = missing.some(({ m }) => !isSold(m));
  const moved = p.ships.filter((s) => s.id !== trial.id && !keepsParts(p, s)).flatMap((s) => fittedParts(s).map((id) => ({ id, s })));
  // Spares go first, then what is on other ships.
  const own = fittedParts(flownShip(p));
  const taken: string[] = [];
  const left: Record<string, number> = { ...p.parts };
  for (const id of own) left[id] = (left[id] ?? 0) + 1;
  for (const id of fittedParts(trial)) {
    if (left[id]) left[id]--;
    else {
      const i = moved.findIndex((x) => x.id === id);
      if (i >= 0) taken.push(`${MODULES[id].name} from your ${shipName(p, moved.splice(i, 1)[0].s)}`);
    }
  }
  const rows = missing.map(({ m, n }) => {
    const crate = CRATES.get(m.id);
    const packed = crate ? pooledCount(snap, crate, true) : 0;
    const how = isSold(m)
      ? `<span class="vw-mono-dim">${(m.cost * n).toLocaleString()} cr</span>`
      : m.from
        ? upgradeHtml(snap, m, hasMarket)
        : !canMake ? '<span class="vw-mono-dim">Made in a workshop</span>' : `<button type="button" class="vw-btn vw-btn-xs vw-btn-amber" data-part-act="make" data-part-id="${escapeHtml(m.id)}">${packed > 0 ? 'Unpack it' : 'Make in the workshop'}</button>`;
    return `<div class="vw-list-row"><span class="vw-with-ico">${moduleIcon(m)}${n > 1 ? `${n} × ` : ''}${escapeHtml(m.name)}</span>${how}</div>`;
  });
  const problem = unsold ? 'Some parts are not sold' : cost > 0 && !hasMarket ? 'Buying needs a market' : p.credits < cost ? 'Not enough credits' : null;
  return `
    <div class="vw-card vw-trial" data-testid="trial">
      <div class="vw-card-title">Trying a layout</div>
      <p class="vw-muted-note">Nothing is fitted or paid for yet.${taken.length > 0 ? ` Takes your ${escapeHtml(taken.join(', '))}.` : ''}</p>
      ${rows.length > 0 ? `<div class="vw-sub-head">Still missing</div>${rows.join('')}` : ''}
      <div class="vw-btn-row">
        <button type="button" class="vw-btn vw-btn-accent" data-trial="fit" ${problem ? 'disabled' : ''}>${problem ?? (cost > 0 ? `Buy and fit all · ${cost.toLocaleString()} cr` : 'Fit all')}</button>
        <button type="button" class="vw-btn vw-btn-ghost" data-trial="stop">Stop trying</button>
      </div>
    </div>`;
}

/** The layouts saved for this kind of ship, and a way to save the one that is shown. */
function buildsHtml(snap: SimStateSnapshot, real: Ship, ship: Ship): string {
  const p = snap.player;
  const { maxBuilds, maxBuildName } = RULES.fitting;
  const builds = (p.builds ?? []).filter((b) => b.chassis === real.chassis);
  const shown = builds.find((b) => sameLayout(b, ship));
  const rows = builds.map((b) => {
    const at = p.builds!.indexOf(b);
    const count = (ships: Ship[]) => Object.values(missingParts({ ...p, ships }, b)).reduce((sum, n) => sum + n, 0);
    const missing = count(p.ships);
    const note = missing > 0 ? `${missing} ${missing === 1 ? 'part' : 'parts'} missing` : count([real]) > 0 ? 'Needs parts from your other ships' : '';
    const use = sameLayout(b, real)
      ? '<span class="vw-mono-dim">Fitted</span>'
      : note
        ? `<span class="vw-mono-dim">${note}</span><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-build="try" data-build-at="${at}">Try it</button>`
        : `<button type="button" class="vw-btn vw-btn-xs vw-btn-accent" data-build="fit" data-build-at="${at}">Fit</button><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-build="try" data-build-at="${at}">Try it</button>`;
    return `<div class="vw-list-row" data-testid="build"><span>${escapeHtml(b.name)}</span><span class="vw-btn-row" style="align-items:center">${use}<button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-build="delete" data-build-at="${at}" aria-label="Delete ${escapeHtml(b.name)}">Delete</button></span></div>`;
  });
  const save = shown
    ? ''
    : `<form class="vw-btn-row" data-build-save><input id="build-name" class="vw-input" maxlength="${maxBuildName}" placeholder="Name" aria-label="Name of the build" autocomplete="off" required /><button type="submit" class="vw-btn vw-btn-ghost">Save this layout</button></form>${builds.length >= maxBuilds ? '<p class="vw-muted-note">All places are taken. Use the name of one of these to replace it.</p>' : ''}`;
  return `<div data-testid="builds">${foldHtml('builds', 'Saved builds', `
      ${builds.length === 0 ? `<p class="vw-muted-note">Save this layout to fit it again with one tap. Each build is for one kind of ship, here the ${escapeHtml(HULLS[real.chassis].name)}.</p>` : rows.join('')}
      ${save}`, { end: `${builds.length} of ${maxBuilds}` })}</div>`;
}

/** Layout pixels to one unit of the ship's shape. At this size no two slots touch. */
export const YARD_SCALE = 150;
/** How far the picture reaches from the ship's middle, in the same units. */
export const YARD_REACH = 1.55;

export const spotOf = (ship: Pick<Ship, 'chassis'>, at: PartPlace): [number, number] => {
  const spots = PART_SPOTS[ship.chassis];
  return at.slot === 'mount' ? spots.mounts[at.index] : at.slot === 'bay' ? spots.bays[at.index] : spots[at.slot];
};

/** The ship from above, bow up, with a button on every slot. */
function yardHtml(ship: Ship, real: Ship, at: PartPlace | null): string {
  const [ahead, behind] = shipLength(ship.chassis).map((x) => x + 0.24);
  const buttons = placesOf(ship).map((x) => {
    const m = MODULES[partAt(ship, x)];
    const [bow, side] = spotOf(ship, x);
    const on = x.slot === at?.slot && x.index === at.index;
    const state = `${on ? 'active' : ''} ${m ? '' : 'empty'} ${partAt(ship, x) === partAt(real, x) ? '' : 'trying'}`;
    const label = `${placeName(x)}: ${m ? m.name : x.slot === 'mount' || x.slot === 'bay' ? 'empty' : 'basic'}`;
    const face = m ? `${moduleIcon(m)}<em>${m.tier}</em>` : x.slot === 'mount' || x.slot === 'bay' ? '<b>+</b>' : moduleIcon(MODULES[`${x.slot}_t1`]);
    return `<button type="button" class="vw-yard-slot vw-yard-${x.slot === 'mount' || x.slot === 'bay' ? x.slot : 'core'} ${state}" style="left:calc(50% + ${Math.round(side * YARD_SCALE)}px);top:${Math.round((ahead - bow) * YARD_SCALE)}px" data-place="${x.slot}" data-place-index="${x.index}" aria-pressed="${on}" aria-label="${escapeHtml(label)}" title="${escapeHtml(label)}">${face}</button>`;
  });
  return `
    <div class="vw-yard" data-testid="ship-slots" style="height:${Math.round((ahead + behind) * YARD_SCALE)}px">
      <canvas data-yard="${ship.chassis}" data-look="${lookOf(ship)}" style="top:${Math.round((ahead - YARD_REACH) * YARD_SCALE)}px;height:${YARD_REACH * 2 * YARD_SCALE}px" width="1024" height="1024" aria-hidden="true"></canvas>
      ${buttons.join('')}
    </div>
    <div class="vw-yard-key" aria-hidden="true"><span class="vw-yard-core">Core</span><span class="vw-yard-mount">Mount</span><span class="vw-yard-bay">Bay</span></div>`;
}

function partsHtml(all: SimStateSnapshot, ship: Ship, trying: boolean, at: PartPlace, hasMarket: boolean, canMake: boolean, wanted?: string): string {
  const p = trying ? { ...all.player, parts: partsLeft(all.player, flownShip(all.player), ship) } : all.player;
  const snap = { ...all, player: p };
  const needed = wanted && !fittedParts(ship).includes(wanted) && partsFor(at, ship.chassis).some((m) => m.id === wanted);
  const suggested = needed ? wanted : suggestedPart(p, ship, at, hasMarket);
  const parts = partsFor(at, ship.chassis)
    .filter((m) => !isStarter(m.id))
    .sort((a, b) => (at.slot === 'bay' ? BAY_SLOTS.indexOf(a.slot) - BAY_SLOTS.indexOf(b.slot) : 0));
  const isYours = (m: ModuleDef) => partAt(ship, at) === m.id || !!p.parts[m.id] || !!shipWith(p, m.id, ship.id);
  const groups: Array<[string, ModuleDef[]]> = [
    ['Yours', parts.filter(isYours)],
    ['Sold here', parts.filter((m) => !isYours(m) && isSold(m))],
    ['Made by pilots', parts.filter((m) => !isYours(m) && !isSold(m))],
  ];
  if (!hasMarket) groups[1][0] = 'Sold at markets';
  for (const [, of] of groups) of.sort((a, b) => Number(b.id === suggested) - Number(a.id === suggested));
  return `
    <div class="vw-yard-sheet" data-testid="slot-parts" role="group" aria-label="${placeName(at)}">
      <div class="vw-yard-sheet-head"><strong>${placeName(at)}</strong><button type="button" class="vw-btn vw-btn-xs vw-btn-ghost" data-yard-close>Close</button></div>
      <div class="vw-yard-sheet-body">
        ${partAt(ship, at) ? '' : `<p class="vw-muted-note">${escapeHtml(emptyText(ship, at))}</p>`}
        ${groups
          .filter(([, of]) => of.length > 0)
          .map(([label, of]) => `<h3 class="vw-sub-head">${label}</h3>${of.map((m) => partCard(snap, ship, trying, at, m, hasMarket, m.id === suggested, canMake)).join('')}`)
          .join('')}
      </div>
    </div>`;
}

/** The game as if the pilot flew another ship of theirs, to change its parts. */
export function asIfFlying(snap: SimStateSnapshot, shipId: number | undefined): SimStateSnapshot {
  const ship = snap.player.ships.find((s) => s.id === shipId);
  if (!ship || ship.id === snap.player.shipId) return snap;
  return { ...snap, player: { ...snap.player, shipId: ship.id, hullId: ship.chassis, tuning: ship.tuning ?? {} } };
}

/** The ship being flown with its slots, and the parts for the one that is picked. */
export function renderFittingHtml(snap: SimStateSnapshot, state: FittingState, hasMarket: boolean, canMake = true): string {
  const real = flownShip(snap.player);
  const trial = trialOf(state, real);
  const ship = trial ?? real;
  // Another ship may have fewer places than the one the slot was picked on.
  const at = placesOf(ship).find((x) => x.slot === state.picked?.slot && x.index === state.picked.index) ?? null;
  const stats = statChanges(statsWith(snap, real), statsWith(snap, ship));
  const number = (c: StatChange) => `<div><span>${c.name}</span>${c.way ? `<b>${c.was} → <strong class="${c.way > 0 ? 'text-success' : 'text-danger'}">${c.now}</strong></b>` : `<b>${c.now}</b>`}</div>`;
  // A number that the tried layout changes is never hidden.
  const first = FIRST_STATS.map((name) => stats.find((c) => c.name === name)!).concat(stats.filter((c) => c.way && !FIRST_STATS.includes(c.name)));
  const rest = stats.filter((c) => !first.includes(c));
  return `
    <div class="vw-yard-cols ${at ? 'picked' : ''}">
      <div>
        ${yardHtml(ship, real, at)}
      </div>
      <div class="vw-yard-side">
        ${trial ? trialHtml(snap, trial, hasMarket, canMake) : ''}
        ${at ? partsHtml(snap, ship, trial !== null, at, hasMarket, canMake, state.wanted) : '<p class="vw-muted-note" data-testid="yard-hint">Tap a slot to see what fits. A plus marks an empty one.</p>'}
        <div data-testid="ship-stats">
          <div class="vw-numbers">${first.map(number).join('')}</div>
          ${foldHtml('ship-numbers', 'More numbers', `<div class="vw-numbers">${rest.map(number).join('')}</div>`, { end: `${rest.length} more` })}
        </div>
        ${buildsHtml(snap, real, ship)}
      </div>
    </div>`;
}

/** Changes the state for a press on a part or on the layout being tried, and returns the command to send, if any. */
export function pressFitting(snap: SimStateSnapshot, state: FittingState, act: string, id = ''): SimCommand | null {
  const real = flownShip(snap.player);
  const ship = trialOf(state, real) ?? real;
  const at = state.picked;
  if (act === 'stop') state.trial = null;
  if (act === 'fit-all') {
    const { core, mounts, bays } = ship; // it stays on trial until the ship has it, in case the server refuses
    return { type: 'FIT_LAYOUT', shipId: ship.id, core, mounts, bays, buy: Object.keys(missingParts(snap.player, ship)).length > 0 };
  }
  if (act === 'upgrade') {
    const had = placesOf(real).find((x) => partAt(real, x) === MODULES[id].from);
    return { type: 'BUY_MODULE', moduleId: id, ...(had ?? placesOf(ship).find((x) => partAt(ship, x) === id)!) };
  }
  if (!at) return null;
  if (act === 'try' || act === 'try-off') state.trial = withPart(ship, at, act === 'try' ? id : '');
  if (act === 'buy') return { type: 'BUY_MODULE', moduleId: id, ...at };
  if (act === 'fit' || act === 'off') return { type: 'FIT_PART', shipId: ship.id, partId: act === 'off' ? null : id, ...at };
  return null;
}

/** Tries, fits or deletes a saved build, or saves the layout that is shown under a name. */
export function pressBuild(snap: SimStateSnapshot, state: FittingState, act: 'try' | 'fit' | 'delete' | 'save', of: number | string): SimCommand | null {
  const real = flownShip(snap.player);
  if (act === 'save') {
    const { chassis, core, mounts, bays } = trialOf(state, real) ?? real;
    return { type: 'SAVE_BUILD', name: String(of), chassis, core, mounts, bays };
  }
  const b = snap.player.builds?.[Number(of)];
  if (!b) return null;
  if (act === 'delete') return { type: 'DELETE_BUILD', chassis: b.chassis, name: b.name };
  const { core, mounts, bays } = b;
  state.trial = { id: real.id, chassis: real.chassis, core, mounts, bays }; // also to fit it, in case the server refuses
  return act === 'fit' ? { type: 'FIT_LAYOUT', shipId: real.id, core, mounts, bays } : null;
}

export function bindFittingEvents(
  root: HTMLElement,
  snap: SimStateSnapshot,
  state: FittingState,
  on: { change: (what: 'picked' | 'parts' | 'builds') => void; dispatch: (cmd: SimCommand) => void; make: (id: string) => void },
): void {
  const press = (act: string, id?: string) => {
    const cmd = pressFitting(snap, state, act, id);
    if (cmd) on.dispatch(cmd);
    on.change('parts');
  };
  const click = (selector: string, run: (data: DOMStringMap) => void) =>
    root.querySelectorAll<HTMLButtonElement>(selector).forEach((b) => b.addEventListener('click', () => run(b.dataset)));
  click('[data-place]', (d) => {
    state.picked = { slot: d.place as PartPlace['slot'], index: Number(d.placeIndex) };
    on.change('picked');
  });
  click('[data-yard-close]', () => {
    state.picked = null;
    on.change('parts');
  });
  click('[data-trial]', (d) => press(d.trial === 'fit' ? 'fit-all' : 'stop'));
  const build = (act: Parameters<typeof pressBuild>[2], of: number | string) => {
    const cmd = pressBuild(snap, state, act, of);
    if (cmd) on.dispatch(cmd);
    on.change(cmd ? 'builds' : 'parts');
  };
  click('[data-build]', (d) => build(d.build as 'try' | 'fit' | 'delete', Number(d.buildAt)));
  root.querySelector<HTMLFormElement>('[data-build-save]')?.addEventListener('submit', (e) => {
    e.preventDefault();
    const input = root.querySelector<HTMLInputElement>('#build-name')!;
    const name = input.value.trim().replace(/\s+/g, ' ');
    if (!name) return;
    const { chassis } = flownShip(snap.player);
    const same = (snap.player.builds ?? []).filter((b) => b.chassis === chassis);
    if (same.length >= RULES.fitting.maxBuilds && !same.some((b) => b.name === name)) {
      input.setCustomValidity('All places are taken. Use the name of a saved build, or delete one.');
      input.reportValidity();
      input.setCustomValidity('');
      return;
    }
    input.value = '';
    input.blur();
    build('save', name);
  });
  click('[data-part-act]', (d) => (d.partAct === 'make' ? on.make(d.partId!) : press(d.partAct!, d.partId)));
}

/** Stands in while the picture of a new layout is drawn. */
let lastYard: { kind: string; picture: HTMLCanvasElement } | null = null;

/** Draws the ship under the slots: its outline at once, and the picture as soon as there is one. Call every frame. */
export function paintYard(art: Art): void {
  const canvas = document.querySelector<HTMLCanvasElement>('canvas[data-yard]');
  if (!canvas || canvas.dataset.drawn === 'picture') return;
  const kind = canvas.dataset.yard as Ship['chassis'];
  const ctx = canvas.getContext('2d')!;
  const picture = art.works ? art.portrait(kind, '#4cc9c0', -Math.PI / 2, 0, YARD_REACH, art.quality === 'low' ? 384 : 768, canvas.dataset.look) : null;
  if (picture) lastYard = { kind, picture };
  if (!picture && canvas.dataset.drawn) return;
  const shown = picture ?? (lastYard?.kind === kind ? lastYard.picture : null);
  const size = canvas.width;
  ctx.clearRect(0, 0, size, size);
  if (shown) ctx.drawImage(shown, 0, 0, size, size);
  else {
    ctx.save();
    ctx.translate(size / 2, size / 2);
    ctx.rotate(-Math.PI / 2);
    ctx.beginPath();
    traceShip(ctx, kind, size / (2 * YARD_REACH));
    ctx.restore();
    ctx.fillStyle = '#1b2634';
    ctx.strokeStyle = '#4cc9c0';
    ctx.lineWidth = 3;
    ctx.fill();
    ctx.stroke();
  }
  canvas.dataset.drawn = picture ? 'picture' : 'outline';
}

/** The key of a ship's row, for `open`. */
export const shipRow = (ship: Pick<Ship, 'id'>): string => `ship:${ship.id}`;

const coverText = (tier: InsuranceTierId): string => {
  const { maxDistanceLY } = INSURANCE_POLICIES[tier];
  return Number.isFinite(maxDistanceLY) ? `Insured up to ${maxDistanceLY.toLocaleString()} light years out` : 'Insured everywhere';
};

/** Every ship the pilot owns, and those they can get. `open` is the key of the row that is open. */
export function renderHangarHtml(snap: SimStateSnapshot, only?: Ship[], open: string | null = null): string {
  const p = snap.player;
  const full = p.ships.length >= RULES.fitting.maxShips;
  const flown = flownShip(p);
  const hangar = HULLS[flown.chassis]?.hangar;
  const carrier = escapeHtml(HULLS[flown.chassis]?.name ?? 'ship');
  // A newer server may know ships that this version does not.
  const own = (only ?? p.ships).filter((ship) => HULLS[ship.chassis]).map((ship) => {
    const needs = renderShipNeedsHtml(snap, ship);
    const flying = ship.id === p.shipId;
    const inside = flown.carries?.includes(ship.id) ?? false;
    // One in the hangar of a big ship that waits somewhere is where that ship is.
    const holder = p.ships.find((s) => s.place && s.carries?.includes(ship.id));
    const place = ship.place ?? holder?.place;
    const away = !flying && place && (place.systemId !== snap.activeSystem.star.id || (place.stationId ?? '') !== p.dockedStationId);
    const where = away ? escapeHtml(starById(snap.knownStars, place.systemId)?.name ?? 'another system') : '';
    const aboard = holder && `Aboard your ${escapeHtml(HULLS[holder.chassis]?.name ?? 'ship')}`;
    const hull = Math.round((flying ? p.hull / snap.stats.maxHull : 1 - (ship.damage ?? 0)) * 100);
    const parts = fittedParts(ship).map((id) => MODULES[id].name);
    const tier = flying ? p.insuranceTier : (ship.insuranceTier ?? 'none');
    const worthless = HULLS[ship.chassis].cost === 0 && parts.length === 0;
    const sub = flying ? 'You fly this one' : ship.crippled ? 'Crippled' : ship.place?.fight ? 'Under attack' : ship.away ? 'Out with your crew' : needs ? 'Needs a crew' : aboard ? `${aboard}${away ? ` in ${where}` : ''}` : away ? `Waits in ${where}` : inside ? `Aboard your ${carrier}` : 'In your hangar';
    return openRowHtml(
      { icon: ship.chassis, title: escapeHtml(shipName(p, ship)), sub, end: `Hull ${hull}%`, tone: flying ? 'good' : needs ? 'warn' : '', attrs: `data-yard-row="${shipRow(ship)}"`, open: open === shipRow(ship) },
      () => `
        <p class="vw-muted-note">${parts.length > 0 ? `Fitted: ${escapeHtml(parts.join(', '))}.` : 'It has only its basic parts.'}${INSURANCE_POLICIES[tier]?.premiumRate > 0 ? ` ${coverText(tier)}.` : worthless ? '' : ' Not insured.'}</p>
        ${
          ship.away ? '<p class="vw-muted-note">It is free again once your crew is back.</p>' : needs || (away
            ? `<p class="vw-muted-note" data-testid="ship-place">Fly to ${where} to board it.</p>`
            : flying
              ? '<button type="button" class="vw-btn vw-btn-accent" data-station-page="fitting">Change its parts</button>'
              : `${isHeavy(ship.chassis) === isHeavy(p.hullId) ? `<button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-board="${ship.id}" data-bring="1">Board and bring my parts</button>` : ''}
               <button type="button" class="vw-btn vw-btn-ghost" data-board="${ship.id}">Board it as it is</button>
                ${!hangar || isHeavy(ship.chassis) || inside ? '' : `<button type="button" class="vw-btn vw-btn-ghost" data-stow="${ship.id}">Put it in the ${carrier}’s hangar</button>`}`)
        }`,
    );
  });
  const group = (title: string, end: string, rows: string[], id = '') => `<div class="vw-group" ${id}><div class="vw-group-head"><h3>${title}</h3>${end ? `<small>${end}</small>` : ''}</div>${rows.join('')}</div>`;
  if (only) return own.length ? group('Your ships here', '', own) : '';
  const shop = HULL_LIST.filter((h) => h.cost > 0 && !h.yard).map((h) => {
    const owned = p.ownedHulls.includes(h.id);
    const why = h.builtOnly ? '' : full ? 'Your hangar is full.' : p.credits < h.cost ? `You need ${(h.cost - Math.floor(p.credits)).toLocaleString()} cr more.` : '';
    return openRowHtml(
      { icon: h.id, title: escapeHtml(h.name), sub: escapeHtml(h.role), end: h.builtOnly ? 'Made in the<br>workshop' : `${h.cost.toLocaleString()} cr`, attrs: `data-yard-row="hull:${h.id}"`, open: open === `hull:${h.id}` },
      () => `
        <p class="vw-muted-note">${escapeHtml(h.description)}</p>
        <div class="vw-numbers">
          <div><span>Hull</span><b>${h.maxHull}</b></div>
          <div><span>Hold</span><b>${h.cargoCapacity} m³</b></div>
          <div><span>Speed</span><b>${h.baseSpeed}</b></div>
          <div><span>Jump range</span><b>×${h.jumpRangeMult.toFixed(2)}</b></div>
          <div><span>Mounts for weapons and lasers</span><b>${h.mounts}</b></div>
          <div><span>Bays for other parts</span><b>${h.bays}</b></div>
        </div>
        <button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-get-hull="${escapeHtml(h.id)}" ${why ? 'disabled' : ''}>${h.builtOnly ? 'Make in the workshop' : `${owned ? 'Buy another' : 'Buy'} for ${h.cost.toLocaleString()} cr`}</button>
        <div class="vw-mono-dim">${why || (h.builtOnly ? '' : owned ? 'It will wait in your hangar.' : 'You board it at once, with your parts.')}</div>`,
    );
  });
  return `
    ${group('Your ships', `${p.ships.length} of ${RULES.fitting.maxShips}`, own, 'data-testid="hangar"')}
    ${group('Ships to get', '', shop)}
    ${foldHtml(
      'how-ships',
      'How owning several ships works',
      '<ul><li>Each ship keeps its own parts, tuning, damage and insurance.</li><li>If you bring your parts to another ship, what was on it becomes spare.</li><li>You board your first ship of a kind at once. Another one waits in your hangar.</li></ul>',
    )}`;
}

export function bindHangarEvents(root: HTMLElement, p: PlayerState, dispatch: (cmd: SimCommand) => void, make: (id: string) => void): void {
  root.querySelectorAll<HTMLButtonElement>('[data-board]').forEach((b) =>
    b.addEventListener('click', () => dispatch({ type: 'BOARD_SHIP', shipId: Number(b.dataset.board), bringParts: b.dataset.bring === '1' })),
  );
  root.querySelectorAll<HTMLButtonElement>('[data-stow]').forEach((b) => b.addEventListener('click', () => dispatch({ type: 'STOW_SHIP', shipId: Number(b.dataset.stow) })));
  root.querySelectorAll<HTMLButtonElement>('[data-get-hull]').forEach((b) =>
    b.addEventListener('click', () => {
      const h = HULLS[b.dataset.getHull as keyof typeof HULLS];
      if (h.builtOnly) make(h.id);
      else dispatch({ type: 'BUY_HULL', hullId: h.id, ...(p.ownedHulls.includes(h.id) ? { another: true } : {}) });
    }),
  );
}
