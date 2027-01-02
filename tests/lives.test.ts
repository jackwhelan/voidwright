import { describe, expect, it } from 'vitest';
import { renderCrewHtml } from '../src/client-view/crew-page';
import { createInitialEmpireState, renderEmpireBodyHtml } from '../src/client-view/empire-ui';
import { renderFleetHtml } from '../src/client-view/fleet-ui';
import { letterHtml, peopleJobsHtml, peopleListHtml, unreadCount } from '../src/client-view/people-ui';
import type { CrewMemberView } from '../src/sim-core/crew';
import { type Captain, type Letter, strengthOf } from '../src/sim-core/lives';
import { newGameSnapshot } from '../src/sim-core/new-game';
import type { AutomatedShip, SimStateSnapshot } from '../src/sim-core/types';

const ship = { id: 's1', name: 'Mule 1', role: 'miner', homeSystemId: 'core-0', targetSystemId: 'core-0', resourceId: 'ferrite', state: 'mining', cycleProgress: 0, cycleDuration: 60, cargo: {}, cargoCapacity: 40.5, totalUnitsMoved: 0 } as unknown as AutomatedShip;
const captain: Captain = { name: 'Bram Quill', face: 7, manner: 'gloomy', strength: 'quick', hours: 60, shipId: 's1' };
const member = (id: number, more: Partial<CrewMemberView> = {}): CrewMemberView => ({ id, name: `Ivo Weir ${id}`, role: 'pilot', habit: 'light', face: 5, trips: 13, skill: 3, restMin: 0, out: false, ...more });
const letter: Letter = { id: 4, from: 'Bram Quill', line: 'Captain of Mule 1', face: 7, role: '', title: 'A barge', text: ['It *hums*, says <b>Hope</b>.'], answers: ['Help them', 'Fly on'], unread: true };
const game = (more: Partial<SimStateSnapshot>): SimStateSnapshot => ({ ...newGameSnapshot(42077), fleetShips: [ship], fleetUpkeep: 140, captains: [captain], ...more });
const crew = (...members: CrewMemberView[]): SimStateSnapshot['crew'] => ({ members, candidates: [], roster: 5, slots: 6, camps: 1, gear: {}, last: null, memorial: null });

describe('captains', () => {
  it('shows who runs an AI ship, and what they are good at now', () => {
    const st = { ...createInitialEmpireState(), open: 'ship:s1' };
    const html = renderFleetHtml(game({}), st);
    expect(html).toContain('Bram Quill');
    expect(html).toContain('Digs 4% faster');
    expect(html).toContain('140 cr an hour');
    expect(strengthOf({ ...captain, hours: 200 }, 'miner')!.text).toBe('Digs 6% faster');
    expect(html).not.toContain('data-captain-for'); // nobody in the crew could
  });

  it('works with a server from before there were any', () => {
    const html = renderFleetHtml(game({ captains: undefined, fleetUpkeep: undefined }), { ...createInitialEmpireState(), open: 'ship:s1' });
    expect(html).toContain('150 cr an hour');
    expect(html).not.toContain('data-testid="captain"');
  });

  it('lets one of the crew with skill 3 take a ship, from both pages', () => {
    const snap = game({ crew: crew(member(1), member(2, { skill: 2 }), member(3, { out: true })) });
    const fleet = renderFleetHtml(snap, { ...createInitialEmpireState(), open: 'ship:s1', captainFor: 's1' });
    expect(fleet.match(/data-captain-crew=/g)).toHaveLength(1);
    const page = renderCrewHtml(snap, { ...createInitialEmpireState(), captainFor: 'crew:1' });
    expect(page).toContain('data-captain-crew="1" data-captain-ship="s1"');
    expect(renderCrewHtml(snap, { ...createInitialEmpireState(), open: 'crew:2' })).toContain('After 12 trips');
  });

  it('shows those who wait for a ship', () => {
    expect(renderFleetHtml(game({ captains: [captain, { ...captain, name: 'Petra Voss', shipId: undefined }] }), createInitialEmpireState())).toContain('Captains without a ship');
  });
});

describe('the crew page', () => {
  it('tells what somebody has been through and would like', () => {
    const snap = game({ crew: crew(member(1, { wish: 'ocean', more: ['lucky'], friends: [{ id: 2, name: 'Mara Voss' }], log: [{ text: 'First trip: Vesta.' }] })), crewSettled: [{ ...member(9), outpostId: 'o', place: 'Hope' }] });
    const html = renderEmpireBodyHtml(snap, { ...createInitialEmpireState(), tab: 'crew', open: 'crew:1' });
    for (const text of ['Stand on an ocean world', 'Never without the lucky coin', 'Mara Voss', 'First trip: Vesta.', 'Lives on Hope']) expect(html).toContain(text);
    expect(renderEmpireBodyHtml(snap, createInitialEmpireState())).toContain('1 aboard · 1 wish · 1 settled down');
  });

  it('is locked until somebody is hired', () => {
    expect(renderEmpireBodyHtml(game({ crew: crew() }), createInitialEmpireState())).toContain('when you hire somebody');
  });
});

describe('letters', () => {
  it('wait with the messages from people', () => {
    const snap = game({ letters: [{ ...letter, id: 3, unread: false, chosen: 1 }, letter] });
    expect(unreadCount(snap)).toBe(1);
    expect(peopleJobsHtml(snap)).toContain('Wrote to you');
    expect(peopleListHtml(snap).match(/data-open-people="letter:/g)).toHaveLength(2);
  });

  it('can be answered once, and show what came of it', () => {
    const html = letterHtml(letter);
    expect(html).toContain('<em>hums</em>');
    expect(html).toContain('&lt;b&gt;Hope'); // a name that a player chose
    expect(html.match(/data-answer=/g)).toHaveLength(2);
    const after = letterHtml({ ...letter, chosen: 0, reply: 'Done.', got: 'You got 3 Ferrite.', alone: true });
    expect(after).not.toContain('data-answer=');
    expect(after).toContain('You got 3 Ferrite.');
    expect(after).toContain('so they chose');
  });
});
