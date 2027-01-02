import { describe, expect, it } from 'vitest';
import { giftText, peopleJobsHtml, peopleListHtml, personHtml } from '../src/client-view/people-ui';
import { newStationState, type StationPlace, stationTabs } from '../src/client-view/station-ui';
import { newGameSnapshot } from '../src/sim-core/new-game';
import { PEOPLE, textOf } from '../src/sim-core/people';
import type { SimStateSnapshot, StoryView } from '../src/sim-core/types';

const game = (stories?: Record<string, StoryView>): SimStateSnapshot => ({ ...newGameSnapshot(42077), stories });
const [maren, rook] = PEOPLE;
const dock: StationPlace = { id: 'station-cradle-exchange', name: 'Cradle', hasMarket: true, hasShipyard: true, isCore: true };

describe('messages from people', () => {
  it('says nothing before anybody has written, or on an older server', () => {
    for (const snap of [game({}), game(undefined)]) {
      expect(peopleJobsHtml(snap)).toBe('');
      expect(peopleListHtml(snap)).toContain('Nobody has written');
    }
  });

  it('shows who wrote under Jobs, unread ones first', () => {
    const snap = game({ maren: { answers: [], waiting: true }, rook: { answers: [0], waiting: true, unread: true }, ilse: { answers: [0] } });
    const html = peopleJobsHtml(snap);
    expect(html.indexOf('Rook')).toBeLessThan(html.indexOf('Maren'));
    expect(html).toContain('Waits for your answer');
    expect(html).not.toContain('Ilse'); // has nothing new to say
    expect(stationTabs(snap, dock).find((t) => t.tab === 'contracts')!.badge).toBe('•');
    expect(newStationState().open).toBeNull();
  });

  it('shows the message with its answers, then the reply and the gift', () => {
    const before = personHtml(game({ maren: { answers: [], waiting: true } }), maren, null);
    expect(before).toContain(maren.chapters[0].text[0]);
    expect(before.match(/data-answer=/g)).toHaveLength(2);
    const after = personHtml(game({ maren: { answers: [1] } }), maren, 0);
    expect(after).toContain(maren.chapters[0].answers[1].reply);
    expect(after).toContain('They gave you up to 20 fuel');
    expect(after).not.toContain('data-answer=');
  });

  it('ends each story by the answer that counted', () => {
    for (const p of PEOPLE) {
      const [a, b] = [0, 1].map((n) => textOf(p, 4, [1 - n, 1 - n, 1 - n, n]));
      expect(a).toEqual(p.chapters[4].endings![0]);
      expect(b).toEqual(p.chapters[4].endings![1]);
    }
    expect(personHtml(game({ rook: { answers: [0, 0, 0, 1, 0] } }), rook, null)).toContain('That was their story');
  });

  it('has texts that fit a phone', () => {
    for (const p of PEOPLE) {
      for (const c of p.chapters) {
        for (const text of c.endings ?? [c.text]) expect(text.join(' ').length, `${p.id}: ${c.title}`).toBeLessThan(430);
        for (const a of c.answers) expect(a.text.length, a.text).toBeLessThan(45);
        if (c.gift) expect(giftText(c)).not.toBe('');
      }
    }
  });
});
