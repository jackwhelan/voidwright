import { HULLS } from '../sim-core/catalog';
import { isHeavy } from '../sim-core/ships';
import type { SimStateSnapshot } from '../sim-core/types';
import { escapeHtml } from './empire-ui';
import { insuranceStatus } from './insurance-ui';
import { icon } from './icons';
import { rowHtml } from './ui-kit';
import { weaponPower } from './weapon-text';

export interface ShipFact {
  id: string;
  icon: string;
  name: string;
  value: string;
  /** What it means for the player, shown after a tap. */
  text: string;
  warn?: boolean;
}

/** The numbers of the ship, in the words a new player needs. */
export function shipFacts(snap: SimStateSnapshot): ShipFact[] {
  const { player: p, stats } = snap;
  const hull = HULLS[p.hullId];
  const range = stats.jumpRangeLY;
  const facts: ShipFact[] = [
    {
      id: 'fuel', icon: 'ui_fuel', name: 'Fuel', value: `${Math.floor(p.fuel)} of ${stats.maxFuel}`, warn: p.fuel < stats.fuelPerLY * range * 0.5,
      text: `Jumps use fuel, about ${Math.ceil(stats.fuelPerLY * range)} for the longest one. Flying inside a system uses none. Fill up at a station, or put Deuterium from your hold in the tank.`,
    },
    {
      id: 'jump', icon: 'ui_undock', name: 'Jump range', value: `${range.toFixed(1)} LY`,
      text: 'How far one jump can take you. LY means light years. The solid circle on the map shows it, and linked relays take you further. A better drive raises it.',
    },
    {
      id: 'hazard', icon: 'ui_shield', name: 'Hazard rating', value: `${stats.hazardRating} of 5`,
      text: `You are safe in systems with hazard ${stats.hazardRating}${stats.hazardRating > 0 ? ' or lower' : ''}. In worse ones your ship takes damage all the time, and the shield does not recharge. Better shields raise it, and so do wards.`,
    },
    {
      id: 'armour', icon: 'ui_armour', name: 'Shield and hull', value: `${Math.floor(p.shield)} + ${Math.floor(p.hull)}`, warn: p.hull < stats.maxHull * 0.5,
      text: `Shield ${Math.floor(p.shield)} of ${stats.maxShield}, hull ${Math.floor(p.hull)} of ${stats.maxHull}. The shield takes hits first and comes back by itself. The hull is repaired at a station.`,
    },
    { id: 'weapon', icon: 'ui_flag', name: 'Weapons', value: weaponPower(stats).replace('DPS', 'a second'), text: 'What all your guns do together against drones. Buy or make better guns, and fit them at a station.' },
    {
      id: 'mining', icon: 'ui_jobs', name: 'Mining', value: `${Math.round(stats.miningYieldPerSec * 60)} a minute`,
      text: 'How much ore you dig from an asteroid. A better mining laser digs faster.',
    },
    { id: 'scan', icon: 'ui_scan', name: 'Scan range', value: `${stats.scanRangeLY.toFixed(0)} LY`, text: 'A scan adds the systems this far around you to your map. The dashed circle on the map shows it.' },
  ];
  if (hull.wagePerHour) {
    facts.push({
      id: 'crew', icon: 'ui_crew', name: 'Crew', value: p.unpaid ? 'Unpaid' : `${hull.wagePerHour} cr an hour`, warn: p.unpaid,
      text: p.unpaid ? `Your crew of ${hull.crew} had no pay, so the ship works at 70%. They go on as soon as you have credits.` : `This ship needs a crew of ${hull.crew}. They are paid while you fly.`,
    });
  }
  return facts;
}

export interface ShipSheetParts {
  cargo: string;
  goals: string;
  solo: boolean;
}

export const shipSheetTitle = (snap: SimStateSnapshot): [string, string] => {
  const hull = HULLS[snap.player.hullId];
  return [hull.name, `${hull.role} · ${Math.floor(snap.player.credits).toLocaleString()} credits`];
};

/** The Ship sheet of a phone: what is in the hold, then the ship, then the way to everything else. */
export function shipSheetHtml(snap: SimStateSnapshot, parts: ShipSheetParts): string {
  const { player: p, stats } = snap;
  const hull = HULLS[p.hullId];
  const facts = shipFacts(snap).map((f) => `
      <details class="vw-fact ${f.warn ? 'is-warn' : ''}" data-fold="fact-${f.id}"><summary>${icon(f.icon)}<span>${f.name}</span><b>${f.value}</b></summary><p>${f.text}</p></details>`).join('');
  const room = Math.max(0, Math.floor(stats.cargoCapacity - snap.cargoUsed));
  return `
    <section class="vw-sheet-section">
      <h3 class="vw-sub-head">In your hold <small>${snap.cargoUsed.toFixed(0)} of ${stats.cargoCapacity} m³${room > 0 ? '' : ', full'}</small></h3>
      ${parts.cargo || `<p class="vw-muted-note">Empty. ${isHeavy(p.hullId) ? 'Buy' : 'Mine an asteroid, or buy'} goods at a station.</p>`}
    </section>
    <section class="vw-sheet-section">
      <h3 class="vw-sub-head">Your ship <small>tap a line to see what it means</small></h3>
      <div class="vw-facts">${facts}
        <details class="vw-fact" data-fold="fact-about"><summary>${icon('ui_ship')}<span>Insurance</span><b>${p.insuranceTier === 'none' ? 'Not insured' : 'Insured'}</b></summary><p>${escapeHtml(insuranceStatus(snap).text)}. You can change it at a station.</p></details>
      </div>
      <p class="vw-muted-note">${escapeHtml(hull.description)}</p>
    </section>
    ${parts.goals}
    <details class="vw-fold" data-fold="ship-news"><summary><span><strong>Latest news</strong><small>${escapeHtml(snap.events[0]?.message ?? 'Nothing yet')}</small></span></summary>
      <ul class="vw-news">${snap.events.slice(0, 8).map((ev) => `<li class="sev-${escapeHtml(ev.severity)}">${escapeHtml(ev.message)}</li>`).join('')}</ul>
    </details>
    <div class="vw-rows">
      ${hull.hangar && !p.jumpTransit ? rowHtml({ icon: 'ui_shipyard', title: 'Deck', sub: hull.makes ? 'The workshop and hangar on board' : 'Its hangar and guests', attrs: 'id="sh-deck"' }) : ''}
      ${rowHtml({ icon: 'ui_chat', title: 'Chat and friends', sub: parts.solo ? 'Only when you play online' : 'Talk to other pilots', attrs: 'id="sh-open-comms"' })}
      ${rowHtml({ icon: 'ui_settings', title: 'Settings', sub: parts.solo ? 'Sound, graphics, playing online, test tools' : 'Sound, graphics, your account', attrs: 'id="sh-open-mp"' })}
      ${parts.solo ? rowHtml({ icon: 'ui_lock', title: snap.paused ? 'Resume the game' : 'Pause the game', sub: snap.paused ? 'Everything stands still' : 'Everything stands still until you resume', attrs: 'id="sh-pause"' }) : ''}
    </div>`;
}
