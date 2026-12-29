# Exodust — Map geometry (map documents version 3, and the built map)

> **Authorship**: written by Claude on 2026-12-11, for known bugs 7 and 8 in exodustWeb's
> `KNOWN_BUGS.md` (Sergio's wish list for chapter 1, Claude's review of the code that day). That day
> Sergio asked to start with map geometry and not to be asked anything; Claude brought three options
> here with its recommendation, the layered grid, and Sergio chose it ("yes, build it"), with the
> smaller choices as Claude proposed them. Later that day Claude built its first two steps and
> rewrote this file as the format's description. The options for area events (bug 9) at the end are
> Claude's, for Sergio to choose. On 2026-12-15 Sergio decided that the grid's limits are the
> editor's alone and the game plays a built map ("The built map" below); Claude reviewed the code
> against it, wrote the findings and the options there, and reordered the steps. Later that day
> Sergio chose convex solids first ("sólidos primero"), and Claude built step 3 and rewrote "The
> built map" as its description; the review stays, as the reason for it. Then Sergio said to go on
> with the diagonals, and Claude built half cells (step 4's first part: the editor, the builder,
> the documents' check), its smaller choices Claude's.

## Where it stands

| Step (the order chosen with the format) | Status |
|---|---|
| 1. The format in exodustWeb and the Go server: levels, cliffs, wall runs, areas, played with today's physics | written 2026-12-11 (Claude); go vet; Go tests written, not run |
| 2. The editor's tools for them, and the browser drawing them (protocol version 8) | written 2026-12-11 (Claude); JS parses, and the editor and `level.js` passed throwaway checks in Node with a fake page; exodustWeb not built, not run in a browser |
| 3. The built map (Sergio, 2026-12-15, below): the server and the browser get one piece of world geometry built from the document, and physics shapes at any angle with a sweep that slides along them | written 2026-12-15 (Claude), on convex solids (Sergio's choice); go vet, JS parses, and `level.js` and a port of the builder to Node passed throwaway checks (the builder makes exactly the server's built-in Z, and 300 random grids keep their floors, walls, kerbs and corners right); Go tests written, not run; exodustWeb not built (`BuiltMap.cs` is untried), not run in a browser |
| 4. Diagonal half cells, as the editor's tools and the builder's hulls | written 2026-12-15 (Claude); JS parses, and a port of the builder to Node passed throwaway checks (7 500 random grids with half cells and levels: no wall over any floor, every edge and cut walled, kerbs, closed convex hulls, spawn points on their floor; it caught a joined cut cutting 7 cm into a neighbour's floor, fixed); Go tests written, not run; exodustWeb not built, not run in a browser |
| 5. Ramps, and steps the controller walks up (physics M8, known bug 13); pieces at any heading | next |

## The built map (Sergio, 2026-12-15)

Sergio's decision: the grid's limits (5 m cells, levels, 45° half cells) are the editor's alone. The
game, server and browser, plays the map built into one piece, like any game's map: not for the
player's sake, but so the engine never inherits the editor's limits.

**Review of the code that day (Claude): the grid reaches the game.**
- Already right: physics knows only boxes, through its `StaticWorld` contract, never cells;
  snapshots, entities, spawn points and pieces are in world coordinates.
- exodustWeb's internal API hands the server the editor's document: nothing is built.
- The server plays the grid itself (`sim/world.go`, `pieces.go`): boxes kept per cell, the cells as
  the index of walls and pieces, the floor as a height per cell (`GroundAt`: one floor per point, so
  nothing stands under a floor but piece boxes), spawn heights and the default spawns from cells,
  the guard's "over the floor" (`cmd/server/brains.go`), the world edge from the grid's bounds.
- Protocol 8 sends the cells, levels and wall runs, and the browser (`level.js`) rebuilds walls,
  posts and wall runs with its own copy of the server's rules, and reads the floor per cell for the
  camera and the brace's marks.
- The old step 3 would have put the editor's 45° into physics, though a sweep that slides along a
  slanted face costs the same at any angle.

**The fix**, chosen as below and built the same day. The document is built into a map of world
geometry with no cells, and only the editor and its builder know the grid. Claude's reading of "the
builder", to confirm: exodustWeb builds the map when the game server asks for it (no table
changes), so a later way of making maps (Blender, brushes, terrain) changes nothing in the game.

**Options for Sergio: the shapes of the built map.** He chose convex solids, first ("sólidos
primero"), once Claude told him the two can live together: a triangle mesh may join later, as a
second kind of shape.

| | How | Pros | Cons |
|---|---|---|---|
| **Convex solids** (Claude's recommendation; chosen) | Each solid is a convex shape given by its corners in whole millimetres: a box, a wedge, a prism cut at any angle. Physics sweeps a body's box against their faces and slides along them, as Quake and Source do with their brushes | Every shape the editor makes is one (blocks, walls, half cells, ramps), and any angle later costs nothing new; floors, bridges and overhangs are solids too, so `GroundAt` goes; deterministic in fixed point; pieces may face any heading | A new sweep in physics (the old step 3 needed one anyway); the builder merges neighbouring cells into few solids, so bodies find no seams |
| **Triangle mesh** | The map is triangles, for collisions and drawing alike | The most general: anything modelled in Blender, as it is | The heaviest sweep, and the hardest to keep exact; bodies catch on the edges between triangles unless the engine handles them; the editor's flat shapes gain nothing |

Either way, other kinds of shape (terrain heights, meshes from Blender) can join the same static
world later, and the editor keeps its grid.

**The built map, as built** (exodustWeb's `Models/BuiltMap.cs`: the shape and `MapBuilder`):

```json
{"schemaVersion":1,"bounds":{"west":-7.5,"east":7.5,"south":-5,"north":5},"maxPlayers":100,
 "solids":[{"look":"ground","box":[-7.5,2.5,0,5,-0.05,0]},
           {"box":[-7.55,2.55,5,5.05,-11,1001]},
           {"look":"edge","collides":false,"box":[-7.55,2.55,5,5.05,-0.05,0.5]},
           {"look":"fence","corners":[[5,-4,-0.05],[5,-2,-0.05],[3,-2,-0.05],[5,-4,1],[5,-2,1],[3,-2,1]],
            "faces":[[0,2,1],[3,4,5],[0,1,4,3],[1,2,5,4],[2,0,3,5]]}],
 "spawns":[{"x":-5,"y":2.5,"z":0,"heading":180}],
 "entities":[...],"pieces":[...],"areas":[...]}
```

- **Solids**, in metres: a box, `[west, east, south, north, bottom, top]`, or a hull, its corners
  `[x, y, z]` and its faces, the indices of their corners counter-clockwise seen from outside. A
  solid collides unless `collides` is false, and is drawn when it has a `look`: `ground` (floors:
  tops floor, sides cliffs), `edge` (the kerbs that show where the map ends) or `fence` (walls with
  a height). Each client picks the art for a look, as for models, and draws one it doesn't know
  plainly. The server checks every hull: closed, convex, flat faces turned outwards, with volume.
- **What the builder makes**: floor slabs, the cells of one level merged into rectangles, from 5 cm
  under the ground plane up to their level (a raised one's sides are the cliffs); the edges, runs
  along each line, each an endless wall that isn't drawn and a kerb 0.5 m high that doesn't
  collide, a run along X reaching 5 cm past an outside corner to close it; wall runs, as fences or
  endless walls with their kerbs; and, for a map without spawn points, one in the middle of every
  floor cell (on a half cell, the middle of the circle that fits in it).
- **Half cells** (since 2026-12-15): a triangular slab, and along the cut an endless wall with its
  kerb, inside the empty half, 7 cm along its sides (5 cm across the cut), all hulls. A half cell's
  floor runs along the two sides that meet at its square corner: a neighbour's wall facing one of
  its other two sides keeps out of its floor, cut along the diagonal. Cuts that line up corner to
  corner, of one shape and level, make one wall, unless the floor of the cell beyond their shared
  corner, on the empty side, reaches it (the wall would cut into it there). Ramps (step 5) will be
  hulls too.
- **Things**: spawn points, entities and pieces with every height as it is, from the ground plane;
  areas as the editor wrote them.
- **The server** (`cmd/server/content.go` reads it, `sim/world.go` checks it) keeps the solids that
  collide, with the pieces' boxes, in a static world indexed by cells of 4 m of its own
  (`sim/pieces.go`). Physics (`physics/solid.go`, `sweep.go`) sweeps a body along the axes, exactly
  as before, wherever only boxes are near; near a hull it moves the body along its step to the first
  face and slides along it, stopping 0.12 mm short of faces not square to the axes. Floors are
  solids: the ground's height under each point (`GroundAt`) is gone.
- **The browser** gets the solids it draws in the welcome (protocol 10; the endless walls stay on
  the server) and draws one mesh per look (`wwwroot/game/level.js`), the floor's lines every metre
  of the world, and reads the floor under a Character from the floors' tops at or below its feet.

## The layered grid

The editor's format (the game plays it built, above). The grid of 5 m cells stays, and each cell
gains a height and, later, a shape, as in Warcraft III, StarCraft or tile-based RPGs. Everything
else (stairs, rocks, houses, odd angles) stays pieces.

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
- **Cliffs**: a raised cell is a solid block up to its level (the builder's slab). You stand on it,
  and where it meets a lower cell its side stops you. Nothing is stored for them.
- **Wall runs** (optional): straight walls along the grid's lines, from corner to corner, north to
  south or west to east, 5 cm thick and centred on their line, reaching 2.5 cm past their ends so two
  runs meeting at a corner leave no gap. Each rises `height` metres (0.05 to 100) above the higher
  floor beside it, piece by piece along the run, or is `endless`, like the map's edges.
- **The map's edges** (floor next to empty) stay endless walls, which the builder makes.
- **Areas** (optional, up to 1 000): a name of their own (like a prefab's: `exit`, `camp-2`), a kind
  (`spawn`, `goal` or `trigger`), and a rectangle (`width` by `depth`, 0.25 m to 1 km) or a circle
  (`radius`, 0.25 to 500 m) around `x`, `y`, which must be inside the map. Seen from above they reach
  every height. The server checks them and keeps them; nothing uses them yet (bug 9 below).
- **Heights of things**: an entity's or a piece's `z` is its height above the floor under it, as the
  docs always said: on a raised cell, above its level. Spawn points stand on the floor under them.
  The builder turns both into heights from the ground plane.
- **Half cells** (since 2026-12-15): cut along a diagonal, named by the corner that keeps the
  floor in the numpad's directions (`7` north-west, `9` north-east, `1` south-west, `3`
  south-east). The editor's Paint brush puts down the shape the Floor section (or the keys 5, 7, 9,
  1 and 3) chooses; a chosen cell's shape can be changed in its properties. A half cell has a
  level like any other.
- **Coming in step 5**, part of version 3 but refused until the game plays them: ramps, by the side
  they rise towards (`8` north, `6` east, `2` south, `4` west).
- **Version 2 maps** read as version 3 with every cell at level 0 and no walls or areas.

Where each part lives: exodustWeb's `Models/MapDocument.cs` and `MapRules.cs` (the document and its
limits), the map editor (`wwwroot/maps/editor.js`: the Height brush, the Walls and Areas sections),
and `Models/BuiltMap.cs` (the builder). The game sees only the built map (above).

## Bug 8: geometry that is not square to the axes

Chosen with the layered grid on 2026-12-11: **45° first**, physics learning a wall along a 45° line.
Overruled by Sergio's decision of 2026-12-15 (the built map, above): 45° stays a limit of the
editor, and physics gets shapes at any angle.

## Bug 9: area events, options for Sergio

Spawn areas, goal areas and triggers need to know who is inside, and world rules and brains need to
hear "entered" and "left". How the tick reports that shapes everything built on it. Aggro radii are
the NPCs' own (their brains', bug 17), not the map's.

| | How | Pros | Cons |
|---|---|---|---|
| **Membership in the state, events derived** (Claude's recommendation) | Each tick, after physics, sim finds which areas each body stands in (the areas indexed by cells, as the static world's solids are) and keeps, per area, who is inside. It also writes that tick's "entered" and "left" into a list in the state, cleared every tick | World rules read the events in the same tick, in order; brains read who is inside from their frame, so a brain that skipped frames misses nothing; replays stay exact; a few lookups per body per tick | Two things to keep in step (the membership and the events) |
| **Events only** | The same "entered" and "left", kept in a queue the server hands to brains | One concept | A brain that skips frames loses events, unless the server keeps them for it; "who is in the goal now?" has to be rebuilt from history |
| **Areas as physics zones** | Each area is a body with its zone switch on; physics reports overlaps as contacts, and sim turns them into "entered" and "left" | Uses the layers and masks there are; an area could move with an entity | Thousands of static areas would cost physics work every tick; contacts are overlaps, not changes, so sim still diffs them |

Recommended: the first. Its smaller choices, Claude's defaults: a body is in an area when its origin
(under its middle) is; only driven entities count at first (Characters and NPCs); events carry the
tick, the area and the entity.

**Chosen on 2026-12-28**, with plan step 22 (Sergio accepted Claude's recommendations that day,
`GAMEPLAY.md`): the first, built the same day (`sim/events.go`; scripts on areas react to it,
`sim/scripts.go`). Areas of kind spawn gained an optional facing and, in the built map, the
height of the floor under their centre (`z`): where a travel arrives.

## The choice of 2026-12-11

Three ways to describe a map's shape were weighed:

- **The layered grid** (chosen): heights, cliffs, 45° diagonals and ramps on the grid; compact, a 2D
  editor, cheap physics, pathfinding over the cells.
- **Blockout brushes**: solid shapes at any position, size and angle, as in Hammer or ProBuilder.
  Any shape, but a general sweep, a navigation mesh and an editor that turns and stacks shapes.
- **Terrain heightfield**: heights at the grid's corners, gentle slopes; no sharp steps or diagonal
  walls, which were what Sergio asked for.
