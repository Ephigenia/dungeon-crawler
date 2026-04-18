package game

import (
	"fmt"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// Update handles input, combat, and movement.
func (g *Game) Update() error {
	if g.combatFrames > 0 {
		g.combatFrames--
	}
	for _, o := range g.objects {
		if o.State == ObjectStateOpening {
			o.openingTick--
			if o.openingTick <= 0 {
				o.State = ObjectStateOpened
				count := g.rng.Intn(5) + 1
				for i := 0; i < count; i++ {
					item := SpawnableItems[g.rng.Intn(len(SpawnableItems))]
					g.potions = append(g.potions, &Potion{X: g.player.X, Y: g.player.Y, Item: item})
				}
			}
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyI) {
		g.inventoryOpen = !g.inventoryOpen
		g.inventoryCursor = 0
		g.equipmentCursor = 0
		g.inventoryFocus = true
		return nil
	}
	if g.inventoryOpen {
		g.updateInventory()
		return nil
	}

	if ebiten.IsKeyPressed(ebiten.KeyArrowLeft) || ebiten.IsKeyPressed(ebiten.KeyQ) {
		g.player.Dir -= cameraTurnStep
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowRight) || ebiten.IsKeyPressed(ebiten.KeyE) {
		g.player.Dir += cameraTurnStep
	}

	forward := 0.0
	strafe := 0.0
	if ebiten.IsKeyPressed(ebiten.KeyW) || ebiten.IsKeyPressed(ebiten.KeyArrowUp) {
		forward += 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyS) || ebiten.IsKeyPressed(ebiten.KeyArrowDown) {
		forward -= 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyA) {
		strafe -= 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyD) {
		strafe += 1
	}

	if forward != 0 || strafe != 0 {
		dirX, dirY := math.Cos(g.player.Dir), math.Sin(g.player.Dir)
		rightX, rightY := -dirY, dirX
		moveX := (dirX*forward + rightX*strafe) * cameraMoveStep
		moveY := (dirY*forward + rightY*strafe) * cameraMoveStep
		g.movePlayer(moveX, moveY)
	}

	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.attackAhead()
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.Regenerate()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyO) {
		if o := g.closedObjectAdjacentTo(g.player.X, g.player.Y); o != nil {
			o.State = ObjectStateOpening
			o.openingTick = objectOpeningFrames
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyP) {
		if p := g.potionAt(g.player.X, g.player.Y); p != nil {
			if g.player.Inventory.Add(p.Item) {
				p.Taken = true
			}
		}
	}

	g.player.X, g.player.Y = int(g.player.PosX), int(g.player.PosY)
	g.cameraX = g.player.PosX * TileSize
	g.cameraY = g.player.PosY * TileSize
	return nil
}

func (g *Game) movePlayer(dx, dy float64) {
	if dx != 0 {
		g.tryMoveAxis(dx, 0)
	}
	if dy != 0 {
		g.tryMoveAxis(0, dy)
	}
}

func (g *Game) tryMoveAxis(dx, dy float64) {
	nx := g.player.PosX + dx
	ny := g.player.PosY + dy
	fromX, fromY := int(g.player.PosX), int(g.player.PosY)
	toX, toY := int(nx), int(ny)

	if (toX != fromX || toY != fromY) && g.enemyAt(toX, toY) != nil {
		g.resolveCombat(g.enemyAt(toX, toY))
		return
	}
	if !g.canEnterTile(toX, toY) {
		return
	}

	g.player.PosX = nx
	g.player.PosY = ny
}

func (g *Game) canEnterTile(x, y int) bool {
	if !g.dungeon.IsWalkable(x, y) {
		return false
	}
	o := g.objectAt(x, y)
	return o == nil || o.Type.PassableByPlayer
}

func (g *Game) attackAhead() {
	fx := int(g.player.PosX + math.Cos(g.player.Dir)*0.9)
	fy := int(g.player.PosY + math.Sin(g.player.Dir)*0.9)
	if e := g.enemyAt(fx, fy); e != nil {
		g.resolveCombat(e)
	}
}

// resolveCombat handles a bump attack between the player and an enemy.
func (g *Game) resolveCombat(e *Enemy) {
	hpBefore := e.HP
	dmg := calcPlayerDamage(
		g.player.EffectiveAttack(), g.player.WeaponPower(), g.player.WeaponSpeed(),
		g.player.EffectiveAgility(), g.player.Level, e.Type.Defense, g.rng,
	)
	e.HP -= dmg
	if e.HP < 0 {
		e.HP = 0
	}
	dmg = hpBefore - e.HP
	g.player.AddEXP(5)

	if e.IsAlive() {
		playerHpBefore := g.player.HP
		g.player.TakeDamage(e.Type.Attack, g.rng)
		playerDmg := playerHpBefore - g.player.HP
		g.combatLines = []string{
			fmt.Sprintf("Hit %s for %d damage", e.Type.Name, dmg),
			fmt.Sprintf("%s  %d / %d HP", e.Type.Name, e.HP, e.Type.MaxHP),
			fmt.Sprintf("%s hits you for %d damage", e.Type.Name, playerDmg),
		}
	} else {
		g.player.AddEXP(20)
		g.combatLines = []string{
			fmt.Sprintf("Hit %s for %d damage", e.Type.Name, dmg),
			fmt.Sprintf("%s defeated!", e.Type.Name),
		}
		dropChance := 10 + (g.player.Level - 1)
		if g.rng.Intn(100) < dropChance {
			g.potions = append(g.potions, newPotion(e.X, e.Y, g.rng))
		}
	}
	g.combatFrames = 120
}

// updateInventory routes input to the focused inventory panel.
func (g *Game) updateInventory() {
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		g.inventoryFocus = !g.inventoryFocus
		return
	}
	if g.inventoryFocus {
		g.updateInventoryItems()
	} else {
		g.updateInventoryEquipment()
	}
}

func (g *Game) updateInventoryItems() {
	inv := g.player.Inventory
	maxSlots := inv.MaxItems

	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		if g.inventoryCursor < maxSlots-1 {
			g.inventoryCursor++
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) || inpututil.IsKeyJustPressed(ebiten.KeyA) {
		if g.inventoryCursor > 0 {
			g.inventoryCursor--
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) || inpututil.IsKeyJustPressed(ebiten.KeyS) {
		if g.inventoryCursor+inventoryCols < maxSlots {
			g.inventoryCursor += inventoryCols
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyW) {
		if g.inventoryCursor >= inventoryCols {
			g.inventoryCursor -= inventoryCols
		}
	}

	usePressed := inpututil.IsKeyJustPressed(ebiten.KeyU) || inpututil.IsKeyJustPressed(ebiten.KeyEnter)
	if usePressed && g.inventoryCursor < len(inv.Items) {
		item := inv.Items[g.inventoryCursor].Item
		switch item.Category {
		case CategoryConsumable:
			if item.OnUse != nil && item.OnUse(g.player) {
				inv.Consume(g.inventoryCursor)
				if g.inventoryCursor >= len(inv.Items) && g.inventoryCursor > 0 {
					g.inventoryCursor--
				}
			}
		case CategoryEquipment:
			if g.player.IsEquipped(item) {
				for _, slot := range EquipmentSlotOrder {
					if g.player.Equipment.Slots[slot] == item {
						g.player.Unequip(slot)
						break
					}
				}
			} else {
				g.player.Equip(g.inventoryCursor)
			}
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyX) && g.inventoryCursor < len(inv.Items) {
		item := inv.Items[g.inventoryCursor].Item
		if !g.player.IsEquipped(item) {
			inv.Consume(g.inventoryCursor)
			if g.inventoryCursor >= len(inv.Items) && g.inventoryCursor > 0 {
				g.inventoryCursor--
			}
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyD) && g.inventoryCursor < len(inv.Items) {
		item := inv.Items[g.inventoryCursor].Item
		if !g.player.IsEquipped(item) {
			g.potions = append(g.potions, &Potion{X: g.player.X, Y: g.player.Y, Item: item})
			inv.Consume(g.inventoryCursor)
			if g.inventoryCursor >= len(inv.Items) && g.inventoryCursor > 0 {
				g.inventoryCursor--
			}
		}
	}
}

func (g *Game) updateInventoryEquipment() {
	numSlots := len(EquipmentSlotOrder)

	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) || inpututil.IsKeyJustPressed(ebiten.KeyS) {
		if g.equipmentCursor < numSlots-1 {
			g.equipmentCursor++
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyW) {
		if g.equipmentCursor > 0 {
			g.equipmentCursor--
		}
	}

	usePressed := inpututil.IsKeyJustPressed(ebiten.KeyU) || inpututil.IsKeyJustPressed(ebiten.KeyEnter)
	if usePressed {
		slot := EquipmentSlotOrder[g.equipmentCursor]
		g.player.Unequip(slot)
	}
}

// shouldMove returns true on the first frame a key is held, then after
// repeatDelayFrames, every repeatIntervalFrames.
func (g *Game) shouldMove(holdFrames int) bool {
	if holdFrames <= 0 {
		return false
	}
	if holdFrames == 1 {
		return true
	}
	if holdFrames < repeatDelayFrames {
		return false
	}
	return (holdFrames-repeatDelayFrames)%repeatIntervalFrames == 0
}
