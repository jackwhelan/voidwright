import { PLANET_RULES } from '../sim-core/planets';
import { RESEARCH_TREE } from '../sim-core/phase1-catalog';

/** What is known about a planet without a colony of the pilot's own, as far as the next step depends on it. */
export interface PlanetFacts {
  /** The ship is too far away to scan it. */
  far: boolean;
  scanned: boolean;
  /** A rover or crew has seen some of the ground. */
  explored: boolean;
  /** The pilot's rover or crew is out on another planet. */
  away: false | 'rover' | 'crew';
  outpost: boolean;
  /** Why no colony can be founded here for now, or ''. */
  noColony: string;
  /** Ground that a colony could stand on is known. */
  spot: boolean;
  /** The hex that is picked could hold a colony. */
  fits: boolean;
  /** The best spot is already picked. */
  best: boolean;
  /** The best spot is on ruins of the pilot's own, which cost half. */
  ruins: boolean;
  /** There is ground to land on that nobody has seen yet. */
  landing: boolean;
  outpostTech: boolean;
  deployCost: number;
  credits: number;
}

export interface PlanetStep {
  title: string;
  text: string;
  /** What the button does, as the planet panel names it, or nothing. */
  act?: string;
  label?: string;
  /** Why the button can't be pressed yet. */
  why?: string;
}

const cr = (n: number) => `${n.toLocaleString()} cr`;

/** The one thing to do next on a planet: scan it, land a rover, put an outpost there, and then a colony. */
export function planetStep(f: PlanetFacts): PlanetStep {
  const colony = f.outpost && !f.noColony;
  const count = (n: number) => (colony ? `Step ${n} of 3 to a colony. ` : '');
  if (!f.scanned) {
    return f.far
      ? { title: 'Too far away to scan', text: `${count(1)}Your scanners only reach planets close to your ship. ${RESEARCH_TREE.survey_probes.name} research lets you scan from anywhere in the system.`, act: 'approach', label: 'Fly closer' }
      : { title: 'Scan the planet', text: `${count(1)}It shows where land and liquid lie, so that you can pick a landing place.`, act: 'scan', label: 'Scan the planet' };
  }
  if (f.away && !(colony && f.spot)) return { title: `Your ${f.away} is on another planet`, text: 'Bring it back first. Then you can land it here.' };
  if (colony) {
    if (f.ruins && !f.best) return { title: f.fits ? 'A colony can stand here' : 'Settle on your ruins', text: 'The ruins of your old colony are on this planet. A new one costs half the price there.', act: 'spot', label: 'Show me my ruins' };
    if (f.fits) return { title: 'A colony can stand here', text: 'Found it with the button below, or tap other ground that your rover has seen to compare.', ...(f.best ? {} : { act: 'spot', label: 'Show me a better spot' }) };
    if (f.spot) return { title: 'Choose a place for your colony', text: 'Step 3 of 3 to a colony. Tap ground on the map that your rover has seen.', act: 'spot', label: 'Show me a good spot' };
    if (f.landing) return { title: 'Land a rover', text: 'Step 2 of 3 to a colony. It can stand only on ground that a rover has seen.', act: 'landing', label: 'Show me where to land' };
    return { title: 'Find free ground', text: `Step 2 of 3 to a colony. Land a rover, and drive it to ground at least ${PLANET_RULES.settlement.minDistance} hexes from every other colony.` };
  }
  if (!f.explored && f.landing) return { title: 'Land a rover', text: 'It looks at the ground, and brings back ore and whatever else it finds.', act: 'landing', label: 'Show me where to land' };
  if (!f.outpost && f.outpostTech) {
    return { title: 'Put an outpost here', text: 'It digs a little ore by itself, and can become a colony later.', act: 'deploy', label: `Deploy an outpost, ${cr(f.deployCost)}`, why: f.credits < f.deployCost ? `You have ${cr(Math.floor(f.credits))}.` : undefined };
  }
  const later = f.outpost ? f.noColony : `With ${RESEARCH_TREE.outpost_automation.name} research you can put an outpost here.`;
  return f.landing ? { title: 'Explore more of it', text: `There is ground that nobody has seen yet. ${later}`, act: 'landing', label: 'Show me where to land' } : { title: 'Look around', text: `Tap the map to see what lies there. ${later}` };
}
