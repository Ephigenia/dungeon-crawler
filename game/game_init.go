package game

import (
	"image"
	_ "image/png"
	"io/fs"
	"log"
	"math/rand"

	"github.com/ephigenia/ebit-engine-game-1/dungeon"
	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

const objectSpawnChance = 75 // percent chance per room
const maxObjectsPerRoom = 3  // max objects spawned when a room rolls to spawn objects

// New creates a new game with a generated dungeon.
func New(assets fs.FS) *Game {
	cfg := dungeon.DefaultConfig()
	d := dungeon.Generate(cfg)
	g := &Game{dungeon: d, rng: rand.New(rand.NewSource(rand.Int63()))}

	fontData, err := fs.ReadFile(assets, "assets/Gorgeous-Pixel/GorgeousPixel.ttf")
	if err != nil {
		log.Fatalf("read font: %v", err)
	}
	tt, err := opentype.Parse(fontData)
	if err != nil {
		log.Fatalf("parse font: %v", err)
	}
	g.hudFont, err = opentype.NewFace(tt, &opentype.FaceOptions{
		Size:    11,
		DPI:     72,
		Hinting: font.HintingNone,
	})
	if err != nil {
		log.Fatalf("new font face: %v", err)
	}

	g.tilemap = LoadSpritesheet(assets, "assets/map/tilemap_auto.png", 16, 16)
	if g.tilemap == nil {
		log.Fatal("could not load assets/map/tilemap_auto.png")
	}
	g.floormap = LoadSpritesheet(assets, "assets/map/floor.png", 16, 16)
	if g.floormap == nil {
		log.Fatal("could not load assets/map/floor.png")
	}

	if f, err := assets.Open("assets/player/player.png"); err == nil {
		if img, _, err := image.Decode(f); err == nil {
			g.playerImg = ebiten.NewImageFromImage(img)
		}
		f.Close()
	}
	if g.playerImg == nil {
		g.playerImg = ebiten.NewImage(PlayerSize, PlayerSize)
		g.playerImg.Fill(colorPlayer)
	}

	g.enemyImg = ebiten.NewImage(PlayerSize, PlayerSize)
	g.enemyImg.Fill(colorEnemy)

	if f, err := assets.Open("assets/map/animated_chests.png"); err == nil {
		if img, _, err := image.Decode(f); err == nil {
			g.objectImg = ebiten.NewImageFromImage(img)
		}
		f.Close()
	}
	if g.objectImg == nil {
		log.Println("warning: could not load assets/map/animated_chests.png")
	}

	loadItemImages(assets)
	loadEnemyImages(assets)
	loadObjectImages(assets)
	g.resetEntities(d)
	return g
}

// resetEntities places the player and spawns enemies/items for the given dungeon.
func (g *Game) resetEntities(d *dungeon.Dungeon) {
	var startX, startY int
	if len(d.Rooms) > 0 {
		startX, startY = d.Rooms[0].Center()
	} else {
		startX, startY = d.Width/2, d.Height/2
	}
	if g.player == nil {
		g.player = newPlayer(startX, startY)
	} else {
		g.player.X, g.player.Y = startX, startY
	}
	g.cameraX = float64(startX * TileSize)
	g.cameraY = float64(startY * TileSize)

	g.enemies = g.enemies[:0]
	for i := 1; i < len(d.Rooms); i++ {
		ex, ey := d.Rooms[i].Center()
		g.enemies = append(g.enemies, spawnEnemy(ex, ey, g.rng))
	}

	g.objects = g.objects[:0]
	for _, room := range d.Rooms {
		if g.rng.Intn(100) < objectSpawnChance {
			spawnTiles := roomWalkableTiles(d, room)
			if len(spawnTiles) == 0 {
				continue
			}

			g.rng.Shuffle(len(spawnTiles), func(i, j int) {
				spawnTiles[i], spawnTiles[j] = spawnTiles[j], spawnTiles[i]
			})

			spawnCount := 1 + g.rng.Intn(maxObjectsPerRoom)
			if spawnCount > len(spawnTiles) {
				spawnCount = len(spawnTiles)
			}

			for i := 0; i < spawnCount; i++ {
				x, y := spawnTiles[i][0], spawnTiles[i][1]
				g.objects = append(g.objects, newObject(x, y, g.rng))
			}
		}
	}

	g.potions = g.potions[:0]
	for _, room := range d.Rooms {
		count := g.rng.Intn(4) + 1
		for n := 0; n < count; n++ {
			cx, cy := room.Center()
			ox := g.rng.Intn(room.W) - room.W/2
			oy := g.rng.Intn(room.H) - room.H/2
			if ox == 0 && oy == 0 {
				ox = 1
			}
			px, py := cx+ox, cy+oy
			if d.IsWalkable(px, py) {
				g.potions = append(g.potions, newPotion(px, py, g.rng))
			}
		}
	}
}

// roomWalkableTiles returns all walkable tiles inside a room.
func roomWalkableTiles(d *dungeon.Dungeon, room dungeon.Room) [][2]int {
	out := make([][2]int, 0, room.W*room.H)
	for y := room.Y; y < room.Y+room.H; y++ {
		for x := room.X; x < room.X+room.W; x++ {
			if d.IsWalkable(x, y) {
				out = append(out, [2]int{x, y})
			}
		}
	}
	return out
}

// shelfCandidates returns floor tiles inside room that are adjacent to a wall
// but are not room exits (border tiles that connect to a corridor outside).
func shelfCandidates(d *dungeon.Dungeon, room dungeon.Room) [][2]int {
	dirs := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	var out [][2]int
	for y := room.Y; y < room.Y+room.H; y++ {
		for x := room.X; x < room.X+room.W; x++ {
			if !d.IsWalkable(x, y) {
				continue
			}
			adjWall := false
			for _, dir := range dirs {
				if d.At(x+dir[0], y+dir[1]) == dungeon.Wall {
					adjWall = true
					break
				}
			}
			if !adjWall || isRoomExit(d, room, x, y) {
				continue
			}
			out = append(out, [2]int{x, y})
		}
	}
	return out
}

// isRoomExit reports whether (x, y) is on the border of room and has a floor
// neighbour outside the room, indicating a corridor connection.
func isRoomExit(d *dungeon.Dungeon, room dungeon.Room, x, y int) bool {
	onBorder := x == room.X || x == room.X+room.W-1 || y == room.Y || y == room.Y+room.H-1
	if !onBorder {
		return false
	}
	dirs := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	for _, dir := range dirs {
		nx, ny := x+dir[0], y+dir[1]
		inRoom := nx >= room.X && nx < room.X+room.W && ny >= room.Y && ny < room.Y+room.H
		if !inRoom && d.IsWalkable(nx, ny) {
			return true
		}
	}
	return false
}

// potionAt returns the untaken pickup at (x, y), or nil.
func (g *Game) potionAt(x, y int) *Potion {
	for _, p := range g.potions {
		if !p.Taken && p.X == x && p.Y == y {
			return p
		}
	}
	return nil
}

// potionsAt returns all untaken pickups at (x, y).
func (g *Game) potionsAt(x, y int) []*Potion {
	var result []*Potion
	for _, p := range g.potions {
		if !p.Taken && p.X == x && p.Y == y {
			result = append(result, p)
		}
	}
	return result
}

// objectAt returns the non-destroyed object at (x, y), or nil.
func (g *Game) objectAt(x, y int) *Object {
	for _, o := range g.objects {
		if o.X == x && o.Y == y && !(o.Destroyed && o.Type.WalkableWhenDestroyed) {
			return o
		}
	}
	return nil
}

// closedObjectAdjacentTo returns the first openable closed object adjacent to (x, y), or nil.
func (g *Game) closedObjectAdjacentTo(x, y int) *Object {
	for _, o := range g.objects {
		if o.Type.Openable && o.State == ObjectStateClosed && o.isAdjacentTo(x, y) {
			return o
		}
	}
	return nil
}

// enemyAt returns the living enemy at (x, y), or nil.
func (g *Game) enemyAt(x, y int) *Enemy {
	for _, e := range g.enemies {
		if e.IsAlive() && e.X == x && e.Y == y {
			return e
		}
	}
	return nil
}

// Regenerate creates a new dungeon and resets all entities.
func (g *Game) Regenerate() {
	cfg := dungeon.DefaultConfig()
	g.dungeon = dungeon.Generate(cfg)
	g.resetEntities(g.dungeon)
}
