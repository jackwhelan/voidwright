import { describe, expect, it } from 'vitest';
import { hazardText } from '../src/client-view/banner-text';
import { LABEL_RANK, placeLabels, type MapLabel } from '../src/client-view/map-labels';
import { createInitialMpUiState } from '../src/client-view/mp-ui';
import { renderSettingsHtml, type SettingsView } from '../src/client-view/settings-ui';
import { shipFacts } from '../src/client-view/ship-sheet';
import { renderStartHtml, type StartState } from '../src/client-view/start-screen';
import { starHasText, starRowsHtml, starTripText } from '../src/client-view/star-list';
import { newGameSnapshot } from '../src/sim-core/new-game';

const wide = (text: string) => text.length * 7;
const label = (text: string, x: number, y: number, rank: number, otherY?: number): MapLabel => ({ text, x, y, rank, color: '', orAt: otherY === undefined ? undefined : { x, y: otherY } });
const texts = (labels: MapLabel[]) => placeLabels(labels, wide).map((l) => l.text);

describe('names on the star map', () => {
  it('leaves out the less important of two that collide', () => {
    expect(texts([label('Small star', 0, 0, LABEL_RANK.star), label('Big region', 10, 5, LABEL_RANK.region)])).toEqual(['Big region']);
    expect(texts([label('Small star', 0, 0, LABEL_RANK.star), label('Big region', 10, 60, LABEL_RANK.region)])).toHaveLength(2);
  });

  it('moves a name to the other side of its star before leaving it out', () => {
    const placed = placeLabels([label('Region', 0, 0, LABEL_RANK.region), label('Star', 0, 3, LABEL_RANK.star, -30)], wide);
    expect(placed.map((l) => [l.text, l.y])).toEqual([['Region', 0], ['Star', -30]]);
  });

  it('always shows where you are and what you chose', () => {
    expect(texts([label('Here', 0, 0, LABEL_RANK.here), label('Chosen', 2, 2, LABEL_RANK.selected), label('Saved', 4, 4, LABEL_RANK.marked)])).toEqual(['Here', 'Chosen']);
  });
});

describe('the list of systems', () => {
  const snap = newGameSnapshot(42077);
  const here = snap.activeSystem.star;
  const near = snap.knownStars.find((s) => s.id !== here.id && Math.hypot(s.x - here.x, s.y - here.y) < snap.stats.jumpRangeLY)!;
  const known = { ...snap, chartedSystemIds: new Set([here.id, near.id]) };

  it('says what a jump takes, and offers it only when it can be made', () => {
    expect(starTripText(known, here).text).toBe('You are here');
    expect(starTripText(known, near).text).toMatch(/^[\d.]+ LY · \d+ fuel · \d+s/);
    const row = (player = known.player) => starRowsHtml({ ...known, player }, [near], { selectedId: null, bookmarks: new Set(), attr: 'data-sh-star', jump: true });
    expect(row()).toContain('data-sh-jump');
    expect(row({ ...known.player, fuel: 0 })).not.toContain('data-sh-jump');
    expect(row({ ...known.player, fuel: 0 })).toMatch(/needs \d+ fuel/);
  });

  it('says what is there, or that nobody has looked', () => {
    expect(starHasText(known, here)).toMatch(/^\d+ planets? · station/);
    expect(starHasText({ ...known, chartedSystemIds: new Set() }, near)).toContain('Not on your map yet');
  });
});

describe('the main menu', () => {
  const st: StartState = { open: true, mode: 'guest', busy: false, message: '', updateUrl: null, outdated: false, soloUnreadable: false, accepted: false, code: '' };
  const html = (over: Partial<StartState> = {}, signedInAs: string | null = null) => renderStartHtml({ ...st, ...over }, 'Me', 'wss://a.example/ws', signedInAs, false);

  it('has one main button, and always the offline game', () => {
    for (const page of [html(), html({ mode: 'login' }), html({ mode: 'register' }), html({}, 'Ann')]) {
      expect(page.match(/vw-btn-primary/g)).toHaveLength(1);
      expect(page).toMatch(/id="start-offline"[^>]*>Play offline<\/button>/); // android/smoke-test.sh looks for just these words
    }
    expect(html({ busy: true })).toContain('start-offline');
  });

  it('offers only the update and the offline game once the server refuses this version', () => {
    const page = html({ outdated: true, message: 'Too old' }, 'Ann');
    expect(page.match(/vw-btn-primary/g)).toHaveLength(1);
    expect(page).toContain('id="start-update"');
    expect(page).toContain('start-offline');
    expect(page).not.toContain('start-continue');
    expect(renderStartHtml({ ...st, outdated: true }, 'Me', '', null, true)).toContain('voidwright.apk');
  });

  it('asks a new pilot for their age and the rules, and nobody who signs in', () => {
    expect(html()).toMatch(/id="start-accept" type="checkbox" required/);
    expect(html({ mode: 'register' })).toMatch(/id="start-accept" type="checkbox" required/);
    expect(html({ mode: 'login' })).not.toContain('start-accept');
  });

  it('keeps a recovery code that was typed', () => {
    expect(html({ mode: 'recover', code: 'AB"CD' })).toMatch(/id="start-code"[^>]* value="AB&quot;CD"/);
  });
});

describe('settings', () => {
  const view: SettingsView = { mode: 'solo', connState: 'local', rttMs: null, onlineCount: 1, muted: false, canInstall: false, native: true, session: null, mustRename: false, updateUrl: null, music: '', graphics: '', people: true };
  const st = createInitialMpUiState();

  it('keeps the test tools to the offline game, and asks before it erases anything', () => {
    expect(renderSettingsHtml(view, st).match(/data-test-tool=/g)).toHaveLength(36);
    expect(renderSettingsHtml(view, st)).not.toContain('btn-reset-cancel');
    expect(renderSettingsHtml(view, { ...st, resetArmed: true })).toContain('btn-reset-cancel');
    const online = renderSettingsHtml({ ...view, mode: 'multiplayer', connState: 'connected' }, st);
    expect(online).not.toContain('data-test-tool');
    expect(online).not.toContain('btn-desktop-reset-save');
    expect(online).toContain('btn-mp-solo');
  });
});

describe('the ship in plain words', () => {
  const snap = newGameSnapshot(42077);

  it('explains each number, and marks what needs care', () => {
    const facts = shipFacts(snap);
    expect(facts.every((f) => f.value && f.text.endsWith('.'))).toBe(true);
    expect(facts.find((f) => f.id === 'fuel')!.warn).toBe(false);
    expect(shipFacts({ ...snap, player: { ...snap.player, fuel: 0 } })[0].warn).toBe(true);
  });

  it('says what a hazard does', () => {
    expect(hazardText(2, 0, 30, true)).toBe('Hazard 2 here, and your ship is made for 0. It loses 30 shield a second. Dock or leave.');
  });
});
