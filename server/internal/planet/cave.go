package planet

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

// Underground: levels of six rooms on a map of 13 by 9 hexes. A crew walks in on foot, sees only the
// room it is in, and spends air instead of power.

const (
	roomsAcross = 3
	roomsDown   = 2
	roomCount   = roomsAcross * roomsDown
	roomSize    = 3
)

var caveWidth, caveHeight = catalog.Expeditions.Cave.Width, catalog.Expeditions.Cave.Height

func caveNear(hex int) []int { return Neighbors(hex, caveWidth, caveHeight, false) }

// caveRoom is the room a hex lies in, or -1 for walls and the ways between rooms.
func caveRoom(hex int) int {
	row, col := hex/caveWidth, hex%caveWidth
	if row%(roomSize+1) == 0 || col%(roomSize+1) == 0 {
		return -1
	}
	return row/(roomSize+1)*roomsAcross + col/(roomSize+1)
}

// roomsAt has a bit for each room seen from a hex: its own, or both beside a way between two.
func roomsAt(hex int) int {
	if r := caveRoom(hex); r >= 0 {
		return 1 << r
	}
	seen := 0
	for _, h := range caveNear(hex) {
		if r := caveRoom(h); r >= 0 {
			seen |= 1 << r
		}
	}
	return seen
}

type caveLevel catalog.CaveLevel

func (l *caveLevel) set(hex int, c byte) { l.Tiles = setChar(l.Tiles, hex, c) }

type cave struct{ *catalog.CaveState }

func under(e *catalog.Expedition) cave { return cave{e.Under} }

// newCave digs all levels at once, so that the way back is the way in.
func newCave(kind string, seed uint32) *catalog.CaveState {
	def, rng := catalog.UnderKinds[kind], prng.NewSeededRng(seed)
	u := &catalog.CaveState{Kind: kind}
	levels := rng.Int(def.Levels[0], def.Levels[1])
	for i := range levels {
		u.Levels = append(u.Levels, digLevel(def, rng, i, i == levels-1))
	}
	u.Hex = indexByte(u.Levels[0].Tiles, 'E')
	return u
}

func indexByte(s string, c byte) int { return slices.Index([]byte(s), c) }

func digLevel(def catalog.UnderDef, rng *prng.SeededRng, depth int, last bool) catalog.CaveLevel {
	tiles := make([]byte, caveWidth*caveHeight)
	rooms := make([][]int, roomCount)
	for hex := range tiles {
		tiles[hex] = '#'
		if r := caveRoom(hex); r >= 0 {
			tiles[hex] = '.'
			rooms[r] = append(rooms[r], hex)
		}
	}
	shuffle := func(list []int) {
		for i := len(list) - 1; i > 0; i-- {
			j := rng.Int(0, i)
			list[i], list[j] = list[j], list[i]
		}
	}

	// Ways between neighbouring rooms: enough to reach them all, and now and then one more.
	type way struct{ a, b, hex int }
	var ways []way
	for r := range roomCount {
		row, col := r/roomsAcross*(roomSize+1), r%roomsAcross*(roomSize+1)
		if r%roomsAcross < roomsAcross-1 {
			ways = append(ways, way{r, r + 1, (row+rng.Int(1, roomSize))*caveWidth + col + roomSize + 1})
		}
		if r+roomsAcross < roomCount { // not the first column, whose hex would touch only the wall above
			ways = append(ways, way{r, r + roomsAcross, (row+roomSize+1)*caveWidth + col + rng.Int(2, roomSize)})
		}
	}
	order := make([]int, len(ways))
	for i := range order {
		order[i] = i
	}
	shuffle(order)
	group := []int{0, 1, 2, 3, 4, 5}
	joined := make([][]int, roomCount)
	open := map[int]way{}
	for _, i := range order {
		w := ways[i]
		if group[w.a] == group[w.b] && rng.Int(1, 100) > 35 {
			continue
		}
		old, now := group[w.b], group[w.a]
		for r := range group {
			if group[r] == old {
				group[r] = now
			}
		}
		joined[w.a], joined[w.b] = append(joined[w.a], w.b), append(joined[w.b], w.a)
		tiles[w.hex], open[w.hex] = '.', w
	}

	// The end is the room furthest from the start, so that no other room lies behind it.
	start := rng.Int(0, roomCount-1)
	far := map[int]int{start: 0}
	end, queue := start, []int{start}
	for len(queue) > 0 {
		at := queue[0]
		queue, end = queue[1:], at
		for _, r := range joined[at] {
			if _, seen := far[r]; !seen {
				far[r] = far[at] + 1
				queue = append(queue, r)
			}
		}
	}
	free := func(room int) int {
		var out []int
		for _, h := range rooms[room] {
			if tiles[h] == '.' {
				out = append(out, h)
			}
		}
		return prng.Pick(rng, out)
	}
	tiles[free(start)] = 'E'
	switch {
	case !last:
		tiles[free(end)] = '>'
	case len(def.Core) > 0:
		tiles[free(end)] = 'X'
	}
	if def.Cells > 0 {
		for hex := range tiles { // in order, not as the map has them
			if w, ok := open[hex]; ok && (w.a == end || w.b == end) {
				tiles[hex] = 'D'
			}
		}
	}

	var between []int
	for r := range roomCount {
		if r != start && r != end {
			between = append(between, r)
		}
	}
	put := func(c byte, n int, where []int) {
		shuffle(where)
		for i := range n {
			tiles[free(where[i%len(where)])] = c
		}
	}
	put('c', def.Cells, slices.Clone(between))
	inside := append(slices.Clone(between), end)
	put('f', def.Finds+depth, slices.Clone(inside))
	put('m', def.Mimics, slices.Clone(inside))
	put('a', def.Air, slices.Clone(between))

	// Rocks and slow ground, as long as everything can still be reached.
	closed := parts(tiles, true)
	for hex := range tiles {
		if tiles[hex] != '.' || caveRoom(hex) < 0 {
			continue
		}
		roll := rng.Int(1, 100)
		if roll <= def.Rocks {
			if tiles[hex] = '#'; parts(tiles, true) > closed || parts(tiles, false) > 1 {
				tiles[hex] = '.'
			}
		} else if roll <= def.Rocks+def.Slow {
			tiles[hex] = '~'
		}
	}
	l := catalog.CaveLevel{Tiles: string(tiles), Creatures: []catalog.CaveCreature{}}
	l.Seen = roomsAt(indexByte(l.Tiles, 'E'))
	if def.Creatures > 0 {
		shuffle(inside)
		for i := range def.Creatures + depth {
			var spots []int
			for _, h := range rooms[inside[i%len(inside)]] {
				if (tiles[h] == '.' || tiles[h] == '~') && !slices.ContainsFunc(l.Creatures, func(c catalog.CaveCreature) bool { return c.Hex == h }) {
					spots = append(spots, h)
				}
			}
			if len(spots) > 0 {
				l.Creatures = append(l.Creatures, catalog.CaveCreature{Hex: prng.Pick(rng, spots)})
			}
		}
	}
	return l
}

// parts counts the pieces a level falls into, with its doors shut or not.
func parts(tiles []byte, shut bool) int {
	n, seen := 0, map[int]bool{}
	open := func(h int) bool { return tiles[h] != '#' && (!shut || tiles[h] != 'D') && !seen[h] }
	for from := range tiles {
		if !open(from) {
			continue
		}
		n++
		seen[from] = true
		for queue := []int{from}; len(queue) > 0; {
			at := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			for _, h := range caveNear(at) {
				if open(h) {
					seen[h] = true
					queue = append(queue, h)
				}
			}
		}
	}
	return n
}

func enterCave(g *Ground, e *catalog.Expedition, kind string) Result {
	r := catalog.Expeditions.Rules
	if e.Power < r.EntryPower {
		return refuse("That takes %d power.", r.EntryPower)
	}
	e.Power -= r.EntryPower
	u := newCave(kind, g.Luck(fmt.Sprintf("under:%d:%d", e.Trip, e.Turn)))
	u.MaxAir = catalog.Expeditions.Cave.Air + habits(e, func(h catalog.CrewHabit) int { return h.Air })
	for id, n := range e.Items {
		u.MaxAir += n * catalog.CrewItems[id].Air
	}
	u.Air = u.MaxAir
	e.Under, e.Site = u, nil
	g.Record.Used = append(g.Record.Used, e.Hex)
	reach(e, catalog.GoalSites, 1)
	if len(u.Levels) == 1 {
		reach(e, catalog.GoalUnder, 1)
		e.Deep = u.Kind
	}
	e.Log = "One after the other, you climb down."
	return Result{}
}

func (u cave) level() *caveLevel { return (*caveLevel)(&u.Levels[u.Level]) }

func (u cave) creatureAt(hex int) bool {
	return slices.ContainsFunc(u.level().Creatures, func(c catalog.CaveCreature) bool { return !c.Gone && c.Hex == hex })
}

func tileAir(c byte) int {
	if c == '~' {
		return catalog.Expeditions.Cave.SlowCost
	}
	return 1
}

// flare drives off the creatures in sight, and lights up the rooms next to them.
func (u cave) flare() {
	l, here := u.level(), roomsAt(u.Hex)
	for i := range l.Creatures {
		if roomsAt(l.Creatures[i].Hex)&here != 0 {
			l.Creatures[i].Gone = true
		}
	}
	for hex := range l.Tiles {
		if l.Tiles[hex] != '#' && caveRoom(hex) < 0 && roomsAt(hex)&here != 0 {
			l.Seen |= roomsAt(hex)
		}
	}
}

// MoveCrew takes one step underground. Stepping on a way up or down takes it.
func MoveCrew(g *Ground, e *catalog.Expedition, hex int, hallEmpty bool) Result {
	if e.Under == nil {
		return refuse("Your crew is not underground.")
	}
	if e.Site != nil {
		return refuse("Decide what to do here first.")
	}
	u, rules := under(e), catalog.Expeditions.Cave
	if !slices.Contains(caveNear(u.Hex), hex) {
		return refuse("One step at a time.")
	}
	l := u.level()
	tile := l.Tiles[hex]
	if tile == '#' {
		return refuse("Solid rock.")
	}
	e.Steps++
	switch {
	case u.creatureAt(hex):
		cost := rules.DriveOff
		if fit(e, catalog.RoleGuard) != nil {
			cost /= 2
		}
		u.Air -= cost // even the last of it, or a crew in a dead end could never leave
		for i := range l.Creatures {
			l.Creatures[i].Gone = l.Creatures[i].Gone || l.Creatures[i].Hex == hex
		}
		e.Log = "Noise, light and boots. It is gone."
		return u.creaturesMove(g, e)
	case tile == 'D' && u.Cells > 0:
		u.Cells--
		u.Air--
		l.set(hex, 'O')
		e.Log = "The cell clicks in, and the door slides open."
		return u.creaturesMove(g, e)
	case tile == 'D' && fit(e, catalog.RoleEngineer) != nil:
		if u.Air < rules.ForceDoor {
			return refuse("Forcing the door takes %d air.", rules.ForceDoor)
		}
		u.Air -= rules.ForceDoor
		l.set(hex, 'O')
		e.Log = firstName(*fit(e, catalog.RoleEngineer)) + " forces the door."
		return u.creaturesMove(g, e)
	case tile == 'D':
		return refuse("The door needs a power cell, or an Engineer.")
	}
	u.Air -= tileAir(tile)
	u.Hex, e.Log = hex, ""
	l.Seen |= roomsAt(hex)
	switch tile {
	case 'E':
		if u.Level == 0 {
			return leaveCave(g, e, "Daylight.", Result{})
		}
		u.Level--
		u.Hex = indexByte(u.level().Tiles, '>')
		e.Log = "Back up."
		return surfaceIfOutOfAir(g, e, Result{})
	case '>':
		u.Level++
		u.Hex = indexByte(u.level().Tiles, 'E')
		u.level().Seen |= roomsAt(u.Hex)
		e.Log = "Further down."
		if u.Level == len(u.Levels)-1 {
			reach(e, catalog.GoalUnder, 1)
			e.Deep = u.Kind
		}
		return surfaceIfOutOfAir(g, e, Result{})
	case 'c':
		u.Cells++
		l.set(hex, '.')
		e.Log = "A power cell, still warm."
	case 'a':
		u.Air = min(u.MaxAir, u.Air+rules.AirPocket)
		l.set(hex, '.')
		e.Log = "Good air. Everyone breathes out."
	case 'f', 'm':
		id := catalog.FindMimic
		if tile == 'f' {
			var defs []catalog.CrewPlace
			for _, p := range catalog.Expeditions.Finds {
				if slices.Contains(p.Under, u.Kind) {
					defs = append(defs, p)
				}
			}
			id = pickWeighted(luck(g, e), defs, func(p catalog.CrewPlace) int { return p.Weight }).ID
		}
		e.Site = &id
	case 'X':
		l.set(hex, '.')
		if hallEmpty {
			e.Log = "Someone reached the core before you. It is empty."
			break
		}
		def := catalog.UnderKinds[u.Kind]
		e.Log = def.CoreText + load(e, rollLoot(luck(g, e), def.Core, g.Planet))
		res := u.creaturesMove(g, e)
		res.HallOpened = true
		return res
	}
	return u.creaturesMove(g, e)
}

// creaturesMove gives them a turn after every second one of the crew.
func (u cave) creaturesMove(g *Ground, e *catalog.Expedition) Result {
	u.Turn++
	rules := catalog.Expeditions.Cave
	if u.Turn%2 == 0 {
		sight := rules.Sight
		if fit(e, catalog.RoleGuard) != nil {
			sight--
		}
		l := u.level()
		for i := range l.Creatures {
			c := &l.Creatures[i]
			if c.Gone {
				continue
			}
			far := Distance(c.Hex, u.Hex, caveWidth, false)
			if far == 1 {
				u.Air -= rules.Strike
				e.Log += " The " + strings.ToLower(catalog.UnderKinds[u.Kind].Creature) + " drives you back. You lose air."
				continue
			}
			var steps []int
			for _, h := range caveNear(c.Hex) {
				if t := l.Tiles[h]; (t == '.' || t == '~' || t == 'O') && h != u.Hex && !u.creatureAt(h) {
					steps = append(steps, h)
				}
			}
			if len(steps) == 0 {
				continue
			}
			to := steps[int(luck(g, e).Next()*float64(len(steps)))]
			if far <= sight {
				for _, h := range steps {
					if Distance(h, u.Hex, caveWidth, false) < far {
						to = h
						break
					}
				}
			} else if caveRoom(to) != caveRoom(c.Hex) {
				continue // it stays in its room unless it hunts
			}
			c.Hex = to
		}
	}
	return surfaceIfOutOfAir(g, e, Result{})
}

// surfaceIfOutOfAir brings the crew up without what they carried. It costs nobody their life.
func surfaceIfOutOfAir(g *Ground, e *catalog.Expedition, res Result) Result {
	if len(e.Crew) == 0 {
		e.Under = nil
		return checkCrew(g, e, res)
	}
	if e.Under == nil || e.Under.Air > 0 {
		return res
	}
	clear(e.Haul)
	said := e.Log
	return leaveCave(g, e, said+" The air runs out. Everyone makes it up, but whatever you had not stored stays below.", res)
}

func leaveCave(g *Ground, e *catalog.Expedition, log string, res Result) Result {
	e.Under, e.Site, e.Log = nil, nil, log
	if g.atCamp(e) {
		store(e)
	}
	return checkCrew(g, e, res)
}

// wayOut is the air it takes from here to the surface.
func (u cave) wayOut() int {
	total, from := 0, u.Hex
	for level := u.Level; level >= 0; level-- {
		tiles := u.Levels[level].Tiles
		total += airBetween(tiles, from, indexByte(tiles, 'E'))
		if level > 0 {
			from = indexByte(u.Levels[level-1].Tiles, '>')
		}
	}
	return total
}

func airBetween(tiles string, from, to int) int {
	cost, open := map[int]int{from: 0}, []int{from}
	for len(open) > 0 {
		best := 0
		for i := range open {
			if cost[open[i]] < cost[open[best]] {
				best = i
			}
		}
		at := open[best]
		open = slices.Delete(open, best, best+1)
		if at == to {
			break
		}
		for _, h := range caveNear(at) {
			if tiles[h] == '#' || tiles[h] == 'D' {
				continue
			}
			sum := cost[at] + tileAir(tiles[h])
			if old, seen := cost[h]; !seen || sum < old {
				if !seen {
					open = append(open, h)
				}
				cost[h] = sum
			}
		}
	}
	return cost[to]
}

// CaveView leaves out what the crew has not seen, so a modified client cannot show it.
func CaveView(e *catalog.Expedition) *catalog.CaveView {
	if e.Under == nil {
		return nil
	}
	u := under(e)
	l, here, knowsRock := u.level(), roomsAt(u.Hex), fit(e, catalog.RoleGeologist) != nil
	tiles := make([]byte, len(l.Tiles))
	for hex := range tiles {
		c := l.Tiles[hex]
		switch {
		case roomsAt(hex)&l.Seen == 0:
			c = '?'
		case c == 'm' && !knowsRock:
			c = 'f'
		}
		tiles[hex] = c
	}
	v := &catalog.CaveView{Kind: u.Kind, Width: caveWidth, Height: caveHeight, Tiles: string(tiles), Level: u.Level, Levels: len(u.Levels),
		Hex: u.Hex, Air: u.Air, MaxAir: u.MaxAir, Cells: u.Cells, WayOut: u.wayOut(), Creatures: []int{}, Moving: u.Turn%2 == 1}
	for _, c := range l.Creatures {
		if !c.Gone && roomsAt(c.Hex)&here != 0 {
			v.Creatures = append(v.Creatures, c.Hex)
		}
	}
	return v
}
