# Exodust — Map geometry (map documents version 3)

> **Authorship**: written by Claude on 2026-12-11, for known bugs 7 and 8 in exodustWeb's
> `KNOWN_BUGS.md` (Sergio's wish list for chapter 1, Claude's review of the code that day). That day
> Sergio asked to start with map geometry and not to be asked anything; Claude brought three options
> here with its recommendation, the layered grid, and Sergio chose it ("yes, build it"), with the
> smaller choices as Claude proposed them. Later that day Claude built its first two steps and
> rewrote this file as the format's description. The options for area events (bug 9) at the end are
> Claude's, for Sergio to choose.

## Where it stands

| Step (the order chosen with the format) | Status |
|---|---|
| 1. The format in exodustWeb and the Go server: levels, cliffs, wall runs, areas, played with today's physics | written 2026-12-11 (Claude); go vet; Go tests written, not run |
| 2. The editor's tools for them, and the browser drawing them (protocol version 8) | written 2026-12-11 (Claude); JS parses, and the editor and `level.js` passed throwaway checks in Node with a fake page; exodustWeb not built, not run in a browser |
| 3. Diagonals: a new sweep that slides along a 45° wall, half cells, pieces at 8 headings | next |
| 4. Ramps, and steps the controller walks up (physics M8, known bug 13) | after 3 |

## The layered grid

The grid of 5 m cells stays, and each cell gains a height and, later, a shape, as in Warcraft III,
StarCraft or tile-based RPGs. Everything else (stairs, rocks, houses, odd angles) stays pieces.

```json
{"schemaVersion":3,"cellSizeMm":5000,"width":3,"depth":2,
 "floor":["##.",".##"],
 "levels":["040","000"],
 "walls":[{"x1":-7.5,"y1":0,"x2":-2.5,"y2":0,"height":1.5,"endless":false}],
 "areas":[{"name":"exit","kind":"goal","shape":"circle","x":5,"y":-2.5,"radius":2}],
 "maxPlayers":100,"spawns":[...],"entities":[...],"pieces":[...]}
```

- **Levels** (optional): one character per cell, in rows like the floor's: `0`-`9`, `a`-`z`,
  `A`-`Z`, levels 0 to 61, each a quarter metre (0 to 15.25 m). A 0.25 m step is one level; the
  built-in 1 m jump always clears 3 levels, and 4 only when its die rolls high. Missing: every cell
  at level 0. A level on an empty cell means nothing (the editor writes `0` there).
- **Cliffs**: a raised cell is a solid block from the ground plane up to its level. You stand on it,
  and where it meets a lower cell its side stops you. Nothing is stored for them.
- **Wall runs** (optional): straight walls along the grid's lines, from corner to corner, north to
  south or west to east, 5 cm thick and centred on their line, reaching 2.5 cm past their ends so two
  runs meeting at a corner leave no gap. Each rises `height` metres (0.05 to 100) above the higher
  floor beside it, piece by piece along the run, or is `endless`, like the map's edges.
- **The map's edges** (floor next to empty) stay endless walls, built from the grid as before.
- **Areas** (optional, up to 1 000): a name of their own (like a prefab's: `exit`, `camp-2`), a kind
  (`spawn`, `goal` or `trigger`), and a rectangle (`width` by `depth`, 0.25 m to 1 km) or a circle
  (`radius`, 0.25 to 500 m) around `x`, `y`, which must be inside the map. Seen from above they reach
  every height. The server checks them and keeps them; nothing uses them yet (bug 9 below).
- **Heights of things**: an entity's or a piece's `z` is its height above the floor under it, as the
  docs always said: on a raised cell, above its level. Spawn points stand on the floor under them.
- **Coming in steps 3 and 4**, part of version 3 but refused until the server plays them: half cells
  cut along a diagonal, named by the corner that keeps the floor in the numpad's directions (`7`
  north-west, `9` north-east, `1` south-west, `3` south-east), and ramps, by the side they rise
  towards (`8` north, `6` east, `2` south, `4` west).
- **Version 2 maps** read as version 3 with every cell at level 0 and no walls or areas.

Where each part lives: exodustWeb's `Models/MapDocument.cs` and `MapRules.cs` (the document and
its limits), the map editor (`wwwroot/maps/editor.js`: the Height brush, the Walls and Areas
sections), the server's `cmd/server/content.go` (reading it), `sim/world.go` (levels, cliffs, wall
runs) and `sim/areas.go`, and the browser's `wwwroot/game/level.js` (drawing it, from the welcome
of protocol version 8).

## Bug 8: geometry that is not square to the axes

Chosen with the layered grid: **45° first**. Physics learns one new shape, a wall along a 45° line,
and its sweep becomes "move to the first contact, then slide along it". Pieces may then face 8 ways.
Turned boxes at any angle can reuse that sweep later, if a map ever needs them; triangle meshes were
the heaviest option, and the hardest to keep exact.

## Bug 9: area events, options for Sergio

Spawn areas, goal areas and triggers need to know who is inside, and world rules and brains need to
hear "entered" and "left". How the tick reports that shapes everything built on it. Aggro radii are
the NPCs' own (their brains', bug 17), not the map's.

| | How | Pros | Cons |
|---|---|---|---|
| **Membership in the state, events derived** (Claude's recommendation) | Each tick, after physics, sim finds which areas each body stands in (the areas indexed by the level's cells, as the pieces are) and keeps, per area, who is inside. It also writes that tick's "entered" and "left" into a list in the state, cleared every tick | World rules read the events in the same tick, in order; brains read who is inside from their frame, so a brain that skipped frames misses nothing; replays stay exact; a few lookups per body per tick | Two things to keep in step (the membership and the events) |
| **Events only** | The same "entered" and "left", kept in a queue the server hands to brains | One concept | A brain that skips frames loses events, unless the server keeps them for it; "who is in the goal now?" has to be rebuilt from history |
| **Areas as physics zones** | Each area is a body with its zone switch on; physics reports overlaps as contacts, and sim turns them into "entered" and "left" | Uses the layers and masks there are; an area could move with an entity | Thousands of static areas would cost physics work every tick; contacts are overlaps, not changes, so sim still diffs them |

Recommended: the first. Its smaller choices, Claude's defaults: a body is in an area when its origin
(under its middle) is; only driven entities count at first (Characters and NPCs); events carry the
tick, the area and the entity.

## The choice of 2026-12-11

Three ways to describe a map's shape were weighed:

- **The layered grid** (chosen): heights, cliffs, 45° diagonals and ramps on the grid; compact, a 2D
  editor, cheap physics, pathfinding over the cells.
- **Blockout brushes**: solid shapes at any position, size and angle, as in Hammer or ProBuilder.
  Any shape, but a general sweep, a navigation mesh and an editor that turns and stacks shapes.
- **Terrain heightfield**: heights at the grid's corners, gentle slopes; no sharp steps or diagonal
  walls, which were what Sergio asked for.
