import { HULLS, INSURANCE_LIST, INSURANCE_POLICIES } from '../sim-core/catalog';
import { insurancePayout, quoteInsuranceFromSnapshot } from '../sim-core/queries';
import { RULES } from '../sim-core/rules';
import { isHeavy } from '../sim-core/ships';
import type { InsurancePolicyDef, InsuranceTierId, SimStateSnapshot } from '../sim-core/types';
import { foldHtml, openRowHtml } from './open-row';
import { calloutHtml } from './ui-kit';

/** What happens to the ship when it is lost, and what that costs. */

const cr = (n: number) => `${Math.floor(n).toLocaleString()} cr`;
const shareText = () => `${Math.round(RULES.insurance.payShare * 100)}%`;
const reach = (pol: InsurancePolicyDef) => (Number.isFinite(pol.maxDistanceLY) ? `up to ${pol.maxDistanceLY.toLocaleString()} light years out` : 'everywhere');
const isPaid = (id: InsuranceTierId) => INSURANCE_POLICIES[id].premiumRate > 0;

/** How the ship that is flown is covered now. */
function cover(snap: SimStateSnapshot): { title: string; text: string; tone: 'good' | 'warn' | '' } {
  const { insuranceTier, insuredFor, claimWaitSec, hullId } = snap.player;
  const { name } = HULLS[hullId];
  const worth = snap.stats.totalAssetValue;
  if (isHeavy(hullId)) return { title: `Nobody insures a ${name}`, text: 'You never lose a ship this big. If it is beaten, it waits where it is until you repair it or have it towed.', tone: '' };
  const free = INSURANCE_POLICIES.none.maxDistanceLY;
  if (isPaid(insuranceTier)) {
    const pol = INSURANCE_POLICIES[insuranceTier];
    const title = `Your ${name} is insured ${reach(pol)}`;
    if (insuredFor === 0) return { title, text: 'Your policy is an old one. It gives back the whole ship, once.', tone: 'good' };
    if (claimWaitSec > 0) return { title, text: `Insurance has just paid for a ${name}. For the next ${Math.ceil(claimWaitSec / 3600)} hours, losing another only gives back what its policy cost.`, tone: 'warn' };
    return { title, text: `It is worth ${cr(worth)}. If you lose it there, you get ${cr(insurancePayout(insuredFor, worth))}.`, tone: 'good' };
  }
  if (worth === 0) return { title: 'Nothing to insure yet', text: `Your free ${name} is replaced whenever you lose it. Insure a ship once you have bought parts for it.`, tone: '' };
  return { title: `Your ${name} is not insured`, text: `It is worth ${cr(worth)}. Within ${free} light years of Cradle you are towed home for free. Further out, a lost ship is gone.`, tone: 'warn' };
}

/** The same in one line, for the station's home. */
export function insuranceStatus(snap: SimStateSnapshot): { text: string; tone: 'warn' | '' } {
  const c = cover(snap);
  const pol = INSURANCE_POLICIES[snap.player.insuranceTier];
  return { text: isPaid(pol.id) ? `Covered ${reach(pol)}` : c.title, tone: c.tone === 'warn' && !isPaid(snap.player.insuranceTier) ? 'warn' : '' };
}

export function renderInsuranceHtml(snap: SimStateSnapshot, open: string | null): string {
  const p = snap.player;
  const worth = snap.stats.totalAssetValue;
  const now = cover(snap);
  if (isHeavy(p.hullId)) return calloutHtml(now.title, now.text, '', now.tone);
  const rows = INSURANCE_LIST.filter((pol) => pol.premiumRate > 0).map((pol) => {
    const held = p.insuranceTier === pol.id;
    // A policy can be raised after the ship gained value, but not one that still gives back the ship.
    const topUp = held && p.insuredFor > 0 && worth > p.insuredFor;
    const active = held && !topUp;
    const price = quoteInsuranceFromSnapshot(snap, pol.id);
    const why = !active && p.credits < price ? `You have ${cr(p.credits)}.` : '';
    return openRowHtml(
      {
        icon: held ? 'ui_check' : 'ui_shield',
        title: reach(pol).replace(/^./, (c) => c.toUpperCase()),
        sub: held ? (topUp ? 'Yours, but your ship is worth more now' : 'Your policy') : `Pays ${cr(insurancePayout(worth, worth))}`,
        end: active ? '' : `<b>${cr(price)}</b>`,
        tone: held ? 'good' : '',
        attrs: `data-ins-open="${pol.id}"`,
        open: open === `ins:${pol.id}`,
      },
      () =>
        active
          ? '<p class="vw-muted-note">This one covers your ship now, for all it is worth.</p>'
          : `<p class="vw-muted-note">Lose your ship ${Number.isFinite(pol.maxDistanceLY) ? `within ${pol.maxDistanceLY.toLocaleString()} light years of Cradle` : 'anywhere'}, and you get ${cr(insurancePayout(worth, worth))}. You pay once, and it lasts until you lose the ship.${isPaid(p.insuranceTier) && !held ? ' It takes the place of the policy you have.' : ''}</p>
        <button type="button" class="vw-btn vw-btn-primary vw-btn-big" data-ins-id="${pol.id}" ${why ? 'disabled' : ''}>${topUp ? 'Raise it' : 'Insure'} for ${cr(price)}</button>
        ${why ? `<div class="vw-mono-dim">${why}</div>` : ''}`,
    );
  });
  const title = isPaid(p.insuranceTier) ? 'Change it' : 'How far out do you fly?';
  const stop = isPaid(p.insuranceTier)
    ? openRowHtml(
        { icon: 'ui_close', title: 'Stop insuring this ship', sub: 'Only the free tow near Cradle stays', attrs: 'data-ins-open="none"', open: open === 'ins:none' },
        () => '<p class="vw-muted-note">You don’t get back what you paid.</p><button type="button" class="vw-btn vw-btn-danger" data-ins-id="none">Stop insuring it</button>',
      )
    : '';
  return `
    ${calloutHtml(now.title, now.text, '', now.tone)}
    ${worth > 0 || stop ? `<div class="vw-group"><div class="vw-group-head"><h3>${title}</h3></div>${worth > 0 ? rows.join('') : ''}${stop}</div>` : ''}
    ${foldHtml(
      'how-insurance',
      'How insurance works',
      `<ul>
        <li>Each ship has its own policy. This page is about the one you fly.</li>
        <li>If you lose the ship, you get ${shareText()} of its value in credits. The value is that of the goods it is made of, with its parts.</li>
        <li>It counts where you lose the ship, measured from Cradle.</li>
        <li>After insurance has paid for a ship, another of its kind gives back only what its policy cost, for ${RULES.insurance.claimHours} hours.</li>
      </ul>`,
    )}`;
}
