package awvm

import (
	"fmt"
	"sort"
	"time"

	"github.com/tonym128/another-nes-go/internal/awbase"
)

// Late-game part IDs walked by RunWalkers.
const (
	PartPrison = 16003
	PartCaves  = 16004
	PartTank   = 16005
	PartPalace = 16006
	PartFinale = 16007
)

// WalkerResult summarises a RunWalkers pass across Parts 16003–16007.
type WalkerResult struct {
	Frames       int
	Elapsed      time.Duration
	AddedPals    int
	LivePals     int
	TotalPals    int
	PerPartLive  map[int]int
	PerPartTotal map[int]int
}

// HasInteractiveWalker reports whether pid has a dedicated scripted gameplay
// walker in RunWalkers (Parts 16003–16006). Part 16007 is a non-interactive
// cutscene handled by the standard unseen-part runner.
func HasInteractiveWalker(pid int) bool {
	return pid >= PartPrison && pid <= PartPalace
}

// walkerInput sets VM controller variables from an input bitmask, matching the
// NES runtime's mapping (including VAR_UPDOWN, which DEMO3.JOY leaves at 0):
// bit 0 = right, bit 1 = left, bit 2 = down, bit 3 = up/jump, bit 7 = action.
func walkerInput(vars *[256]int32, mask int) {
	vars[varPosmask] = int32(mask & 15)
	vars[varActmask] = int32(mask)
	switch {
	case mask&1 != 0:
		vars[varLeftright] = 1
	case mask&2 != 0:
		vars[varLeftright] = -1
	default:
		vars[varLeftright] = 0
	}
	var ud int32
	switch {
	case mask&4 != 0:
		ud = 1
	case mask&8 != 0:
		ud = -1
	}
	vars[varJumpdown] = ud
	vars[varUpdown] = ud
	vars[varAction] = int32(mask >> 7)
}

// clone makes an independent deep copy of the VM's mutable state (variables,
// framebuffers, palette tags, and thread PCs) sharing read-only resource slices
// and the target Profile.
func (vm *VM) clone() *VM {
	cp := *vm
	for p := 0; p < 4; p++ {
		cp.Pages[p] = append([]byte(nil), vm.Pages[p]...)
		cp.Tags[p] = append([]byte(nil), vm.Tags[p]...)
	}
	return &cp
}

// countPartLivePals returns the set of bytecode-referenced palettes for pid
// that currently have non-zero tile statistics in prof.
func countPartLivePals(prof *Profile, pid int, used map[int]bool) map[int]bool {
	out := map[int]bool{}
	for _, key := range prof.Pals.Keys() {
		if key.Part != pid {
			continue
		}
		if used != nil && !used[key.Pal] {
			continue
		}
		st, _ := prof.Pals.Get(key)
		if st.Tiles.Len() > 0 {
			out[key.Pal] = true
		}
	}
	return out
}

// partUsedPalettes returns the set of 0..31 palette indices referenced by
// op_setpal in pid's bytecode.
func partUsedPalettes(data *awbase.Data, pr awbase.PartRes) (map[int]bool, error) {
	bc, err := data.Load(pr.Code)
	if err != nil {
		return nil, err
	}
	sc := awbase.ScanBytecode(bc)
	used := map[int]bool{}
	for p := range sc.Palettes {
		used[p&31] = true
	}
	return used, nil
}

// RunWalkers drives the VM through scripted gameplay paths, official
// checkpoints, and room transitions across whichever of Parts 16003–16007 are
// present in cfg.Parts. Parts not present are skipped cleanly.
func RunWalkers(data *awbase.Data, cfg ProfileCfg, prof *Profile,
	onFrame func(*VM, []byte, int), log func(string, ...any)) (*WalkerResult, error) {
	// Check whether any late-game part (16003–16006) is present.
	hasAny := false
	for pid := PartPrison; pid <= PartPalace; pid++ {
		if _, ok := cfg.Parts[pid]; ok {
			hasAny = true
			break
		}
	}
	if !hasAny {
		return nil, nil
	}

	usedByPart := map[int]map[int]bool{}
	beforeLive := map[int]int{}
	for pid := PartPrison; pid <= PartFinale; pid++ {
		pr, ok := cfg.Parts[pid]
		if !ok {
			continue
		}
		used, err := partUsedPalettes(data, pr)
		if err != nil {
			return nil, err
		}
		usedByPart[pid] = used
		beforeLive[pid] = len(countPartLivePals(prof, pid, used))
	}

	start := time.Now()
	totalFrames := 0

	if _, ok := cfg.Parts[PartPrison]; ok {
		n, err := walk16003(data, cfg, prof, onFrame)
		if err != nil {
			return nil, err
		}
		totalFrames += n
	}
	if _, ok := cfg.Parts[PartCaves]; ok {
		n, err := walk16004(data, cfg, prof, onFrame)
		if err != nil {
			return nil, err
		}
		totalFrames += n
	}
	if _, ok := cfg.Parts[PartTank]; ok {
		n, err := walk16005(data, cfg, prof, onFrame)
		if err != nil {
			return nil, err
		}
		totalFrames += n
	}
	if _, ok := cfg.Parts[PartPalace]; ok {
		n, err := walk16006(data, cfg, prof, onFrame)
		if err != nil {
			return nil, err
		}
		totalFrames += n
	}

	elapsed := time.Since(start)
	res := &WalkerResult{
		Frames:       totalFrames,
		Elapsed:      elapsed,
		PerPartLive:  map[int]int{},
		PerPartTotal: map[int]int{},
	}
	for pid := PartPrison; pid <= PartFinale; pid++ {
		used, ok := usedByPart[pid]
		if !ok {
			continue
		}
		after := len(countPartLivePals(prof, pid, used))
		res.PerPartLive[pid] = after
		res.PerPartTotal[pid] = len(used)
		res.LivePals += after
		res.TotalPals += len(used)
		if after > beforeLive[pid] {
			res.AddedPals += after - beforeLive[pid]
		}
	}
	if log != nil {
		log("  colour profile, room walkers (16003-16007): %d VM frames, %.2f s, +%d live palettes (covering %d/%d total palettes)",
			res.Frames, res.Elapsed.Seconds(), res.AddedPals, res.LivePals, res.TotalPals)
	}
	return res, nil
}

// stepFrames runs up to maxFrames of vm while it stays in pid, applying
// inputFn(frame, vm) each frame.
func stepFrames(vm *VM, pid, maxFrames int, inputFn func(f int, vm *VM) int) (int, error) {
	frames := 0
	for f := 0; f < maxFrames; f++ {
		mask := 0
		if inputFn != nil {
			mask = inputFn(f, vm)
		}
		walkerInput(&vm.Vars, mask)
		ok, err := vm.Frame()
		if err != nil {
			return frames, err
		}
		frames++
		if !ok || vm.Part != pid {
			break
		}
	}
	return frames, nil
}

// enterRoomRight uses the shared room-edge transition watcher (thread 63 in
// Parts 16003, 16004, 16006): placing the hero just past the right edge of
// room (target-1) causes the VM's own room loader to enter target, spawn its
// enemies/actors/scripts, and snap the hero onto its floor.
func enterRoomRight(vm *VM, target int) {
	vm.Vars[0x67] = int32(target - 1)
	vm.Vars[0x01] = 325
}

// walk16003 profiles Part 16003 (Prison / Jail):
//  1. Cage capture intro (checkpoint 20): palettes 7, 9, 11, 2.
//  2. Pendulum cage escape (checkpoint 21) + gun pickup cutscene: palettes
//     2, 6, 8, 15, 18, 19, 20, 21.
//  3. Live prison combat, elevator shaft, lower corridors, and escape vent
//     (rooms 2–5, 35–37, 68–69, 101): palettes 2, 4, 5, 15, 25, 26, 29, 31.
func walk16003(data *awbase.Data, cfg ProfileCfg, prof *Profile, onFrame func(*VM, []byte, int)) (int, error) {
	frames := 0

	// 1. Opening cage-capture cutscene (checkpoint 20).
	vmIntro := New(data, cfg.Parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
	vmIntro.Vars[0x00] = 20
	if err := vmIntro.LoadPart(PartPrison); err != nil {
		return frames, err
	}
	n, err := stepFrames(vmIntro, PartPrison, 110, nil)
	frames += n
	if err != nil {
		return frames, err
	}

	// 2. Hanging cage escape (checkpoint 21): swing in phase with pendulum
	// velocity until the cage breaks free and thread 63 spawns.
	vm := New(data, cfg.Parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
	vm.Vars[0x00] = 21
	if err := vm.LoadPart(PartPrison); err != nil {
		return frames, err
	}
	prevAngle := int32(0)
	for f := 0; f < 220 && vm.PC[63] == 0xFFFF; f++ {
		m := 1
		if vm.Vars[0x01] < prevAngle {
			m = 2
		}
		prevAngle = vm.Vars[0x01]
		walkerInput(&vm.Vars, m)
		ok, err := vm.Frame()
		if err != nil {
			return frames, err
		}
		frames++
		if !ok || vm.Part != PartPrison {
			return frames, nil
		}
	}

	// Walk to the gun/recharge station in room 1 (x in 240..260) and crouch
	// to play the alien gun pickup & recharge sequence (palettes 21..18, 6, 8).
	n, err = stepFrames(vm, PartPrison, 125, func(f int, v *VM) int {
		x := v.Vars[0x01]
		if x < 242 {
			return 1
		}
		if x > 258 {
			return 2
		}
		if f%10 < 5 {
			return 4 // crouch
		}
		return 0
	})
	frames += n
	if err != nil {
		return frames, err
	}

	if vm.Part != PartPrison || vm.PC[63] == 0xFFFF {
		return frames, nil
	}

	// Snapshot armed Lester right after picking up the laser gun.
	armed := vm.clone()

	// 3. Corridor combat & super-blast from room 1 -> 2 -> 3.
	vmRun := armed.clone()
	n, err = stepFrames(vmRun, PartPrison, 160, func(f int, v *VM) int {
		switch {
		case f < 15:
			return 1
		case f < 55:
			return 0x80 // charge super-blast
		case f < 62:
			return 0 // fire
		case f%36 < 4:
			return 0x80 // quick shot
		default:
			return 1 | 0x80 // sprint right
		}
	})
	frames += n
	if err != nil {
		return frames, err
	}

	// 4. Visit the remaining prison rooms (elevator, middle & lower levels,
	// and escape vent) from the armed snapshot.
	type roomPlan struct {
		room   int
		frames int
		input  func(f int, v *VM) int
	}
	roomPlans := []roomPlan{
		{3, 55, combatRightInput},
		{4, 55, combatRightInput},
		{5, 85, elevatorInput}, // upper elevator -> pal 4
		{35, 55, combatRightInput},
		{36, 55, combatRightInput},
		{37, 70, elevatorInput}, // middle elevator
		{68, 55, combatRightInput},
		{69, 70, elevatorInput},      // lower elevator
		{101, 130, combatRightInput}, // escape vent -> pal 25, 26
	}
	for _, rp := range roomPlans {
		rv := armed.clone()
		enterRoomRight(rv, rp.room)
		n, err := stepFrames(rv, PartPrison, rp.frames, rp.input)
		frames += n
		if err != nil {
			return frames, err
		}
	}
	return frames, nil
}

func combatRightInput(f int, _ *VM) int {
	switch c := f % 64; {
	case c < 14:
		return 1 // walk right
	case c < 18:
		return 0x80 // laser shot
	case c < 34:
		return 0x80 // shield charge
	case c < 38:
		return 0 // release
	case c == 48:
		return 1 | 8 // jump right
	default:
		return 1
	}
}

func elevatorInput(f int, _ *VM) int {
	switch {
	case f < 35:
		return 1 // walk into elevator shaft
	case f < 65:
		return 4 // ride down
	default:
		return 8 // ride up
	}
}

// walk16004 profiles Part 16004 (Caves, Tunnels, City, Towers & Arena Approach):
//  1. Official checkpoints (30, 31, 33, 35, 37, 39, 41, 49) walking right and
//     left with combat, shields, and jumps.
//  2. Deep cave, chasm, creature, tower, power-orb, and tank-garage rooms
//     (rooms 70–72, 79–80, 106, 117, 137, 146–149, 200, 203–204, 237).
func walk16004(data *awbase.Data, cfg ProfileCfg, prof *Profile, onFrame func(*VM, []byte, int)) (int, error) {
	frames := 0

	// 1. Official Amiga checkpoints from Part 16008.
	type cpPlan struct {
		cp     int
		frames int
		input  func(f int, v *VM) int
	}
	walkRight := func(f int, _ *VM) int {
		c := f % 76
		switch {
		case c < 3:
			return 0x80 // quick shot
		case c >= 38 && c < 62:
			return 0x80 // shield / blast
		case c == 62:
			return 0 // fire
		case c == 20 || c == 70:
			return 1 | 8 // jump right
		default:
			return 1
		}
	}
	walkLeft := func(f int, _ *VM) int {
		c := f % 72
		switch {
		case c < 3:
			return 0x80
		case c == 20 || c == 54:
			return 2 | 8 // jump left
		default:
			return 2
		}
	}

	cpPlans := []cpPlan{
		{30, 80, walkRight},  // room 37 -> pal 1, 29
		{31, 95, walkLeft},   // room 69 -> pal 2, 5
		{33, 180, walkRight}, // rooms 103 -> 135 -> 167 -> 200 -> pal 14, 15
		{35, 160, walkLeft},  // rooms 175 -> 206 -> 205 -> pal 14, 16
		{37, 100, walkRight}, // rooms 167 -> 200 -> pal 14, 15
		{39, 150, walkRight}, // rooms 75 -> 76 -> pal 9, 17, 29
		{39, 150, walkLeft},  // rooms 75 -> 74 -> 73 -> pal 6, 17, 24
		{41, 240, walkRight}, // rooms 111 -> 143 -> pal 12, 16, 30
		{41, 110, walkLeft},  // rooms 111 -> 110 -> 109 -> pal 12, 17
		{49, 140, walkRight}, // rooms 113 -> 145 -> pal 11, 23, 29
		{49, 90, walkLeft},   // rooms 113 -> 112 -> pal 11
	}
	for _, cp := range cpPlans {
		vm := New(data, cfg.Parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
		vm.Vars[0x00] = int32(cp.cp)
		if err := vm.LoadPart(PartCaves); err != nil {
			return frames, err
		}
		n, err := stepFrames(vm, PartCaves, cp.frames, cp.input)
		frames += n
		if err != nil {
			return frames, err
		}
	}

	// 2. Snapshot an armed checkpoint (cp 39) right after part init so we can
	// walk into the remaining cave/city/arena rooms without repeating startup.
	base := New(data, cfg.Parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
	base.Vars[0x00] = 39
	if err := base.LoadPart(PartCaves); err != nil {
		return frames, err
	}
	n, err := stepFrames(base, PartCaves, 3, nil)
	frames += n
	if err != nil || base.Part != PartCaves {
		return frames, err
	}

	roomSweep := []struct {
		room   int
		frames int
	}{
		{70, 55},  // pal 2 (rock cave)
		{71, 70},  // pal 8, 13 (ceiling blast cave)
		{72, 60},  // pal 8 (deep cave)
		{73, 55},  // pal 24 (waterfall cavern)
		{79, 60},  // pal 5 (submerged passage)
		{80, 60},  // pal 18 (power orb / flood wall)
		{106, 55}, // pal 6 (waterfall cavern)
		{117, 60}, // pal 9 (city tower vista)
		{137, 90}, // pal 19 (chasm fall cutscene)
		{146, 60}, // pal 21 (city corridor 1)
		{147, 60}, // pal 21 (city corridor 2)
		{148, 60}, // pal 21 (arena approach)
		{149, 65}, // pal 26 (tank garage)
		{203, 95}, // pal 7, 15, 31 (monster chase & blast)
		{204, 60}, // pal 15, 16 (upper caves)
		{237, 70}, // pal 14, 31 (city barrier / laser flash)
	}
	for _, rs := range roomSweep {
		rv := base.clone()
		enterRoomRight(rv, rs.room)
		n, err := stepFrames(rv, PartCaves, rs.frames, func(f int, _ *VM) int {
			switch c := f % 60; {
			case c >= 22 && c < 52:
				return 0x80 // charge shot / shield
			case c == 52:
				return 0 // release to fire
			default:
				return 1
			}
		})
		frames += n
		if err != nil {
			return frames, err
		}
	}
	return frames, nil
}

// walk16005 profiles Part 16005 (Tank Battle) with pure controller inputs:
// watches Lester board the tank, powers on the dashboard (button 19), unlocks
// weapons/eject (button 24), fires the main cannon (button 1 -> explosion fade
// palettes 6..1 & flash 31), and triggers the eject seat (button 0 -> 16006).
func walk16005(data *awbase.Data, cfg ProfileCfg, prof *Profile, onFrame func(*VM, []byte, int)) (int, error) {
	vm := New(data, cfg.Parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
	if err := vm.LoadPart(PartTank); err != nil {
		return 0, err
	}
	seq := []struct {
		mask   int
		frames int
	}{
		{0, 156},  // boarding intro & cockpit activation
		{4, 1},    // down: 11 -> 19
		{0x80, 1}, // action: power on console
		{0, 4},
		{2, 1},    // left: 19 -> 17
		{2, 1},    // left: 17 -> 16
		{4, 1},    // down: 16 -> 24
		{0x80, 1}, // action: unlock full panel
		{0, 4},
		{8, 1},    // up: 24 -> 16
		{8, 1},    // up: 16 -> 8
		{8, 1},    // up: 8 -> 0
		{1, 1},    // right: 0 -> 1
		{0x80, 1}, // action: fire main cannon (palettes 6..1 & 31)
		{0, 120},  // battle & explosion sequence
		{2, 1},    // left: 1 -> 0
		{0x80, 1}, // action: eject seat -> Part 16006
		{0, 120},  // eject cutscene
	}
	frames := 0
	for _, st := range seq {
		n, err := stepFrames(vm, PartTank, st.frames, func(int, *VM) int { return st.mask })
		frames += n
		if err != nil {
			return frames, err
		}
		if vm.Part != PartTank {
			break
		}
	}
	return frames, nil
}

// walk16006 profiles Part 16006 (Palace, Baths, Throne & Final Escape):
//  1. Bathhouse landing & corridor combat (rooms 74 -> 75, plus 76 & 77):
//     palettes 1, 2, 29.
//  2. Skylight teleport cutscene (room 100) -> crawl (room 145) -> final
//     lever room (room 146) -> pull lever: palettes 3, 11, 12, 14, 31.
func walk16006(data *awbase.Data, cfg ProfileCfg, prof *Profile, onFrame func(*VM, []byte, int)) (int, error) {
	frames := 0

	// 1. Bathhouse landing (room 74) -> guard combat in room 75.
	vm := New(data, cfg.Parts, cfg.InitialVars, prof, onFrame, cfg.Strings)
	if err := vm.LoadPart(PartPalace); err != nil {
		return frames, err
	}
	// Snapshot right after part init (frame 4) for fast room-edge entries.
	n, err := stepFrames(vm, PartPalace, 4, nil)
	frames += n
	if err != nil || vm.Part != PartPalace {
		return frames, err
	}
	base := vm.clone()

	// Continue from room 74 -> 75 sprinting & fighting guards.
	n, err = stepFrames(vm, PartPalace, 220, func(f int, v *VM) int {
		if v.Vars[0x67] == 74 {
			return 1 | 0x80
		}
		if f%30 < 3 {
			return 0x80
		}
		return 1 | 0x80
	})
	frames += n
	if err != nil {
		return frames, err
	}

	// 2. Arena rooms 76 & 77.
	for _, rm := range []int{76, 77} {
		rv := base.clone()
		enterRoomRight(rv, rm)
		n, err := stepFrames(rv, PartPalace, 90, func(f int, _ *VM) int {
			if f%28 < 4 {
				return 0x80
			}
			return 1
		})
		frames += n
		if err != nil {
			return frames, err
		}
	}

	// 3. Skylight teleport (room 100) -> Buddy rescue crawl (room 145) ->
	// final lever (room 146, x >= 263) -> laser beam finale (palettes 3, 11,
	// 12, 14, 31).
	rv := base.clone()
	enterRoomRight(rv, 100)
	n, err = stepFrames(rv, PartPalace, 700, func(f int, v *VM) int {
		if v.Vars[0x67] == 146 && v.Vars[0x01] >= 263 {
			if f%20 < 4 {
				return 0x80 // pull final lever
			}
			return 0
		}
		return 1 // crawl right
	})
	frames += n
	if err != nil {
		return frames, err
	}
	return frames, nil
}

// formatPartCoverage formats per-part live/total counts for diagnostics/tests.
func formatPartCoverage(res *WalkerResult) string {
	if res == nil {
		return ""
	}
	var pids []int
	for pid := range res.PerPartTotal {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	s := ""
	for i, pid := range pids {
		if i > 0 {
			s += ", "
		}
		s += fmt.Sprintf("%d:%d/%d", pid, res.PerPartLive[pid], res.PerPartTotal[pid])
	}
	return s
}
