// Package protocol is the language the game server and its clients speak over
// the WebSocket. Its clients are the browser game (exodustWeb's
// wwwroot/game/net.js and snapshot.js) and the load bot (../cmd/loadbot), and
// all of them are written from this one description: change it, its other
// readers and Version together.
//
// It imports nothing from the project, so that any client can use it.
// Package history: plan step 9 (2026-12-05) moved it here from
// cmd/server/protocol.go, so the load bot reads snapshots with the same code
// the server writes them with (Sergio's choice that day, on Claude's options).
//
// Versions: 2 (plan step 3) brought entities; 3 (step 5), keys relative to
// where you look; 4 (step 9), binary snapshots that carry only what changed
// near your Character; 5 (2026-12-06, leak 2), the map's pieces in the
// welcome; 6 (2026-12-10, plan step 12), the jump: the jump key, each
// entity's state (jumping or not) and each prefab's aim in the air; 7
// (2026-12-11, known bugs 3 and 4 in exodustWeb's KNOWN_BUGS.md), the same
// messages with new meanings: on the ground a body faces where its driver
// looks ("yaw"), so a phone sends the way its stick points as the yaw, with
// forward held; and state 1 is any time in the air, a fall as much as a jump;
// 8 (2026-12-11, map documents version 3), the map's levels and wall runs in
// the welcome; 9 (2026-12-11, known bug 21: the landing styles), the "brace"
// key in inputs (Ctrl or C), state 2 (braking: braced and still sliding,
// which clients mark on the floor), and each prefab that braces saying so in
// the welcome; 10 (2026-12-15, the built map of ../MAPS.md), the map in the
// welcome as built: its bounds and the solids clients draw, no cells; 11
// (2026-12-28, plan step 22, ../GAMEPLAY.md), the "interact" key (E) in
// inputs, each interactable prefab's prompt and reach in the welcome, and the
// closing codes 4004 (travel) and 4005 (the character can't be loaded now);
// 12 (later that day, plan step 22's parts 5 to 7), the stats and items in the
// welcome, the "you" message (your own bars, statuses, bag and gold, sent
// when they change), and state 3, dead.
//
// Every message carries the version: JSON ones as "v", binary ones in their
// second byte. A page from before an update speaks an older one: the server
// closes it with CloseOldVersion, and the page asks the player to reload.
//
// Client -> server, as text:
//
//	first message  the token from exodustWeb (a JWT signed with the key both
//	               share, issued by TokenIssuer for TokenAudience)
//	then           Input, as JSON:
//	               {"v":11,"type":"input","seq":17,"forward":true,"back":false,
//	                "left":false,"right":true,"jump":false,"brace":false,
//	                "interact":false,"yaw":1073741824}
//	               every time the held keys change, and while the camera turns
//	               (at most once per tick). forward, back, left and right are
//	               W, S, A and D, relative to "yaw": where the player looks, a
//	               compass heading where a full turn is 2^32
//	               (../COORDINATES.md). On the ground the body turns to face
//	               the yaw, so A and D walk sideways and S walks backwards; a
//	               page whose camera can't turn (a phone's) sends where its
//	               stick points as the yaw, with forward held. A page sends
//	               nothing until its Character has shown up, and then starts
//	               from the way it faces, so a new Character doesn't turn
//	               before its player does. "jump" is Space: what counts is each
//	               press (up, then down), so a page sends it down and then up
//	               again, each as its own message. "brace" (since version 9)
//	               is held: the feet planted, braking hard, for a prefab with
//	               the Dynamic landing. "interact" (since version 11) is E,
//	               counted per press like "jump": the nearest interactable
//	               thing in reach in front of the body, on the ground (the
//	               welcome says which prefabs are, their prompt and reach).
//	               A missing field means false, or north.
//	               "seq" numbers the inputs of a connection 1, 2, 3…; an input
//	               whose seq is not above the last one is dropped (0: not
//	               numbered, as when typed by hand in the page's console).
//	               Anything else is ignored: input is a request, never a decision.
//
// Server -> client:
//
//	Welcome, as JSON text, once, after the token is accepted:
//	  {"v":11,"type":"welcome","you":3,"tickRate":30,"snapshotRate":30,
//	   "map":{"name":"Arena","bounds":[-7500,7500,-5000,5000],
//	          "solids":[{"look":"ground","box":[-7500,2500,0,5000,-50,1000]},
//	                    {"look":"edge","box":[-7550,2550,5000,5050,-50,1500]},
//	                    {"look":"fence","corners":[[0,0,-50],[2000,0,-50],...],"faces":[[0,2,1],...]}],
//	          "pieces":[[3,-5000,2500,1000,2],[3,0,2500,1000,1]]},
//	   "prefabs":[{"id":1,"name":"character","model":"keshin-chibi","airAim":715827882,"brace":true},
//	              {"id":2,"name":"cave-door","model":"cave-door","interact":{"prompt":"Enter","reach":2000}},
//	              {"id":3,"name":"stone-block","model":"stone-block"}]}
//	  "you" is your player number: the entity whose player is "you" is yours.
//	  "snapshotRate" is how many snapshots come per second. "map" is the map
//	  being played, as built (since version 10; until then the map editor's
//	  grid, which clients rebuilt): "bounds" is its rectangle seen from above,
//	  [west, east, south, north] in whole millimetres; "solids" are the solids
//	  clients draw, each with its "look" (what to draw it as, by name:
//	  "ground" for floors, whose tops are floor and sides cliffs, "edge" for
//	  the kerbs that show where the map ends, "fence" for walls with a height;
//	  each client picks the art, and draws a look it doesn't know plainly) and
//	  its shape in whole millimetres: a "box", [west, east, south, north,
//	  bottom, top], or a hull, its "corners" as [x, y, z] and its "faces" as
//	  the indices of their corners, counter-clockwise seen from outside.
//	  Solids that only collide, like the endless walls at the map's edges, are
//	  not sent: their collisions are the server's. Then its pieces: the static
//	  props it is built from, which never change and never come in snapshots.
//	  Each piece is [prefab, x, y, z, turns]: a prefab id from "prefabs", where
//	  it stands in whole millimetres, and which way it faces in quarter turns
//	  clockwise from north (0 north, 1 east, 2 south, 3 west).
//	  Only the pieces clients draw are listed; their collisions are the
//	  server's. "prefabs" says what each prefab is drawn
//	  as: a model name, never a file ("" for a prefab nobody sees). Which file
//	  draws a name, its version and its detail are each client's business (the
//	  browser asks exodustWeb for its list). "airAim", for a prefab that
//	  jumps, is how far its aim may turn from where its body faces while it
//	  is in the air (a jump or a fall), either way, as an angle where a full
//	  turn is 2^32 (2^31, a half turn: no limit). The server keeps the aim
//	  within it; a client keeps its camera within it too, so what you see is
//	  where you aim. "brace" (since version 9) is true for a prefab that
//	  braces when its driver holds the brace key: phones show it a button.
//	  "interact" (since version 11), for a prefab E reaches: what players
//	  read for it ("prompt") and how far its origin reaches, in whole
//	  millimetres ("reach"); in front means within 60° of where the body
//	  faces. A client shows the prompt when one is in reach; the server
//	  decides what E reaches.
//	Snapshot, binary, snapshotRate times per second (snapshot.go): what
//	  changed near your Character since the snapshot before. A keyframe (the
//	  first one, or after one had to be dropped) carries everything near it.
//
// Closing codes (the WebSocket close frame), besides the standard ones; 4000
// to 4999 are free for each application to define:
//
//	4000  CloseReplaced: the same account opened the game in another tab, and
//	      only one tab per player may play. Don't reconnect.
//	4001  CloseMapChanged: the realm switched to another map (or a new version
//	      of it, or of a prefab it uses). The new one is already running:
//	      reconnect.
//	4002  CloseFull: the instance has no room. Don't reconnect at once.
//	4003  CloseOldVersion: the client speaks another protocol version. Reload.
//	4004  CloseTravel (since version 11): your Character went to another map
//	      (a door, a teleport). Reconnect at once, without reloading the page:
//	      the server sends you there, and a new welcome brings its map.
//	4005  CloseUnavailable (since version 11): your character can't be loaded
//	      right now (exodustWeb didn't answer). Reconnect in a few seconds.
package protocol

// Version is the version of the messages, sent in every one of them.
const Version = 12

// Closing codes.
const (
	CloseReplaced    = 4000
	CloseMapChanged  = 4001
	CloseFull        = 4002
	CloseOldVersion  = 4003
	CloseTravel      = 4004
	CloseUnavailable = 4005
)

// The token every connection starts with: a JWT, HS256, from TokenIssuer
// (exodustWeb's GameController.Token) to TokenAudience (the game server).
const (
	TokenIssuer   = "exodust-web"
	TokenAudience = "exodust-game"
)

// Input is what a client sends when its held keys or its yaw change.
type Input struct {
	V        int    `json:"v"`
	Type     string `json:"type"` // "input"
	Seq      uint64 `json:"seq"`
	Forward  bool   `json:"forward"`
	Back     bool   `json:"back"`
	Left     bool   `json:"left"`
	Right    bool   `json:"right"`
	Jump     bool   `json:"jump"`
	Brace    bool   `json:"brace"`    // since version 9: held, the feet planted (Ctrl or C)
	Interact bool   `json:"interact"` // since version 11: E, counted per press
	Yaw      uint32 `json:"yaw"`
}

// Welcome is the first message a client receives.
type Welcome struct {
	V            int      `json:"v"`
	Type         string   `json:"type"` // "welcome"
	You          uint32   `json:"you"`
	TickRate     int      `json:"tickRate"`
	SnapshotRate int      `json:"snapshotRate"`
	Map          Map      `json:"map"`
	Prefabs      []Prefab `json:"prefabs"`

	// Since version 12: the game's stats and items, in the order "you" messages give them.
	Stats []StatInfo `json:"stats"`
	Items []ItemInfo `json:"items"`
}

// StatInfo is what a client reads of a stat: its name, what players read, whether it is a bar
// (a current value under a maximum: HP, stamina) and whether players see it.
type StatInfo struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Bar         bool   `json:"bar"`
	Shown       bool   `json:"shown"`
}

// ItemInfo is what a client reads of an item: its name, what players read, its rarity, how many
// fit in a slot, and what it is drawn as on the ground (a model's name; "": none).
type ItemInfo struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Rarity      string `json:"rarity"`
	MaxStack    int    `json:"maxStack"`
	Model       string `json:"model,omitempty"`
}

// You is what a player's own screen shows of its Character (since version 12), as JSON text,
// sent when it changes: each stat's value (a bar's maximum) and a bar's current value, in the
// welcome's order of stats (in thousandths); its statuses (words); its bag (slots that hold
// something: the slot, the item's place in the welcome's items, how many); its carried gold, its
// bank and its WarTokens (a currency of its run's own, since 2026-12-28); and whether it is dead.
//
//	{"v":12,"type":"you","values":[100000,...],"bars":[87500,...],"statuses":["burning"],
//	 "bag":[[0,3,12],[4,1,1]],"gold":120,"bank":40,"warTokens":3,"dead":false}
type You struct {
	V         int      `json:"v"`
	Type      string   `json:"type"` // "you"
	Values    []int64  `json:"values"`
	Bars      []int64  `json:"bars"`
	Statuses  []string `json:"statuses"`
	Bag       [][3]int `json:"bag"`
	Gold      int64    `json:"gold"`
	Bank      int64    `json:"bank"`
	WarTokens int64    `json:"warTokens"`
	Dead      bool     `json:"dead"`
}

// Map is the map being played, for drawing, as built (since version 10): the
// solids clients draw, from the same built map the server collides against,
// and the pieces the clients draw.
type Map struct {
	Name   string     `json:"name"`
	Bounds [4]int32   `json:"bounds"` // west, east, south, north, in mm
	Solids []Solid    `json:"solids"` // the ones clients draw
	Pieces [][5]int32 `json:"pieces"` // each [prefab, x mm, y mm, z mm, quarter turns from north]
}

// Solid is one solid of the map a client draws: a box, or a hull's corners
// and faces, in mm.
type Solid struct {
	Look    string     `json:"look"`              // what to draw it as: "ground", "edge", "fence"...
	Box     *[6]int32  `json:"box,omitempty"`     // west, east, south, north, bottom, top
	Corners [][3]int32 `json:"corners,omitempty"` // a hull's corners: x, y, z
	Faces   [][]int    `json:"faces,omitempty"`   // a hull's faces: corners' indices, counter-clockwise seen from outside
}

// Prefab tells a client what one prefab is drawn as. Snapshots name prefabs
// by ID alone, so these names travel once per connection, here.
type Prefab struct {
	ID    uint16 `json:"id"`
	Name  string `json:"name"`
	Model string `json:"model"` // a model name, such as "keshin-chibi"; the client picks the file

	// AirAim: in the air, how far the aim may turn from the body, either way
	// (a full turn is 2^32); left out for a prefab that doesn't jump.
	AirAim uint32 `json:"airAim,omitempty"`

	// Brace: it braces when its driver holds the brace key (since version 9);
	// left out for a prefab that doesn't.
	Brace bool `json:"brace,omitempty"`

	// Interact: E reaches it (since version 11); left out for a prefab E
	// doesn't reach.
	Interact *Interact `json:"interact,omitempty"`
}

// Interact is how E reaches a prefab's entities: what players read for it,
// and how far from its origin, in whole millimetres.
type Interact struct {
	Prompt string `json:"prompt"`
	Reach  int32  `json:"reach"`
}
