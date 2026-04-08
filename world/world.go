package world

import (
	"github.com/charmbracelet/lipgloss"
	vv "golang.org/x/image/vector"
	"image"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type World struct {
	sync.RWMutex
	W, H      int
	players   map[string]*player // map of player id => entity that points to that player
	asteroids []*asteroid
	bullets   []*bullet
	// lastTick   time.Time
}

const terminalCellAspectRatio = 2.0

// The board is laid out in terminal cells, but the game world uses square
// visual units. Most terminal cells are about twice as tall as they are wide.
func logicalWorldHeight(terminalHeight int) float64 {
	return float64(terminalHeight) * terminalCellAspectRatio
}

func terminalRow(y float64) float64 {
	return y / terminalCellAspectRatio
}

func wrapCoord(n, max float64) float64 {
	n = math.Mod(n, max)
	if n < 0 {
		n += max
	}
	return n
}

func (w *World) logicalHeight() float64 {
	return logicalWorldHeight(w.H)
}

func (w *World) Tick(t time.Time) {
	deathCallbacks := w.tick(t)
	runDeathCallbacks(deathCallbacks)
}

func (w *World) tick(t time.Time) []func() {
	w.Lock()
	defer w.Unlock()

	w.handleOutOfBoundsAsteroids() // remove asteroids that have flown off the board
	w.handleOutOfBoundsBullets()   // remove bullets that have flown off the board
	w.handleAsteroidCollisions()   // remove asteroids that have collided with a bullet

	for len(w.asteroids) < 6 {
		w.asteroids = append(w.asteroids, w.spawnAsteroid())
	}
	for _, a := range w.asteroids {
		a.tick()
	}
	for _, p := range w.players {
		p.tick()
		w.wrapPlayer(p)
	}
	deathCallbacks := w.handlePlayerAsteroidCollisionsLocked()
	for _, b := range w.bullets {
		b.tick()
	}
	return deathCallbacks
}

func (w *World) DisconnectPlayer(playerID string) {
	w.Lock()
	defer w.Unlock()
	delete(w.players, playerID)
}

func (w *World) PlayerJoin(playerID string, playerName string) bool {
	w.Lock()
	defer w.Unlock()
	p, ok := w.players[playerID]
	if !ok {
		if len(w.players) >= maxPlayers {
			return false
		}
		p = w.spawnPlayerLocked(playerID, playerName)
		if p == nil {
			return false
		}
		p.color = w.nextShipColorLocked()
		w.players[playerID] = p
	}
	p.name = playerName
	return true
}

func (w *World) spawnPlayerLocked(playerID, playerName string) *player {
	for _, pos := range w.playerSpawnCandidatesLocked() {
		p := newPlayer(playerID, playerName, pos)
		if w.playerSpawnOpenLocked(p) {
			return p
		}
	}

	for i := 0; i < playerSpawnRandomAttempts; i++ {
		p := newPlayer(playerID, playerName, w.randomPlayerSpawnPointLocked())
		if w.playerSpawnOpenLocked(p) {
			return p
		}
	}

	return nil
}

func (w *World) playerSpawnCandidatesLocked() []vector {
	width := float64(w.W)
	height := w.logicalHeight()
	return []vector{
		{x: width * 0.5, y: height * 0.5},
		{x: width * 0.5, y: height * 0.32},
		{x: width * 0.68, y: height * 0.5},
		{x: width * 0.5, y: height * 0.68},
		{x: width * 0.32, y: height * 0.5},
		{x: width * 0.32, y: height * 0.32},
		{x: width * 0.68, y: height * 0.32},
		{x: width * 0.68, y: height * 0.68},
		{x: width * 0.32, y: height * 0.68},
	}
}

func (w *World) randomPlayerSpawnPointLocked() vector {
	margin := playerSpawnClearance
	width := math.Max(float64(w.W), margin*2+1)
	height := math.Max(w.logicalHeight(), margin*2+1)
	return vector{
		x: margin + rand.Float64()*(width-margin*2),
		y: margin + rand.Float64()*(height-margin*2),
	}
}

func (w *World) playerSpawnOpenLocked(candidate *player) bool {
	for _, p := range w.players {
		if candidate.overlaps(&p.body) || vectorDistance(*candidate.pos, *p.pos) < playerSpawnClearance {
			return false
		}
	}
	for _, a := range w.asteroids {
		if candidate.overlaps(&a.body) || vectorDistance(*candidate.pos, *a.pos) < playerSpawnClearance+a.size.radius() {
			return false
		}
	}
	return true
}

func (w *World) OnPlayerDeath(playerID string, f func()) {
	w.Lock()
	defer w.Unlock()

	if p, ok := w.players[playerID]; ok {
		p.onDeath = f
	}
}

func (w *World) handlePlayerAsteroidCollisions() {
	deathCallbacks := w.handlePlayerAsteroidCollisionsLocked()
	runDeathCallbacks(deathCallbacks)
}

func (w *World) handlePlayerAsteroidCollisionsLocked() []func() {
	deadPlayerIDs := make([]string, 0)
	deathCallbacks := make([]func(), 0)

	for id, p := range w.players {
		if !w.playerHitsAsteroid(p) {
			continue
		}

		if p.onDeath != nil {
			deathCallbacks = append(deathCallbacks, p.onDeath)
		}
		deadPlayerIDs = append(deadPlayerIDs, id)
	}

	for _, id := range deadPlayerIDs {
		delete(w.players, id)
	}
	return deathCallbacks
}

func runDeathCallbacks(callbacks []func()) {
	for _, f := range callbacks {
		f()
	}
}

func (w *World) playerHitsAsteroid(p *player) bool {
	for _, a := range w.asteroids {
		if p.overlaps(&a.body) {
			return true
		}
	}
	return false
}

func (w *World) handleAsteroidCollisions() {
	destroyedAsteroids := make(map[*asteroid]bool)
	intactBullets := make([]*bullet, 0, len(w.bullets))
	newAsteroids := make([]*asteroid, 0)

	for _, b := range w.bullets {
		var hitAsteroid *asteroid
		for _, a := range w.asteroids {
			if destroyedAsteroids[a] {
				continue
			}
			if a.containsPoint(*b.pos) {
				hitAsteroid = a
				break
			}
		}

		if hitAsteroid == nil {
			intactBullets = append(intactBullets, b)
			continue
		}

		if p, ok := w.players[b.playerID]; ok {
			p.AddPoint(1)
		}
		destroyedAsteroids[hitAsteroid] = true
		newAsteroids = append(newAsteroids, hitAsteroid.split()...)
	}

	intactAsteroids := make([]*asteroid, 0, len(w.asteroids)+len(newAsteroids))
	for _, a := range w.asteroids {
		if !destroyedAsteroids[a] {
			intactAsteroids = append(intactAsteroids, a)
		}
	}
	intactAsteroids = append(intactAsteroids, newAsteroids...)

	w.bullets = intactBullets
	w.asteroids = intactAsteroids
}

func (w *World) handleOutOfBoundsAsteroids() {
	intactAsteroids := make([]*asteroid, 0)
	for _, a := range w.asteroids {
		if w.inBounds(a.pos.x, a.pos.y) {
			intactAsteroids = append(intactAsteroids, a)
		}
	}
	w.asteroids = intactAsteroids
}

func (w *World) handleOutOfBoundsBullets() {
	intactBullets := make([]*bullet, 0)
	for _, a := range w.bullets {
		if w.inBounds(a.pos.x, a.pos.y) {
			intactBullets = append(intactBullets, a)
		}
	}
	w.bullets = intactBullets
}

func ansiGrey(a uint16) string {
	// return a value from 232 (black) to 255 (white)
	return strconv.Itoa(int(a)/2731 + 232)
}

func ansiBlue(a uint16) string {
	// return a value from 16 (black) to 21 (blue)
	return strconv.Itoa(int(a)/13107 + 16)
}

// idea: zoom the resolution based on terminal size

const (
	maxPlayers                = 4
	playerSpawnClearance      = 14.0
	playerSpawnRandomAttempts = 100
	defaultShipColor          = "#5fd7ff"
	bulletColor               = "#ffffff"
	renderGlyphWidth          = 2
	renderGlyphHeight         = 4
	shapeMaskAlphaThreshold   = 0x2000
)

var playerShipColors = []string{
	defaultShipColor,
	"#ffdf5d",
	"#ff7ab6",
	"#87d75f",
}

type terminalCell struct {
	x, y int
}

type shapeCell struct {
	mask  uint8
	color string
}

func (w *World) Render(id string, name string, width int, height int) string {
	w.RLock()
	defer w.RUnlock()

	playerCells := w.playerCells(id, width, height)
	asteroidDst := rasterizedAlpha(width, height, func(r *vv.Rasterizer, transform rasterTransform) {
		for _, a := range w.asteroids {
			a.Draw(r, transform)
		}
	})
	bulletMasks := w.bulletMasks(width, height)

	var out strings.Builder
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if mask := bulletMasks[terminalCell{x: x, y: y}]; mask != 0 {
				out.WriteString(renderShapeGlyph(mask, bulletColor))
				continue
			}

			asteroidMask, asteroidAlpha := cellMask(asteroidDst, x, y)
			playerCell, hasPlayerCell := playerCells[terminalCell{x: x, y: y}]
			switch {
			case hasPlayerCell:
				out.WriteString(renderShapeGlyph(playerCell.mask, playerCell.color))
			case asteroidMask != 0:
				out.WriteString(renderShapeGlyph(asteroidMask, ansiGrey(asteroidAlpha)))
			default:
				out.WriteString(" ")
			}
		}
		out.WriteString("\n")
	}
	return out.String()
}

func (w *World) playerCells(activePlayerID string, width, height int) map[terminalCell]shapeCell {
	cells := make(map[terminalCell]shapeCell)
	for _, p := range w.renderOrderedPlayers(activePlayerID) {
		playerDst := rasterizedAlpha(width, height, func(r *vv.Rasterizer, transform rasterTransform) {
			p.Draw(r, transform)
		})

		color := playerShipColor(p)
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				mask, _ := cellMask(playerDst, x, y)
				if mask == 0 {
					continue
				}
				cells[terminalCell{x: x, y: y}] = shapeCell{
					mask:  mask,
					color: color,
				}
			}
		}
	}
	return cells
}

func (w *World) renderOrderedPlayers(activePlayerID string) []*player {
	players := make([]*player, 0, len(w.players))
	for _, p := range w.players {
		players = append(players, p)
	}
	sort.Slice(players, func(i, j int) bool {
		if players[i].id == activePlayerID {
			return false
		}
		if players[j].id == activePlayerID {
			return true
		}
		return players[i].id < players[j].id
	})
	return players
}

func rasterizedAlpha(width, height int, draw func(*vv.Rasterizer, rasterTransform)) *image.Alpha {
	pixelWidth := width * renderGlyphWidth
	pixelHeight := height * renderGlyphHeight
	r := vv.NewRasterizer(pixelWidth, pixelHeight)
	draw(r, newRasterTransform())
	dst := image.NewAlpha(image.Rect(0, 0, pixelWidth, pixelHeight))
	r.Draw(dst, dst.Bounds(), image.Opaque, image.Point{})
	return dst
}

type rasterTransform struct {
	xScale, yScale float64
}

func newRasterTransform() rasterTransform {
	return rasterTransform{
		xScale: renderGlyphWidth,
		yScale: renderGlyphHeight / terminalCellAspectRatio,
	}
}

func (t rasterTransform) X(x float64) float32 {
	return float32(x * t.xScale)
}

func (t rasterTransform) Y(y float64) float32 {
	return float32(y * t.yScale)
}

func cellMask(dst *image.Alpha, cellX, cellY int) (uint8, uint16) {
	var mask uint8
	var maxAlpha uint16

	for subY := 0; subY < renderGlyphHeight; subY++ {
		for subX := 0; subX < renderGlyphWidth; subX++ {
			alpha := dst.RGBA64At(
				cellX*renderGlyphWidth+subX,
				cellY*renderGlyphHeight+subY,
			).A
			if alpha > maxAlpha {
				maxAlpha = alpha
			}
			if alpha >= shapeMaskAlphaThreshold {
				mask |= 1 << rowMajorMaskBit(subX, subY)
			}
		}
	}

	return mask, maxAlpha
}

func rowMajorMaskBit(x, y int) uint {
	return uint(y*renderGlyphWidth + x)
}

func renderShapeGlyph(mask uint8, color string) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(color)).
		Render(shapeGlyph(mask))
}

func (w *World) nextShipColorLocked() string {
	used := make(map[string]bool, len(w.players))
	for _, p := range w.players {
		used[p.color] = true
	}
	for _, color := range playerShipColors {
		if !used[color] {
			return color
		}
	}
	return defaultShipColor
}

func playerShipColor(p *player) string {
	if p.color != "" {
		return p.color
	}
	return defaultShipColor
}

func (w *World) bulletMasks(width, height int) map[terminalCell]uint8 {
	masks := make(map[terminalCell]uint8, len(w.bullets))
	for _, b := range w.bullets {
		cell, mask, ok := bulletCellMask(b, width, height)
		if ok {
			masks[cell] |= mask
		}
	}
	return masks
}

func bulletCellMask(b *bullet, width, height int) (terminalCell, uint8, bool) {
	if width <= 0 || height <= 0 {
		return terminalCell{}, 0, false
	}
	if b.pos.x < 0 || b.pos.x >= float64(width) || b.pos.y < 0 || b.pos.y >= logicalWorldHeight(height) {
		return terminalCell{}, 0, false
	}

	pixelX := int(math.Floor(b.pos.x * renderGlyphWidth))
	pixelY := int(math.Floor(b.pos.y * renderGlyphHeight / terminalCellAspectRatio))
	cell := terminalCell{
		x: pixelX / renderGlyphWidth,
		y: pixelY / renderGlyphHeight,
	}
	mask := uint8(1 << rowMajorMaskBit(pixelX%renderGlyphWidth, pixelY%renderGlyphHeight))

	return terminalCell{
		x: cell.x,
		y: cell.y,
	}, mask, true
}

func (w *World) AcceleratePlayer(i int, id string) {
	w.Lock()
	defer w.Unlock()

	if p, ok := w.players[id]; ok {
		p.thrust(0.05 * float64(i))
	}
}

func (w *World) RotatePlayer(i int, id string) {
	w.Lock()
	defer w.Unlock()

	if p, ok := w.players[id]; ok {
		p.rotate(float64(i) * 5)
	}
}

func (w *World) FirePlayer(playerID string) {
	w.Lock()
	defer w.Unlock()

	if p, ok := w.players[playerID]; ok {
		vec := vector{x: p.heading.x, y: p.heading.y}
		vec = vec.resize(2.)
		vec = vec.add(*p.vec)
		w.bullets = append(w.bullets, newBullet(*p.pos, vec, playerID))
	}
}

func (w *World) RenderWorldStatus() string {
	w.RLock()
	defer w.RUnlock()

	scores := make([]string, 0, len(w.players))
	for _, p := range w.players {
		scores = append(scores, p.name+": "+strconv.Itoa(p.Score()))
	}
	sort.Strings(scores)
	return strings.Join(scores, " | ")
}

func (w *World) PlayerNames() []string {
	w.RLock()
	defer w.RUnlock()

	names := make([]string, 0, len(w.players))
	for _, p := range w.players {
		names = append(names, p.name)
	}
	sort.Strings(names)
	return names
}

func (w *World) RenderPosition(id string) string {
	w.RLock()
	defer w.RUnlock()

	// todo render a string of this users position?
	return ""
}

func (w *World) inBounds(x, y float64) bool {
	return x >= 0 && x < float64(w.W) && y >= 0 && y < w.logicalHeight()
}

func (w *World) wrapPlayer(p *player) {
	p.pos.x = wrapCoord(p.pos.x, float64(w.W))
	p.pos.y = wrapCoord(p.pos.y, w.logicalHeight())
}

func (w *World) spawnAsteroid() *asteroid {
	pos, inward := w.randomPointAndInwardVectorOnEdge()
	vec := asteroidSpawnVector(inward, 0.2)
	return newAsteroid(pos, vec)
}

func (w *World) randomPointAndInwardVectorOnEdge() (vector, vector) {
	pick := rand.Intn(4)
	switch pick {
	case 0:
		return vector{x: rand.Float64() * float64(w.W), y: 0}, vector{x: 0, y: 1}
	case 1:
		return vector{x: float64(w.W), y: rand.Float64() * w.logicalHeight()}, vector{x: -1, y: 0}
	case 2:
		return vector{x: rand.Float64() * float64(w.W), y: w.logicalHeight()}, vector{x: 0, y: -1}
	}
	return vector{x: 0, y: rand.Float64() * w.logicalHeight()}, vector{x: 1, y: 0}
}

func asteroidSpawnVector(inward vector, speed float64) vector {
	tangent := vector{x: -inward.y, y: inward.x}
	tangentAmount := (rand.Float64()*2 - 1) * 0.6
	vec := inward.add(tangent.multiply(tangentAmount))
	return vec.resize(speed)
}

// func (w *World) randomAvailableCoord() (interface{}, interface{}, interface{}) {
// 	tries := 1000
// 	for tries > 0 {
// 		x := rand.Intn(w.W)
// 		y := rand.Intn(w.H)
// 		if w.walkable(x, y) && !w.occupied(x, y) {
// 			return x, y, nil
// 		}
// 		tries--
// 	}
// 	return 0, 0, errors.New("couldn't place random coord")
// }

func NewWorld(width, height int) *World {
	w := &World{
		W:       width,
		H:       height,
		players: make(map[string]*player),
	}
	go w.runTicker()
	return w
}

func (w *World) runTicker() {
	ticker := time.NewTicker(100 * time.Millisecond)
	for t := range ticker.C {
		w.Tick(t)
	}
}
