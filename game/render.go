package game

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/ephigenia/ebit-engine-game-1/dungeon"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type worldSprite struct {
	X, Y      float64
	BaseScale float64
	Image     *ebiten.Image
	Tint      color.RGBA
	Distance  float64
}

// Draw renders the dungeon, entities, HUD, and any open UI overlays.
func (g *Game) Draw(screen *ebiten.Image) {
	g.drawWorld(screen)
	g.drawHUD(screen)
	g.drawCombatNotification(screen)

	if p := g.potionAt(g.player.X, g.player.Y); p != nil {
		text.Draw(screen, fmt.Sprintf("%s  [P] Pick up", p.Item.ID), g.hudFont, 4, ScreenH-6, color.RGBA{220, 210, 100, 255})
	}
	if o := g.closedObjectAdjacentTo(g.player.X, g.player.Y); o != nil {
		text.Draw(screen, fmt.Sprintf("%s  [O] Open", o.Type.Name), g.hudFont, 4, ScreenH-18, color.RGBA{220, 210, 100, 255})
	}
	if g.inventoryOpen {
		g.drawInventory(screen)
	}
}

// drawWorld renders a first-person 3D view using raycasting.
func (g *Game) drawWorld(screen *ebiten.Image) {
	vector.DrawFilledRect(screen, 0, 0, ScreenW, ScreenH/2, color.RGBA{20, 24, 34, 255}, false)
	vector.DrawFilledRect(screen, 0, ScreenH/2, ScreenW, ScreenH/2, color.RGBA{42, 36, 28, 255}, false)

	if len(g.depthBuf) != ScreenW {
		g.depthBuf = make([]float64, ScreenW)
	}

	posX, posY := g.player.PosX, g.player.PosY
	dirX, dirY := math.Cos(g.player.Dir), math.Sin(g.player.Dir)
	planeMag := math.Tan(cameraFOV / 2)
	planeX, planeY := -dirY*planeMag, dirX*planeMag

	for x := 0; x < ScreenW; x++ {
		cameraX := 2*float64(x)/float64(ScreenW) - 1
		rayDirX := dirX + planeX*cameraX
		rayDirY := dirY + planeY*cameraX

		mapX, mapY := int(posX), int(posY)

		deltaDistX := math.Inf(1)
		if rayDirX != 0 {
			deltaDistX = math.Abs(1.0 / rayDirX)
		}
		deltaDistY := math.Inf(1)
		if rayDirY != 0 {
			deltaDistY = math.Abs(1.0 / rayDirY)
		}

		var stepX, stepY int
		var sideDistX, sideDistY float64
		if rayDirX < 0 {
			stepX = -1
			sideDistX = (posX - float64(mapX)) * deltaDistX
		} else {
			stepX = 1
			sideDistX = (float64(mapX) + 1.0 - posX) * deltaDistX
		}
		if rayDirY < 0 {
			stepY = -1
			sideDistY = (posY - float64(mapY)) * deltaDistY
		} else {
			stepY = 1
			sideDistY = (float64(mapY) + 1.0 - posY) * deltaDistY
		}

		hitSide := 0
		for {
			if sideDistX < sideDistY {
				sideDistX += deltaDistX
				mapX += stepX
				hitSide = 0
			} else {
				sideDistY += deltaDistY
				mapY += stepY
				hitSide = 1
			}
			if g.dungeon.At(mapX, mapY) == dungeon.Wall {
				break
			}
		}

		perpWallDist := 0.0
		if hitSide == 0 {
			perpWallDist = (float64(mapX) - posX + float64(1-stepX)/2.0) / rayDirX
		} else {
			perpWallDist = (float64(mapY) - posY + float64(1-stepY)/2.0) / rayDirY
		}
		if perpWallDist <= 0.0001 {
			perpWallDist = 0.0001
		}
		g.depthBuf[x] = perpWallDist

		lineHeight := int(float64(ScreenH) / perpWallDist)
		drawStart := -lineHeight/2 + ScreenH/2
		if drawStart < 0 {
			drawStart = 0
		}
		drawEnd := lineHeight/2 + ScreenH/2
		if drawEnd >= ScreenH {
			drawEnd = ScreenH - 1
		}

		shade := uint8(210)
		if hitSide == 1 {
			shade = 160
		}
		fog := math.Min(perpWallDist/18.0, 0.7)
		col := color.RGBA{
			R: uint8(float64(shade) * (1.0 - fog)),
			G: uint8(float64(shade) * 0.95 * (1.0 - fog)),
			B: uint8(float64(shade) * 0.8 * (1.0 - fog)),
			A: 255,
		}
		vector.DrawFilledRect(screen, float32(x), float32(drawStart), 1, float32(drawEnd-drawStart), col, false)
	}

	g.drawWorldSprites(screen, dirX, dirY, planeX, planeY)
	vector.DrawFilledRect(screen, ScreenW/2-1, ScreenH/2-8, 2, 16, color.RGBA{240, 240, 220, 190}, false)
	vector.DrawFilledRect(screen, ScreenW/2-8, ScreenH/2-1, 16, 2, color.RGBA{240, 240, 220, 190}, false)
}

func (g *Game) drawWorldSprites(screen *ebiten.Image, dirX, dirY, planeX, planeY float64) {
	sprites := make([]worldSprite, 0, len(g.enemies)+len(g.objects)+len(g.potions))

	for _, e := range g.enemies {
		if !e.IsAlive() {
			continue
		}
		img := g.enemyImg
		if e.Type.Image != nil {
			img = e.Type.Image
		}
		sx, sy := float64(e.X)+0.5, float64(e.Y)+0.5
		dx, dy := sx-g.player.PosX, sy-g.player.PosY
		sprites = append(sprites, worldSprite{X: sx, Y: sy, BaseScale: 0.9, Image: img, Tint: color.RGBA{255, 255, 255, 255}, Distance: dx*dx + dy*dy})
	}

	for _, o := range g.objects {
		var img *ebiten.Image
		switch {
		case o.Type.UsesSpritesheet && g.objectImg != nil:
			col := o.spritesheetCol()
			row := o.Type.SpritesheetRow
			img = g.objectImg.SubImage(image.Rect(col*16, row*16, col*16+16, row*16+16)).(*ebiten.Image)
		case o.Type.Image != nil:
			img = o.Type.Image
		}
		sx, sy := float64(o.X)+0.5, float64(o.Y)+0.5
		dx, dy := sx-g.player.PosX, sy-g.player.PosY
		sprites = append(sprites, worldSprite{X: sx, Y: sy, BaseScale: 0.95, Image: img, Tint: o.Type.FallbackColor, Distance: dx*dx + dy*dy})
	}

	for _, p := range g.potions {
		if p.Taken {
			continue
		}
		sx, sy := float64(p.X)+0.5, float64(p.Y)+0.5
		dx, dy := sx-g.player.PosX, sy-g.player.PosY
		sprites = append(sprites, worldSprite{X: sx, Y: sy, BaseScale: 0.55, Image: p.Item.Image, Tint: p.Item.Color, Distance: dx*dx + dy*dy})
	}

	sort.Slice(sprites, func(i, j int) bool {
		return sprites[i].Distance > sprites[j].Distance
	})

	invDet := 1.0 / (planeX*dirY - dirX*planeY)
	for _, s := range sprites {
		spriteX, spriteY := s.X-g.player.PosX, s.Y-g.player.PosY
		transformX := invDet * (dirY*spriteX - dirX*spriteY)
		transformY := invDet * (-planeY*spriteX + planeX*spriteY)
		if transformY <= 0.1 {
			continue
		}

		screenX := int(float64(ScreenW) / 2.0 * (1 + transformX/transformY))
		size := int(float64(ScreenH) / transformY * s.BaseScale)
		if size <= 0 {
			continue
		}

		drawStartX := screenX - size/2
		drawEndX := screenX + size/2
		if drawEndX < 0 || drawStartX >= ScreenW {
			continue
		}
		midX := screenX
		if midX < 0 {
			midX = 0
		}
		if midX >= ScreenW {
			midX = ScreenW - 1
		}
		if transformY >= g.depthBuf[midX] {
			continue
		}

		drawStartY := ScreenH/2 - size/2
		if drawStartY < 0 {
			drawStartY = 0
		}
		img := s.Image
		if img != nil {
			op := &ebiten.DrawImageOptions{}
			iw, ih := img.Bounds().Dx(), img.Bounds().Dy()
			op.GeoM.Scale(float64(size)/float64(iw), float64(size)/float64(ih))
			op.GeoM.Translate(float64(drawStartX), float64(drawStartY))
			screen.DrawImage(img, op)
		} else {
			vector.DrawFilledRect(screen, float32(drawStartX), float32(drawStartY), float32(size), float32(size), s.Tint, false)
		}
	}
}

// drawHUD renders the player stats overlay in the top-left corner.
func (g *Game) drawHUD(screen *ebiten.Image) {
	inv := g.player.Inventory
	dim := color.RGBA{160, 160, 160, 255}
	hudY := 14

	text.Draw(screen, "HP", g.hudFont, 4, hudY, dim)
	text.Draw(screen, fmt.Sprintf("%d / %d", g.player.HP, g.player.EffectiveMaxHP()), g.hudFont, 32, hudY, color.White)
	drawStatBar(screen, 94, float32(hudY-9), 80, g.player.HP, g.player.EffectiveMaxHP(),
		color.RGBA{50, 20, 20, 220}, color.RGBA{200, 60, 60, 255})
	hudY += 12

	text.Draw(screen, "ATK", g.hudFont, 4, hudY, dim)
	text.Draw(screen, fmt.Sprintf("%d / %d", g.player.BaseAttack, g.player.EffectiveAttack()+g.player.WeaponPower()), g.hudFont, 32, hudY, color.RGBA{224, 180, 100, 255})
	hudY += 12

	text.Draw(screen, "DEF", g.hudFont, 4, hudY, dim)
	text.Draw(screen, fmt.Sprintf("%d / %d", g.player.BaseDefense, g.player.EffectiveDefense()), g.hudFont, 32, hudY, color.RGBA{100, 160, 220, 255})
	hudY += 12

	text.Draw(screen, "AGI", g.hudFont, 4, hudY, dim)
	text.Draw(screen, fmt.Sprintf("%d / %d", g.player.BaseAgility, g.player.EffectiveAgility()), g.hudFont, 32, hudY, color.RGBA{152, 210, 152, 255})
	hudY += 12

	text.Draw(screen, "LVL", g.hudFont, 4, hudY, dim)
	text.Draw(screen, fmt.Sprintf("%d", g.player.Level), g.hudFont, 32, hudY, color.White)
	hudY += 12

	text.Draw(screen, "EXP", g.hudFont, 4, hudY, dim)
	text.Draw(screen, fmt.Sprintf("%d / %d", g.player.EXP, g.player.NextLevelEXP), g.hudFont, 32, hudY, color.White)
	drawStatBar(screen, 94, float32(hudY-9), 80, g.player.EXP, g.player.NextLevelEXP,
		color.RGBA{20, 30, 50, 220}, color.RGBA{100, 160, 240, 255})
	hudY += 12

	text.Draw(screen, fmt.Sprintf("INV: %d / %d items  %.2f / %.2f kg",
		len(inv.Items), inv.MaxItems, inv.CurrentWeight(), inv.MaxWeight),
		g.hudFont, 4, hudY, dim)
}

// drawCombatNotification renders the centered combat result box for combatFrames.
func (g *Game) drawCombatNotification(screen *ebiten.Image) {
	if g.combatFrames <= 0 {
		return
	}
	lineH := 14
	boxW := float32(220)
	boxH := float32(len(g.combatLines)*lineH + 16)
	boxX := float32(ScreenW)/2 - boxW/2
	boxY := float32(ScreenH)/2 - boxH/2
	border := color.RGBA{100, 110, 140, 255}

	vector.DrawFilledRect(screen, boxX, boxY, boxW, boxH, color.RGBA{20, 22, 30, 220}, false)
	drawBorder(screen, boxX, boxY, boxW, boxH, border)

	lineColors := []color.RGBA{
		{220, 200, 60, 255},  // yellow: hit line
		{200, 120, 120, 255}, // red: enemy HP or defeat
		{224, 108, 117, 255}, // pink: retaliation
	}
	for i, line := range g.combatLines {
		col := lineColors[i%len(lineColors)]
		lx := int(boxX) + int(boxW)/2 - len(line)*3
		ly := int(boxY) + 12 + i*lineH
		text.Draw(screen, line, g.hudFont, lx, ly, col)
	}
}

// --- Shared drawing helpers ---

// drawItemSprite draws item.Image scaled to size×size at (x,y).
// Falls back to item.Color with an optional inset (use 2 for grid cells, 0 otherwise).
func drawItemSprite(screen *ebiten.Image, item *Item, x, y, size, inset float32) {
	if item.Image != nil {
		iop := &ebiten.DrawImageOptions{}
		iw, ih := item.Image.Bounds().Dx(), item.Image.Bounds().Dy()
		iop.GeoM.Scale(float64(size)/float64(iw), float64(size)/float64(ih))
		iop.GeoM.Translate(float64(x), float64(y))
		screen.DrawImage(item.Image, iop)
	} else {
		vector.DrawFilledRect(screen, x+inset, y+inset, size-inset*2, size-inset*2, item.Color, false)
	}
}

// drawBorder draws a 1-pixel border around a rectangle.
func drawBorder(screen *ebiten.Image, x, y, w, h float32, col color.RGBA) {
	vector.DrawFilledRect(screen, x, y, w, 1, col, false)
	vector.DrawFilledRect(screen, x, y+h-1, w, 1, col, false)
	vector.DrawFilledRect(screen, x, y, 1, h, col, false)
	vector.DrawFilledRect(screen, x+w-1, y, 1, h, col, false)
}

// drawStatBar draws a horizontal progress bar at (x, y) with height 4.
func drawStatBar(screen *ebiten.Image, x, y, width float32, current, max int, bg, fg color.RGBA) {
	vector.DrawFilledRect(screen, x, y, width, 4, bg, false)
	if max > 0 {
		vector.DrawFilledRect(screen, x, y, width*float32(current)/float32(max), 4, fg, false)
	}
}
