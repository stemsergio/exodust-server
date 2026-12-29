package sim

import (
	"testing"

	"exodust/server/physics"
)

// Tests of plan step 22's parts 5 to 7 (stats.go, effects.go, life.go, loot.go; ../GAMEPLAY.md),
// written by Claude on 2026-12-28 for Sergio to run. On the test Z (sim_test.go): the first
// Character appears in the middle of cell 0,0, at (-3, +1.5) m, facing south.

// gameplayContent is the test Z with HP and an apple, effects that burn, poison and stun, a chest
// 1 m south of where Characters appear (10 gold, 2 WarTokens, 3 apples), and an area over that
// spot whose script applies onEnter.
func gameplayContent(t *testing.T, onEnter string) *Content {
	t.Helper()
	chest := PrefabSpec{
		Name: "chest",
		Body: &BodySpec{Mode: "static"},
		Collider: &ColliderSpec{Shape: "box", WestMM: -400, EastMM: 400, SouthMM: -100, NorthMM: 100, TopMM: 600,
			Layer: "prop", CollidesWith: []string{"character"}, Active: true},
		Interactable: &InteractableSpec{Prompt: "Open", Enabled: true},
		Loot: &LootSpec{GoldMin: 10, GoldMax: 10, WarTokensMin: 2, WarTokensMax: 2,
			Items: []LootItemSpec{{Item: "apple", ChanceMilli: 1000, Min: 3, Max: 3}}},
	}
	var areas []AreaSpec
	if onEnter != "" {
		areas = []AreaSpec{{Name: "field", Kind: "trigger", Shape: "circle", XMM: -3000, YMM: 1500, RadiusMM: 1000,
			Scripts: []ScriptSpec{{When: "enter", Do: []ActionSpec{{Effect: onEnter}}}}}}
	}
	c, err := NewContent(ContentSpec{
		Level:   testLevel,
		Prefabs: append(builtinPrefabs(), chest),
		Spawns:  testZ.spawns,
		Placed:  []PlacementSpec{{Prefab: "chest", XMM: -3000, YMM: 500, HeadingMilliDeg: 180_000}},
		Areas:   areas,
		Stats:   []StatSpec{{Name: "hp", Kind: "bar", BaseMilli: 100_000, MaxMilli: 1_000_000}},
		Effects: []EffectSpec{
			{Name: "burn", Duration: "instant", Modifiers: []ModifierSpec{{Stat: "hp", Op: "add", ValueMilli: -30_000}}},
			{Name: "doom", Duration: "instant", Modifiers: []ModifierSpec{{Stat: "hp", Op: "add", ValueMilli: -500_000}}},
			{Name: "poison", Duration: "timed", SecondsMilli: 3000, PeriodMilli: 1000, Modifiers: []ModifierSpec{{Stat: "hp", Op: "add", ValueMilli: -10_000}}},
			{Name: "stun", Duration: "timed", SecondsMilli: 1000, Status: "stunned"},
		},
		Items: []ItemSpec{{Name: "apple", MaxStack: 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// hpOf returns player p's Character's HP, in whole units.
func hpOf(t *testing.T, c *Content, s *State, p PlayerID) int64 {
	t.Helper()
	hud, ok := s.HUDOf(c, p)
	if !ok || !hud.HasStats {
		t.Fatalf("player %d has no Character with stats", p)
	}
	return int64(hud.Stats.Bar[c.engine.hp] / physics.One)
}

func TestAnEffectHurtsWhoEntersAnArea(t *testing.T) {
	c := gameplayContent(t, "burn")
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1}})
	if hp := hpOf(t, c, s, 1); hp != 70 {
		t.Fatalf("after the burn: %d HP, want 70", hp)
	}
}

func TestDamageOverTimeRepeatsUntilItEnds(t *testing.T) {
	c := gameplayContent(t, "poison")
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1}})
	for range 4 * TickRate {
		Tick(c, s, nil)
	}
	// Every second for 3 s: its repeats at 1 s and 2 s land before it ends at 3 s.
	if hp := hpOf(t, c, s, 1); hp != 80 && hp != 70 {
		t.Fatalf("after 3 s of poison: %d HP, want 80 or 70 (its last repeat and its end on the same tick)", hp)
	}
}

func TestDeathSplitsTheCarriedGoldInThirdsAndTheCharacterComesBack(t *testing.T) {
	c := gameplayContent(t, "doom")
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1, Faction: 2, Bag: &BagContents{Gold: 11, Bank: 4, WarTokens: 7}}})
	// 11 carried: 3 on the ground, 3 lost, 5 to the bank (what doesn't divide by three).
	gold := eventsOf(s.Events, EventGold)
	if len(eventsOf(s.Events, EventDied)) != 1 || len(gold) != 1 || gold[0].Gold != -11 || gold[0].Bank != 5 {
		t.Fatalf("doomed: died %d times, gold events %+v; want one death, -11 carried and +5 banked", len(eventsOf(s.Events, EventDied)), gold)
	}
	hud, _ := s.HUDOf(c, 1)
	if !hud.Dead || hud.Bag.Gold != 0 || hud.Bag.Bank != 9 || hud.Bag.WarTokens != 7 {
		t.Fatalf("after death: dead %v, carried %d, bank %d, WarTokens %d; want dead, 0, 9, 7", hud.Dead, hud.Bag.Gold, hud.Bag.Bank, hud.Bag.WarTokens)
	}
	bags := 0
	for r := range s.loots.rows {
		if pool := s.loots.rows[r]; pool.Gold == 3 && pool.Owner == 1 && pool.OwnerFaction == 2 {
			bags++
		}
	}
	if bags != 1 {
		t.Fatalf("%d bags of 3 gold of player 1's on the ground, want 1", bags)
	}
	for range respawnTicks {
		Tick(c, s, nil)
	}
	if hud, _ := s.HUDOf(c, 1); hud.Dead || hpOf(t, c, s, 1) != 100 {
		t.Fatalf("after %d ticks: dead %v, %d HP; want alive and full", respawnTicks, hud.Dead, hpOf(t, c, s, 1))
	}
}

func TestAChestGivesItsOpenerItsLoot(t *testing.T) {
	c := gameplayContent(t, "")
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1}})
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Pressed: KeyInteract, Yaw: physics.HalfTurn}})
	hud, _ := s.HUDOf(c, 1)
	if hud.Bag.Gold != 10 || hud.Bag.WarTokens != 2 || hud.Bag.Slots[0].Count != 3 || hud.Bag.Slots[0].Item != 1 {
		t.Fatalf("after opening the chest: %d gold, %d WarTokens, slot 0 %+v; want 10, 2 and 3 apples", hud.Bag.Gold, hud.Bag.WarTokens, hud.Bag.Slots[0])
	}
	if items := eventsOf(s.Events, EventItem); len(items) != 1 || items[0].Stack.ID == (ItemID{}) {
		t.Fatalf("item events %+v; want one, with an id", items)
	}
}

func TestLootOpensByShareOverTime(t *testing.T) {
	pool := Loot{OpenedAt: 0, SharesCount: 2}
	pool.Shares[0] = Share{Player: 1, Thousandths: 600}
	pool.Shares[1] = Share{Player: 2, Thousandths: 100}
	if !pool.mayLoot(1, 0, 0) || pool.mayLoot(2, 0, 0) || pool.mayLoot(3, 0, 0) {
		t.Fatal("at once: only the first to hit may loot")
	}
	at := int64(lootCountdownTicks * 400 / 500) // the bar reaches 100 after 20 s
	if !pool.mayLoot(2, 0, at) || pool.mayLoot(3, 0, at) {
		t.Fatal("after 20 s: the helper with 100 may loot, nobody else")
	}
	if !pool.mayLoot(3, 0, lootCountdownTicks) {
		t.Fatal("after 25 s: anyone may loot")
	}
}

func TestNeitherYouNorYourFactionLootYourGold(t *testing.T) {
	later := int64(lootCountdownTicks + 1) // when anyone else may
	pool := Loot{OpenedAt: 0, Owner: 1, OwnerFaction: 2}
	if pool.mayLoot(1, 2, later) || pool.mayLoot(5, 2, later) || !pool.mayLoot(6, 3, later) || !pool.mayLoot(7, 0, later) {
		t.Fatal("a bag of player 1's, of faction 2: not for 1 nor faction 2, for anyone else")
	}
	pool.OwnerFaction = 0
	if pool.mayLoot(1, 0, later) || !pool.mayLoot(5, 0, later) {
		t.Fatal("a bag of player 1's, of no faction: not for 1, for anyone else")
	}
}

func TestTheSmallerFactionGetsUpToTwice(t *testing.T) {
	online := func(a, b int) (o [MaxFactions]int) { o[1], o[2] = a, b; return }
	for _, tc := range []struct {
		a, b int
		f    uint8
		want physics.Fixed
	}{
		{80, 20, 2, physics.FromInt(2)},
		{90, 10, 2, physics.FromInt(2)}, // at most 2x
		{65, 35, 2, physics.FromMM(1500)},
		{50, 50, 2, physics.One},
		{80, 20, 1, physics.One}, // the larger: none
		{80, 0, 1, physics.One},  // a single faction online: none
		{80, 20, 0, physics.One}, // no faction: none
	} {
		if got := FactionBonus(online(tc.a, tc.b), tc.f); got != tc.want {
			t.Errorf("%d-%d, faction %d: bonus %v, want %v", tc.a, tc.b, tc.f, got, tc.want)
		}
	}
}

func TestTheBonusGrowsWhatIsLooted(t *testing.T) {
	c := gameplayContent(t, "")
	s := NewState(c)
	var bonus [MaxFactions]physics.Fixed
	bonus[1] = physics.FromMM(1500)
	Tick(c, s, []Input{{Kind: Balance, Bonus: &bonus}, {Kind: Join, Player: 1, Faction: 1}})
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Pressed: KeyInteract, Yaw: physics.HalfTurn}})
	if hud, _ := s.HUDOf(c, 1); hud.Bag.Gold != 15 || hud.Bag.WarTokens != 3 {
		t.Fatalf("with 1.5x: %d gold and %d WarTokens, want 15 and 3", hud.Bag.Gold, hud.Bag.WarTokens)
	}
}

func TestTheFirstHitGetsHalfAndDamageTheRest(t *testing.T) {
	l := Life{FirstHit: 7, Count: 2}
	l.Ledger[0] = Hurt{Who: 7, Player: 1, Damage: physics.FromInt(20)}
	l.Ledger[1] = Hurt{Who: 8, Player: 2, Damage: physics.FromInt(80)}
	sh := l.shares()
	if sh.count != 2 || sh.list[0].Thousandths != 600 || sh.list[1].Thousandths != 400 {
		t.Fatalf("shares %+v; want 600 for the first hit (500 + 100) and 400", sh.list[:sh.count])
	}
}

func TestAStunnedBodyDoesNotWalk(t *testing.T) {
	c := gameplayContent(t, "stun")
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1}})
	before := posOf(t, s, 1)
	Tick(c, s, []Input{{Kind: Hold, Player: 1, Keys: KeyForward, Yaw: physics.HalfTurn}})
	for range 10 {
		Tick(c, s, nil)
	}
	if after := posOf(t, s, 1); after.Y != before.Y {
		t.Fatalf("stunned, it walked from y %v to %v", before.Y, after.Y)
	}
}

// Final check, 2026-12-28: a Character leaving the world says what it carried, for the server to
// keep until exodustWeb has saved it; and a dead body sets nothing off.

func TestATravellerLeavesWithItsBag(t *testing.T) {
	travel := []ScriptSpec{{When: "enter", Do: []ActionSpec{{Travel: &TravelSpec{Map: 12}}}}}
	c := contentWith(t, nil, []AreaSpec{{Name: "portal", Kind: "trigger", Shape: "circle", XMM: -3000, YMM: 1500, RadiusMM: 1000, Scripts: travel}})
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1, Bag: &BagContents{Gold: 42, Bank: 7, WarTokens: 3}}})
	if d := s.Departed; len(d) != 1 || d[0].Player != 1 || d[0].Bag.Gold != 42 || d[0].Bag.Bank != 7 || d[0].Bag.WarTokens != 3 {
		t.Fatalf("departed %+v; want player 1 leaving with 42 gold, 7 in the bank and 3 WarTokens", d)
	}
	Tick(c, s, nil)
	if len(s.Departed) != 0 {
		t.Fatalf("a tick later, departed %+v; want none", s.Departed)
	}
}

func TestTheDeadSetNothingOff(t *testing.T) {
	c := gameplayContent(t, "doom") // it dies on its first tick, inside the field
	s := NewState(c)
	Tick(c, s, []Input{{Kind: Join, Player: 1}})
	id := s.players[1]
	if !s.isDead(id) {
		t.Fatal("doomed, it should be dead")
	}
	if s.mayTrigger(WhoPlayers, id) || s.mayTrigger(WhoAnyone, id) {
		t.Fatal("a dead body sets scripts off")
	}
}
