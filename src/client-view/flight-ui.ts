import type { SimStateSnapshot } from '../sim-core/types';
import { icon } from './icons';
import { safetyText, shortCredits } from './selection';
import { lockedHtml, meterHtml, rowHtml } from './ui-kit';

/** The bar at the top of a phone, and the menu behind its button. */

/** The line under the name of the system: how safe it is, unless something matters more. */
export function placeText(snap: SimStateSnapshot, online: { combat: number; connected: boolean } | null): { text: string; tone: 'good' | 'warn' | 'bad' } {
  if (online && online.combat > 0) return { text: `In combat, ${online.combat}s`, tone: 'bad' };
  if (online && !online.connected) return { text: 'Connecting again…', tone: 'warn' };
  const t = snap.player.jumpTransit;
  if (t) return { text: t.isRelayJump ? 'On the way, by relay' : t.isGulfCrossing ? 'Crossing a void gulf' : 'On the way', tone: t.isGulfCrossing && !t.isRelayJump ? 'warn' : 'good' };
  return safetyText(snap.activeSystem.star);
}

/** Credits, fuel and hold, each with a sign and a gauge. */
export function topStatsHtml(snap: SimStateSnapshot): string {
  const fuel = Math.floor(snap.player.fuel);
  const { maxFuel, cargoCapacity } = snap.stats;
  const used = Math.floor(snap.cargoUsed);
  const low = fuel < maxFuel * 0.25;
  const full = snap.cargoUsed >= cargoCapacity - 0.5;
  return `
    <span class="vw-stat-cr" id="mob-credits" aria-label="Credits"><b>${shortCredits(snap.player.credits)}</b><span> cr</span></span>
    <span class="vw-stat ${low ? 'is-low' : ''}" id="mob-fuel" role="img" aria-label="Fuel ${fuel} of ${maxFuel}"><span>${icon('ui_fuel')}<b>${fuel}</b></span>${meterHtml(fuel, maxFuel, low ? 'bad' : '')}</span>
    <span class="vw-stat ${full ? 'is-full' : ''}" id="mob-cargo" role="img" aria-label="Hold ${used} of ${cargoCapacity}"><span>${icon('ui_hold')}<b>${cargoCapacity < 1000 ? `${used}/${cargoCapacity}` : used}</b></span>${meterHtml(used, cargoCapacity, full ? 'warn' : '')}</span>`;
}

/** What the menu button opens: everything that is not about flying. */
export function flightMenuHtml(state: { solo: boolean; speed: number; paused: boolean; unread?: number; hunters?: string; sky?: string; wing?: boolean }): string {
  const clock = state.solo
    ? rowHtml({ icon: 'ui_speed', title: 'Speed', sub: state.speed >= 2 ? 'Time runs twice as fast' : 'Tap to go twice as fast', end: `${state.speed}x`, attrs: 'data-menu="speed" id="btn-mob-speed"' }) +
      rowHtml({ icon: state.paused ? 'ui_play' : 'ui_pause', title: state.paused ? 'Resume' : 'Pause', sub: state.paused ? 'The game stands still' : 'Stop the clock for a while', tone: state.paused ? 'warn' : '', attrs: 'data-menu="pause" id="btn-mob-pause"' })
    : '';
  const chat = state.solo && state.wing ? rowHtml({ icon: 'ui_chat', title: 'Wing', sub: 'Who flies with you', attrs: 'data-menu="chat"' }) : state.solo ? lockedHtml('Chat', 'When you play online') : rowHtml({ icon: 'ui_chat', title: 'Chat and friends', sub: 'Talk to other pilots', attrs: 'data-menu="chat"' });
  const people = rowHtml({ icon: 'ui_crew', title: 'Messages', sub: state.unread ? `${state.unread} new` : 'From people you have met', tone: state.unread ? 'warn' : '', attrs: 'data-menu="people"' });
  return `<div class="vw-rows">${clock}${people}${state.sky ?? ''}${state.hunters ?? ''}${chat}${rowHtml({ icon: 'ui_settings', title: 'Settings', sub: 'Picture, saves and account', attrs: 'data-menu="settings"' })}</div>`;
}

/** A small sign on the menu button, so a changed clock is not forgotten. */
export const menuBadge = (state: { solo: boolean; speed: number; paused: boolean }): string => (!state.solo ? '' : state.paused ? 'II' : state.speed > 1 ? `${state.speed}x` : '');
