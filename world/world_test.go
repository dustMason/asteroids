package world

import (
	"image"
	"image/color"
	"math"
	"sync"
	"testing"
	"time"
)

func TestLogicalWorldHeightAccountsForTallTerminalCells(t *testing.T) {
	if got, want := logicalWorldHeight(40), 80.0; got != want {
		t.Fatalf("logicalWorldHeight(40) = %v, want %v", got, want)
	}
}

func TestTerminalRowCompressesLogicalY(t *testing.T) {
	if got, want := terminalRow(40), 20.0; got != want {
		t.Fatalf("terminalRow(40) = %v, want %v", got, want)
	}
}

func TestPlayerJoinCentersPlayerInLogicalWorld(t *testing.T) {
	w := &World{
		W:       80,
		H:       40,
		players: make(map[string]*player),
	}

	w.PlayerJoin("player-id", "meep")

	p := w.players["player-id"]
	if p == nil {
		t.Fatal("PlayerJoin did not add player")
	}
	if got, want := p.pos.x, 40.0; got != want {
		t.Fatalf("player x = %v, want %v", got, want)
	}
	if got, want := p.pos.y, 40.0; got != want {
		t.Fatalf("player y = %v, want %v", got, want)
	}
}

func TestPlayerJoinUsesOpenSpotsForMultiplePlayers(t *testing.T) {
	w := &World{
		W:       80,
		H:       40,
		players: make(map[string]*player),
	}

	if !w.PlayerJoin("player-1", "player-1") {
		t.Fatal("first player join was rejected")
	}
	if !w.PlayerJoin("player-2", "player-2") {
		t.Fatal("second player join was rejected")
	}

	p1 := w.players["player-1"]
	p2 := w.players["player-2"]
	if p1.overlaps(&p2.body) {
		t.Fatal("second player spawned overlapping the first player")
	}
	if got := vectorDistance(*p1.pos, *p2.pos); got < playerSpawnClearance {
		t.Fatalf("player spawn distance = %v, want at least %v", got, playerSpawnClearance)
	}
}

func TestPlayerJoinAvoidsAsteroidsAtSpawnPoint(t *testing.T) {
	center := vector{x: 40, y: 40}
	a := newAsteroidWithSize(center, vector{}, asteroidSizeSmall)
	w := &World{
		W:         80,
		H:         40,
		players:   make(map[string]*player),
		asteroids: []*asteroid{a},
	}

	if !w.PlayerJoin("player-id", "meep") {
		t.Fatal("player join was rejected instead of using an open spawn")
	}

	p := w.players["player-id"]
	if p.overlaps(&a.body) {
		t.Fatal("player spawned overlapping an asteroid")
	}
	if got := vectorDistance(*p.pos, *a.pos); got < playerSpawnClearance+a.size.radius() {
		t.Fatalf("player-asteroid spawn distance = %v, want at least %v", got, playerSpawnClearance+a.size.radius())
	}
}

func TestPlayerJoinCapsWorldAtFourPlayers(t *testing.T) {
	w := &World{
		W:       80,
		H:       40,
		players: make(map[string]*player),
	}
	playerIDs := []string{"player-1", "player-2", "player-3", "player-4"}
	for _, id := range playerIDs {
		if !w.PlayerJoin(id, id) {
			t.Fatalf("PlayerJoin(%q) was rejected before the world was full", id)
		}
	}

	if w.PlayerJoin("player-5", "player-5") {
		t.Fatal("fifth distinct player was accepted")
	}
	if got := len(w.players); got != maxPlayers {
		t.Fatalf("player count = %v, want %v", got, maxPlayers)
	}
	if !w.PlayerJoin("player-1", "renamed") {
		t.Fatal("existing player reconnect was rejected when world was full")
	}
	if got, want := w.players["player-1"].name, "renamed"; got != want {
		t.Fatalf("player name = %q, want %q", got, want)
	}
}

func TestPlayerJoinAssignsDistinctReusableShipColors(t *testing.T) {
	w := &World{
		W:       80,
		H:       40,
		players: make(map[string]*player),
	}
	playerIDs := []string{"player-1", "player-2", "player-3", "player-4"}

	seenColors := make(map[string]bool)
	for _, id := range playerIDs {
		w.PlayerJoin(id, id)
		color := w.players[id].color
		if color == "" {
			t.Fatalf("%s has no assigned ship color", id)
		}
		if seenColors[color] {
			t.Fatalf("ship color %q was assigned more than once", color)
		}
		seenColors[color] = true
	}

	freedColor := w.players["player-2"].color
	w.DisconnectPlayer("player-2")
	w.PlayerJoin("player-5", "player-5")
	if got := w.players["player-5"].color; got != freedColor {
		t.Fatalf("new player color = %q, want freed color %q", got, freedColor)
	}
}

func TestOnPlayerDeathStoresCallback(t *testing.T) {
	w := &World{
		W:       80,
		H:       40,
		players: make(map[string]*player),
	}
	w.PlayerJoin("player-id", "meep")
	called := false

	w.OnPlayerDeath("player-id", func() {
		called = true
	})
	w.players["player-id"].onDeath()

	if !called {
		t.Fatal("death callback was not called")
	}
}

func TestPlayerAsteroidCollisionRemovesPlayerAndCallsDeathCallback(t *testing.T) {
	p := newPlayer("player-id", "meep", vector{x: 40, y: 40})
	a := testAsteroid(vector{x: 40, y: 40}, asteroidSizeLarge)
	w := &World{
		players:   map[string]*player{p.id: p},
		asteroids: []*asteroid{a},
	}
	calls := 0
	p.onDeath = func() {
		calls++
	}

	w.handlePlayerAsteroidCollisions()

	if _, ok := w.players[p.id]; ok {
		t.Fatal("dead player is still in the world")
	}
	if calls != 1 {
		t.Fatalf("death callback calls = %v, want 1", calls)
	}
	w.handlePlayerAsteroidCollisions()
	if calls != 1 {
		t.Fatalf("death callback calls after second pass = %v, want 1", calls)
	}
}

func TestPlayerAsteroidMissLeavesPlayerConnected(t *testing.T) {
	p := newPlayer("player-id", "meep", vector{x: 10, y: 10})
	a := testAsteroid(vector{x: 40, y: 40}, asteroidSizeLarge)
	w := &World{
		players:   map[string]*player{p.id: p},
		asteroids: []*asteroid{a},
	}
	called := false
	p.onDeath = func() {
		called = true
	}

	w.handlePlayerAsteroidCollisions()

	if _, ok := w.players[p.id]; !ok {
		t.Fatal("live player was removed from world")
	}
	if called {
		t.Fatal("death callback was called for a miss")
	}
}

func TestTickRunsPlayerDeathCallbackAfterUnlock(t *testing.T) {
	p := newPlayer("player-id", "meep", vector{x: 40, y: 40})
	a := testAsteroid(vector{x: 40, y: 40}, asteroidSizeLarge)
	w := &World{
		W:         80,
		H:         40,
		players:   map[string]*player{p.id: p},
		asteroids: []*asteroid{a},
	}
	callbackDone := make(chan struct{})
	w.OnPlayerDeath(p.id, func() {
		w.DisconnectPlayer(p.id)
		close(callbackDone)
	})

	tickDone := make(chan struct{})
	go func() {
		w.Tick(time.Now())
		close(tickDone)
	}()

	select {
	case <-tickDone:
	case <-time.After(time.Second):
		t.Fatal("Tick deadlocked while running player death callback")
	}
	select {
	case <-callbackDone:
	default:
		t.Fatal("death callback was not called")
	}
}

func TestWorldMethodsSynchronizeSharedState(t *testing.T) {
	w := &World{
		W:       80,
		H:       40,
		players: make(map[string]*player),
	}
	w.PlayerJoin("player-id", "meep")

	// This is primarily a race-detector regression test for simultaneous SSH
	// sessions rendering and controlling players while the world ticker mutates.
	actions := []func(){
		func() { w.Tick(time.Now()) },
		func() { _ = w.Render("player-id", "meep", w.W, w.H) },
		func() { _ = w.RenderWorldStatus() },
		func() {
			w.AcceleratePlayer(1, "player-id")
			w.RotatePlayer(1, "player-id")
			w.FirePlayer("player-id")
		},
		func() {
			w.PlayerJoin("visitor-id", "visitor")
			w.OnPlayerDeath("visitor-id", func() {})
			w.DisconnectPlayer("visitor-id")
		},
	}

	var wg sync.WaitGroup
	for _, action := range actions {
		action := action
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				action()
			}
		}()
	}
	wg.Wait()
}

func TestInBoundsUsesLogicalWorldHeight(t *testing.T) {
	w := &World{W: 80, H: 40}

	if !w.inBounds(79, 79) {
		t.Fatal("point inside logical world was marked out of bounds")
	}
	if w.inBounds(79, 80) {
		t.Fatal("point below logical world was marked in bounds")
	}
}

func TestRandomPointAndInwardVectorOnEdgeReturnsInwardNormal(t *testing.T) {
	w := &World{W: 80, H: 40}
	for i := 0; i < 200; i++ {
		pos, inward := w.randomPointAndInwardVectorOnEdge()

		switch {
		case pos.y == 0:
			if inward.x != 0 || inward.y != 1 {
				t.Fatalf("top-edge inward vector = %#v, want down", inward)
			}
		case pos.x == float64(w.W):
			if inward.x != -1 || inward.y != 0 {
				t.Fatalf("right-edge inward vector = %#v, want left", inward)
			}
		case pos.y == w.logicalHeight():
			if inward.x != 0 || inward.y != -1 {
				t.Fatalf("bottom-edge inward vector = %#v, want up", inward)
			}
		case pos.x == 0:
			if inward.x != 1 || inward.y != 0 {
				t.Fatalf("left-edge inward vector = %#v, want right", inward)
			}
		default:
			t.Fatalf("point %#v is not on a spawn edge", pos)
		}
	}
}

func TestAsteroidSpawnVectorAlwaysPointsInward(t *testing.T) {
	inwardVectors := []vector{
		{x: 0, y: 1},
		{x: -1, y: 0},
		{x: 0, y: -1},
		{x: 1, y: 0},
	}
	for _, inward := range inwardVectors {
		for i := 0; i < 200; i++ {
			vec := asteroidSpawnVector(inward, 0.2)
			if dot(vec, inward) <= 0 {
				t.Fatalf("spawn vector %#v did not point inward %#v", vec, inward)
			}
			if got, want := vec.length(), 0.2; math.Abs(got-want) > 0.001 {
				t.Fatalf("spawn vector length = %v, want %v", got, want)
			}
		}
	}
}

func TestAcceleratePlayerThrustsInTheBulletDirection(t *testing.T) {
	pos := vector{x: 40, y: 40}
	p := newPlayer("player-id", "meep", pos)
	w := &World{
		W:       80,
		H:       40,
		players: map[string]*player{p.id: p},
	}

	w.AcceleratePlayer(1, p.id)
	w.FirePlayer(p.id)

	if p.vec.y <= 0 {
		t.Fatalf("player y velocity = %v, want positive forward thrust", p.vec.y)
	}
	if len(w.bullets) != 1 {
		t.Fatalf("bullet count = %v, want 1", len(w.bullets))
	}
	if w.bullets[0].vec.y <= p.vec.y {
		t.Fatalf("bullet y velocity = %v, want faster than player y velocity %v", w.bullets[0].vec.y, p.vec.y)
	}
}

func dot(a, b vector) float64 {
	return a.x*b.x + a.y*b.y
}

func TestBulletAsteroidCollisionUsesBulletPositionAndSplitsAsteroid(t *testing.T) {
	a := testAsteroid(vector{x: 40, y: 40}, asteroidSizeLarge)
	b := newBullet(vector{x: 40, y: 40}, vector{}, "player-id")
	p := newPlayer("player-id", "meep", vector{})
	w := &World{
		asteroids: []*asteroid{a},
		bullets:   []*bullet{b},
		players:   map[string]*player{p.id: p},
	}

	w.handleAsteroidCollisions()

	if got, want := len(w.bullets), 0; got != want {
		t.Fatalf("bullet count = %v, want %v", got, want)
	}
	if got, want := len(w.asteroids), 2; got != want {
		t.Fatalf("asteroid count = %v, want %v", got, want)
	}
	for _, child := range w.asteroids {
		if child.size != asteroidSizeMedium {
			t.Fatalf("child size = %v, want medium", child.size)
		}
	}
	if got, want := p.Score(), 1; got != want {
		t.Fatalf("player score = %v, want %v", got, want)
	}
}

func TestBulletAsteroidMissKeepsBulletAndAsteroid(t *testing.T) {
	a := testAsteroid(vector{x: 40, y: 40}, asteroidSizeLarge)
	b := newBullet(vector{x: 60, y: 60}, vector{}, "player-id")
	w := &World{
		asteroids: []*asteroid{a},
		bullets:   []*bullet{b},
		players:   make(map[string]*player),
	}

	w.handleAsteroidCollisions()

	if got, want := len(w.bullets), 1; got != want {
		t.Fatalf("bullet count = %v, want %v", got, want)
	}
	if got, want := len(w.asteroids), 1; got != want {
		t.Fatalf("asteroid count = %v, want %v", got, want)
	}
	if w.asteroids[0] != a {
		t.Fatal("miss replaced asteroid")
	}
}

func TestSmallAsteroidHitDisappearsWithoutSplitting(t *testing.T) {
	a := testAsteroid(vector{x: 40, y: 40}, asteroidSizeSmall)
	b := newBullet(vector{x: 40, y: 40}, vector{}, "player-id")
	w := &World{
		asteroids: []*asteroid{a},
		bullets:   []*bullet{b},
		players:   make(map[string]*player),
	}

	w.handleAsteroidCollisions()

	if got, want := len(w.asteroids), 0; got != want {
		t.Fatalf("asteroid count = %v, want %v", got, want)
	}
	if got, want := len(w.bullets), 0; got != want {
		t.Fatalf("bullet count = %v, want %v", got, want)
	}
}

func TestAsteroidsSplitOneSizeAtATime(t *testing.T) {
	pos := vector{x: 40, y: 40}
	vec := vector{x: 0.1, y: 0.1}

	largeChildren := newAsteroidWithSize(pos, vec, asteroidSizeLarge).split()
	assertAsteroidChildren(t, largeChildren, asteroidSizeMedium)

	mediumChildren := newAsteroidWithSize(pos, vec, asteroidSizeMedium).split()
	assertAsteroidChildren(t, mediumChildren, asteroidSizeSmall)

	if smallChildren := newAsteroidWithSize(pos, vec, asteroidSizeSmall).split(); len(smallChildren) != 0 {
		t.Fatalf("small asteroid split into %v children, want 0", len(smallChildren))
	}
}

func TestOrganicAsteroidFormCreatesCenteredJaggedPolygon(t *testing.T) {
	jitterValues := []float64{0, 0.5, 1, 0.25}
	i := 0
	form := organicAsteroidForm(10, 4, func() float64 {
		value := jitterValues[i%len(jitterValues)]
		i++
		return value
	})

	if got, want := len(form), 4; got != want {
		t.Fatalf("form point count = %v, want %v", got, want)
	}
	expectedRadii := []float64{7.5, 9.25, 11, 8.375}
	for i, point := range form {
		if got, want := point.length(), expectedRadii[i]; math.Abs(got-want) > 0.001 {
			t.Fatalf("point %v radius = %v, want %v", i, got, want)
		}
	}
}

func testAsteroid(pos vector, size asteroidSize) *asteroid {
	vec := vector{}
	return &asteroid{
		size: size,
		body: body{
			form: []vector{
				{x: -5, y: -5},
				{x: 5, y: -5},
				{x: 5, y: 5},
				{x: -5, y: 5},
			},
			pos:     &pos,
			heading: &vector{0, 1},
			vec:     &vec,
		},
	}
}

func assertAsteroidChildren(t *testing.T, children []*asteroid, size asteroidSize) {
	t.Helper()
	if got, want := len(children), 2; got != want {
		t.Fatalf("child count = %v, want %v", got, want)
	}
	for _, child := range children {
		if child.size != size {
			t.Fatalf("child size = %v, want %v", child.size, size)
		}
		if len(child.form) != size.vertexCount() {
			t.Fatalf("child form point count = %v, want %v", len(child.form), size.vertexCount())
		}
	}
}

func TestBulletMasksRenderAsSingleBrailleDot(t *testing.T) {
	b := newBullet(vector{x: 40.6, y: 41.2}, vector{}, "player-id")
	w := &World{bullets: []*bullet{b}}

	masks := w.bulletMasks(80, 40)

	if got, want := len(masks), 1; got != want {
		t.Fatalf("bullet cell count = %v, want %v", got, want)
	}
	mask, ok := masks[terminalCell{x: 40, y: 20}]
	if !ok {
		t.Fatalf("bullet was not rendered in expected terminal cell: %#v", masks)
	}
	if got, want := mask, maskFromSubcells(t, [][2]int{{1, 2}}); got != want {
		t.Fatalf("bullet mask = %08b, want %08b", got, want)
	}
	if got, want := shapeGlyph(mask), "⠠"; got != want {
		t.Fatalf("bullet glyph = %q, want %q", got, want)
	}
}

func TestBulletCellMaskRejectsOutOfBoundsBullets(t *testing.T) {
	cases := []vector{
		{x: -0.1, y: 40},
		{x: 80, y: 40},
		{x: 40, y: -0.1},
		{x: 40, y: 80},
	}
	for _, pos := range cases {
		b := newBullet(pos, vector{}, "player-id")
		if cell, mask, ok := bulletCellMask(b, 80, 40); ok {
			t.Fatalf("bullet at %#v rendered into %#v with mask %08b", pos, cell, mask)
		}
	}
}

func TestBulletMasksMergeBulletsInTheSameTerminalCell(t *testing.T) {
	w := &World{bullets: []*bullet{
		newBullet(vector{x: 40.1, y: 40.1}, vector{}, "player-id"),
		newBullet(vector{x: 40.6, y: 41.9}, vector{}, "player-id"),
	}}

	masks := w.bulletMasks(80, 40)

	want := maskFromSubcells(t, [][2]int{{0, 0}, {1, 3}})
	if got := masks[terminalCell{x: 40, y: 20}]; got != want {
		t.Fatalf("merged bullet mask = %08b, want %08b", got, want)
	}
	if got, want := shapeGlyph(want), "⢁"; got != want {
		t.Fatalf("merged bullet glyph = %q, want %q", got, want)
	}
}

func TestShapeGlyphUsesGeneratedVisualFitMap(t *testing.T) {
	cases := []struct {
		mask  uint8
		glyph string
	}{
		{mask: 0x00, glyph: " "},
		{mask: 0xff, glyph: "⣿"},
		{mask: maskFromSubcells(t, [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}}), glyph: "⠛"},
		{mask: maskFromSubcells(t, [][2]int{{0, 2}, {1, 2}, {0, 3}, {1, 3}}), glyph: "⣤"},
		{mask: maskFromSubcells(t, [][2]int{{0, 0}}), glyph: "⠁"},
		{mask: maskFromSubcells(t, [][2]int{{0, 0}, {1, 1}, {0, 2}, {1, 3}}), glyph: "⢕"},
	}

	for _, tc := range cases {
		if got := shapeGlyph(tc.mask); got != tc.glyph {
			t.Fatalf("shapeGlyph(%08b) = %q, want %q", tc.mask, got, tc.glyph)
		}
	}
}

func TestLoadShapeGlyphsPreservesLeadingSpaceGlyph(t *testing.T) {
	glyphText := " "
	for i := 1; i < 256; i++ {
		glyphText += "⣿"
	}

	glyphs := loadShapeGlyphs(glyphText)

	if glyphs[0] != " " {
		t.Fatalf("first glyph = %q, want leading regular space", glyphs[0])
	}
	if glyphs[255] != "⣿" {
		t.Fatalf("last glyph = %q, want full braille cell", glyphs[255])
	}
}

func TestCellMaskSamplesTerminalCellAsTwoByFourSubcells(t *testing.T) {
	img := image.NewAlpha(image.Rect(0, 0, 2*renderGlyphWidth, 2*renderGlyphHeight))
	setSubcellAlpha(img, 1, 1, 0, 0, 0xffff)
	setSubcellAlpha(img, 1, 1, 1, 2, shapeMaskAlphaThreshold-1)
	setSubcellAlpha(img, 1, 1, 1, 3, 0xc000)

	mask, maxAlpha := cellMask(img, 1, 1)

	wantMask := maskFromSubcells(t, [][2]int{{0, 0}, {1, 3}})
	if mask != wantMask {
		t.Fatalf("cellMask mask = %08b, want %08b", mask, wantMask)
	}
	if maxAlpha != 0xffff {
		t.Fatalf("cellMask max alpha = %#04x, want 0xffff", maxAlpha)
	}
}

func maskFromSubcells(t *testing.T, subcells [][2]int) uint8 {
	t.Helper()
	var mask uint8
	for _, subcell := range subcells {
		x, y := subcell[0], subcell[1]
		if x < 0 || x >= renderGlyphWidth || y < 0 || y >= renderGlyphHeight {
			t.Fatalf("subcell out of bounds: %v", subcell)
		}
		mask |= 1 << rowMajorMaskBit(x, y)
	}
	return mask
}

func setSubcellAlpha(img *image.Alpha, cellX, cellY, subX, subY int, alpha uint16) {
	img.SetAlpha(
		cellX*renderGlyphWidth+subX,
		cellY*renderGlyphHeight+subY,
		color.Alpha{A: uint8(alpha / 0x101)},
	)
}

func TestTickWrapsPlayerAcrossRightAndBottomEdges(t *testing.T) {
	pos := vector{x: 79, y: 79}
	vec := vector{x: 2.5, y: 2.5}
	p := newPlayer("player-id", "meep", pos)
	p.vec = &vec
	w := &World{
		W:       80,
		H:       40,
		players: map[string]*player{p.id: p},
	}

	w.Tick(time.Now())

	if got, want := p.pos.x, 1.5; got != want {
		t.Fatalf("player x = %v, want %v", got, want)
	}
	if got, want := p.pos.y, 1.5; got != want {
		t.Fatalf("player y = %v, want %v", got, want)
	}
}

func TestTickWrapsPlayerAcrossLeftAndTopEdges(t *testing.T) {
	pos := vector{x: 1, y: 1}
	vec := vector{x: -2.5, y: -2.5}
	p := newPlayer("player-id", "meep", pos)
	p.vec = &vec
	w := &World{
		W:       80,
		H:       40,
		players: map[string]*player{p.id: p},
	}

	w.Tick(time.Now())

	if got, want := p.pos.x, 78.5; got != want {
		t.Fatalf("player x = %v, want %v", got, want)
	}
	if got, want := p.pos.y, 78.5; got != want {
		t.Fatalf("player y = %v, want %v", got, want)
	}
}
