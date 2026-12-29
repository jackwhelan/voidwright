package planet

import (
	"fmt"
	"slices"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/prng"
)

func setChar(s string, i int, c byte) string { return s[:i] + string(c) + s[i+1:] }

var vaultWalls = []int{3, 6, 9}

func roomTiles(room, width, height int) []int {
	from, to := 1, width-2
	if room > 0 {
		from = vaultWalls[room-1] + 1
	}
	if room < len(vaultWalls) {
		to = vaultWalls[room] - 1
	}
	var out []int
	for r := 1; r < height-1; r++ {
		for c := from; c <= to; c++ {
			out = append(out, r*width+c)
		}
	}
	return out
}

// NewVault lays out rooms from left to right, each behind a door. One cell is always enough to
// walk on, and the last door takes more.
func NewVault(seed uint32) *catalog.VaultState {
	r := catalog.Planets.Vault
	rng := prng.NewSeededRng(seed)
	v := &catalog.VaultState{Width: r.Width, Height: r.Height, DoorCosts: map[int]int{}, TurnsLeft: r.Turns}
	tiles := make([]byte, r.Width*r.Height)
	for i := range tiles {
		row, col := i/r.Width, i%r.Width
		tiles[i] = '.'
		if row == 0 || row == r.Height-1 || col == 0 || col == r.Width-1 || slices.Contains(vaultWalls, col) {
			tiles[i] = '#'
		}
	}
	v.Tiles = string(tiles)
	for i, col := range vaultWalls {
		hex := rng.Int(1, r.Height-2)*r.Width + col
		v.Tiles = setChar(v.Tiles, hex, 'D')
		v.DoorCosts[hex] = 1
		if i == len(vaultWalls)-1 {
			v.DoorCosts[hex] = r.FinalDoorCost
		}
	}
	// Broken walls inside the rooms, as long as every room stays in one piece and its doors reachable.
	for room := range 3 {
		for _, hex := range roomTiles(room, r.Width, r.Height) {
			if rng.Int(1, 100) > r.WallPercent {
				continue
			}
			if next := setChar(v.Tiles, hex, '#'); roomIsWhole(next, r.Width, r.Height, roomTiles(room, r.Width, r.Height)) {
				v.Tiles = next
			}
		}
	}
	free := func(room int) []int {
		return slices.DeleteFunc(roomTiles(room, r.Width, r.Height), func(h int) bool { return v.Tiles[h] != '.' })
	}
	v.Hex = prng.Pick(rng, free(0))
	v.Tiles = setChar(v.Tiles, v.Hex, 'E')
	for room := range 3 {
		v.Tiles = setChar(v.Tiles, prng.Pick(rng, free(room)), 'c')
	}
	v.Tiles = setChar(v.Tiles, prng.Pick(rng, free(3)), 'X')
	for _, room := range []int{1, 2} {
		hex := prng.Pick(rng, free(room))
		v.Guards = append(v.Guards, catalog.VaultGuard{Hex: hex, Room: room, GoingDown: rng.Next() < 0.5})
	}
	return v
}

func roomIsWhole(tiles string, width, height int, room []int) bool {
	var open []int
	for _, h := range room {
		if tiles[h] != '#' {
			open = append(open, h)
		}
	}
	if len(open) < 4 {
		return false
	}
	seen, queue := map[int]bool{open[0]: true}, []int{open[0]}
	for len(queue) > 0 {
		at := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, h := range Neighbors(at, width, height, false) {
			if tiles[h] != '#' && !seen[h] && slices.Contains(room, h) {
				seen[h] = true
				queue = append(queue, h)
			}
		}
	}
	if len(seen) != len(open) {
		return false
	}
	// Doors beside this room must still touch it.
	for h := range len(tiles) {
		if tiles[h] != 'D' {
			continue
		}
		beside, reachable := false, false
		for _, x := range Neighbors(h, width, height, false) {
			if slices.Contains(room, x) {
				beside = true
				reachable = reachable || tiles[x] != '#'
			}
		}
		if beside && !reachable {
			return false
		}
	}
	return true
}

type vaultResult struct {
	err    string
	won    bool
	hits   int
	closed bool // out of turns
}

// stepVault plays one turn. Guards move on every second turn.
func stepVault(v *catalog.VaultState, action string, hex int) vaultResult {
	guardAt := func(h int) *catalog.VaultGuard {
		for i := range v.Guards {
			if v.Guards[i].Hex == h && !v.Guards[i].Disabled {
				return &v.Guards[i]
			}
		}
		return nil
	}
	if action != "wait" && !slices.Contains(Neighbors(v.Hex, v.Width, v.Height, false), hex) {
		return vaultResult{err: "That is out of reach."}
	}
	switch action {
	case "move":
		if v.Tiles[hex] == '#' {
			return vaultResult{err: "A wall is in the way."}
		}
		if v.Tiles[hex] == 'D' {
			return vaultResult{err: "The door has no power."}
		}
		if guardAt(hex) != nil {
			return vaultResult{err: "A guard is in the way."}
		}
		v.Hex = hex
		if v.Tiles[hex] == 'c' {
			v.Cells++
			v.Tiles = setChar(v.Tiles, hex, '.')
		}
		if v.Tiles[hex] == 'X' {
			return vaultResult{won: true}
		}
	case "power":
		if g := guardAt(hex); g != nil {
			if v.Cells < 1 {
				return vaultResult{err: "You need a power cell to overload a guard."}
			}
			v.Cells--
			g.Disabled = true
		} else if v.Tiles[hex] == 'D' {
			if v.Cells < v.DoorCosts[hex] {
				return vaultResult{err: fmt.Sprintf("This door needs %d power cells.", v.DoorCosts[hex])}
			}
			v.Cells -= v.DoorCosts[hex]
			v.Tiles = setChar(v.Tiles, hex, 'O')
		} else if v.Tiles[hex] == 'O' {
			v.Cells += v.DoorCosts[hex]
			v.Tiles = setChar(v.Tiles, hex, 'D')
		} else {
			return vaultResult{err: "Nothing there takes power."}
		}
	}
	v.TurnsLeft--
	hits := 0
	if v.TurnsLeft%2 == 0 {
		for i := range v.Guards {
			if !v.Guards[i].Disabled && moveGuard(v, i) {
				hits++
			}
		}
	}
	return vaultResult{hits: hits, closed: v.TurnsLeft <= 0}
}

// moveGuard strikes if the rover is next to the guard, closes in if it sees it, and otherwise
// walks its room.
func moveGuard(v *catalog.VaultState, i int) bool {
	g := &v.Guards[i]
	far := Distance(g.Hex, v.Hex, v.Width, false)
	if far == 1 {
		return true
	}
	steps := slices.DeleteFunc(Neighbors(g.Hex, v.Width, v.Height, false), func(h int) bool {
		return v.Tiles[h] == '#' || v.Tiles[h] == 'D' || h == v.Hex ||
			slices.ContainsFunc(v.Guards, func(o catalog.VaultGuard) bool { return o.Hex == h })
	})
	if far <= catalog.Planets.Vault.GuardSight {
		for _, h := range steps {
			if Distance(h, v.Hex, v.Width, false) < far {
				g.Hex = h
				break
			}
		}
		return false
	}
	want := g.Hex/v.Width - 1
	if g.GoingDown {
		want += 2
	}
	for _, h := range steps {
		if v.Tiles[h] != 'O' && h/v.Width == want {
			g.Hex = h
			return false
		}
	}
	g.GoingDown = !g.GoingDown
	return false
}
