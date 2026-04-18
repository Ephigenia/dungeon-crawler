package game

import (
	"image/color"
	"math"
	"math/rand"

	"github.com/ephigenia/ebit-engine-game-1/dungeon"
	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/image/font"
)

const (
	TileSize   = 16
	ScreenW    = 640
	ScreenH    = 480
	PlayerSize = 14

	cameraFOV      = math.Pi / 3.0
	cameraMoveStep = 0.08
	cameraTurnStep = 0.05

	repeatDelayFrames    = 8 // ~133ms before repeat starts
	repeatIntervalFrames = 3 // move every 3 frames when holding
	inventoryCols        = 5
)

var (
	colorWall   = color.RGBA{40, 44, 52, 255}
	colorFloor  = color.RGBA{60, 64, 72, 255}
	colorPlayer = color.RGBA{152, 195, 121, 255}
	colorEnemy  = color.RGBA{224, 108, 117, 255}
)

// Game implements ebiten.Game.
type Game struct {
	dungeon                                                       *dungeon.Dungeon
	player                                                        *Player
	enemies                                                       []*Enemy
	cameraX                                                       float64
	cameraY                                                       float64
	depthBuf                                                      []float64
	holdFramesUp, holdFramesDown, holdFramesLeft, holdFramesRight int

	potions []*Potion
	objects []*Object
	rng     *rand.Rand

	combatLines  []string
	combatFrames int

	inventoryOpen   bool
	inventoryFocus  bool // true = item grid, false = equipment slots
	inventoryCursor int
	equipmentCursor int

	hudFont font.Face

	tilemap    *Spritesheet      // source for wall tiles
	floormap   *Spritesheet      // source for floor tiles (2×2 sheet)
	wallTiles  [16]*ebiten.Image // autotile sprites indexed by neighbor mask (1=up,2=left,4=right,8=down)
	floorTiles [9]*ebiten.Image  // lazily extracted on first draw
	playerImg  *ebiten.Image
	enemyImg   *ebiten.Image
	objectImg  *ebiten.Image // shared spritesheet for animated chest types
}

// Layout returns the logical screen size.
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return ScreenW, ScreenH
}
