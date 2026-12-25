package shirei

import (
	"math"
	"time"
)

const (
	touchHistoryCap   = 8
	touchVelTauSec    = 0.025
	touchVelWindowSec = 0.060
	touchVelStaleSec  = 0.065
	touchVelMaxSpeed  = 8000.0
	touchReversalSlop = 1.5
)

var touchProcessStart = time.Now()

type touchSample struct {
	pos Vec2
	t   float64
}

type touchTrackSlot struct {
	active      bool
	explicit    bool
	id          uint32
	origin      Vec2
	lastPos     Vec2
	lastMoveT   float64
	lastWallSec float64
	vel         Vec2
	maxTravel   float32
	claimed     bool

	samples     [touchHistoryCap]touchSample
	sampleCount int
	startIdx    [2]int
	axisDir     [2]float32
	revAnchor   [2]float32
}

func (u *UI) touchNowSec() float64 {
	if u != nil && u.touchClock != nil {
		return u.touchClock()
	}
	return time.Since(touchProcessStart).Seconds()
}

// SetTouchClock installs an optional monotonic clock (in seconds) on the active
// UI for deterministic touch-velocity testing without wall-clock sleeps. Pass
// nil to restore the default process monotonic clock.
func SetTouchClock(fn func() float64) {
	ui.touchClock = fn
}

func initTouchTrackSlot(tr *touchTrackSlot, id uint32, origin, pos Vec2, tSec, wallSec float64, explicit, claimed bool) {
	dist := float32(math.Hypot(float64(pos[0]-origin[0]), float64(pos[1]-origin[1])))
	*tr = touchTrackSlot{
		active:      true,
		explicit:    explicit,
		id:          id,
		origin:      origin,
		lastPos:     pos,
		lastMoveT:   tSec,
		lastWallSec: wallSec,
		maxTravel:   dist,
		claimed:     claimed,
		sampleCount: 1,
		revAnchor:   [2]float32{pos[0], pos[1]},
	}
	tr.samples[0] = touchSample{pos: pos, t: tSec}
}

func recordTouchMoveSlot(tr *touchTrackSlot, pos Vec2, tSec float64) {
	if tSec < tr.lastMoveT {
		tSec = tr.lastMoveT
	}
	dx := pos[0] - tr.origin[0]
	dy := pos[1] - tr.origin[1]
	if dist := float32(math.Hypot(float64(dx), float64(dy))); dist > tr.maxTravel {
		tr.maxTravel = dist
	}

	// Detect per-axis direction reversals (> 1.5pt back from extremum) and
	// cut pre-reversal history on that axis so reversing a drag immediately
	// reflects the new direction's velocity.
	for axis := range 2 {
		v := pos[axis]
		dir := tr.axisDir[axis]
		if dir == 0 {
			delta := v - tr.origin[axis]
			if delta > touchReversalSlop {
				tr.axisDir[axis] = 1
				tr.revAnchor[axis] = v
			} else if delta < -touchReversalSlop {
				tr.axisDir[axis] = -1
				tr.revAnchor[axis] = v
			}
		} else if dir > 0 {
			if v >= tr.revAnchor[axis] {
				tr.revAnchor[axis] = v
			} else if tr.revAnchor[axis]-v > touchReversalSlop {
				tr.axisDir[axis] = -1
				// Cut history to the peak sample near revAnchor.
				peakIdx := max(0, tr.sampleCount-1)
				bestVal := float32(-math.MaxFloat32)
				for i := tr.startIdx[axis]; i < tr.sampleCount; i++ {
					if tr.samples[i].pos[axis] >= bestVal {
						bestVal = tr.samples[i].pos[axis]
						peakIdx = i
					}
				}
				tr.startIdx[axis] = peakIdx
				tr.revAnchor[axis] = v
			}
		} else {
			if v <= tr.revAnchor[axis] {
				tr.revAnchor[axis] = v
			} else if v-tr.revAnchor[axis] > touchReversalSlop {
				tr.axisDir[axis] = 1
				// Cut history to the trough sample near revAnchor.
				troughIdx := max(0, tr.sampleCount-1)
				bestVal := float32(math.MaxFloat32)
				for i := tr.startIdx[axis]; i < tr.sampleCount; i++ {
					if tr.samples[i].pos[axis] <= bestVal {
						bestVal = tr.samples[i].pos[axis]
						troughIdx = i
					}
				}
				tr.startIdx[axis] = troughIdx
				tr.revAnchor[axis] = v
			}
		}
	}

	// Coalesce duplicate-timestamp move samples in place; otherwise append to
	// the fixed 8-sample ring.
	if tr.sampleCount > 0 && tSec-tr.samples[tr.sampleCount-1].t <= 1e-6 {
		tr.samples[tr.sampleCount-1].pos = pos
	} else if tr.sampleCount < touchHistoryCap {
		tr.samples[tr.sampleCount] = touchSample{pos: pos, t: tSec}
		tr.sampleCount++
	} else {
		copy(tr.samples[:touchHistoryCap-1], tr.samples[1:touchHistoryCap])
		tr.samples[touchHistoryCap-1] = touchSample{pos: pos, t: tSec}
		if tr.startIdx[0] > 0 {
			tr.startIdx[0]--
		}
		if tr.startIdx[1] > 0 {
			tr.startIdx[1]--
		}
	}

	tr.lastPos = pos
	tr.lastMoveT = tSec
	tr.vel = computeTouchSlotVelocity(tr, tSec)
}

func computeTouchSlotVelocity(tr *touchTrackSlot, nowT float64) Vec2 {
	if tr.sampleCount < 2 {
		return Vec2{}
	}
	var out Vec2
	for axis := range 2 {
		firstSeg := max(1, tr.startIdx[axis]+1)
		var sumDP float64
		var sumDT float64
		for i := firstSeg; i < tr.sampleCount; i++ {
			s0 := tr.samples[i-1]
			s1 := tr.samples[i]
			dt := s1.t - s0.t
			if dt <= 1e-5 || dt > 0.150 {
				continue
			}
			// Keep segments inside the trailing 60ms window, always allowing
			// the latest segment when <= 120ms so 30–60Hz frame steps resolve cleanly.
			if i < tr.sampleCount-1 && nowT-s0.t > touchVelWindowSec {
				continue
			}
			if i == tr.sampleCount-1 && nowT-s0.t > 0.120 {
				continue
			}
			midAge := max(0.0, nowT-0.5*(s0.t+s1.t))
			w := math.Exp(-midAge / touchVelTauSec)
			sumDP += w * float64(s1.pos[axis]-s0.pos[axis])
			sumDT += w * dt
		}
		if sumDT > 1e-6 {
			out[axis] = float32(sumDP / sumDT)
		}
	}
	if mag := math.Hypot(float64(out[0]), float64(out[1])); mag > touchVelMaxSpeed && mag > 0 {
		scale := float32(touchVelMaxSpeed / mag)
		out[0] *= scale
		out[1] *= scale
	}
	return out
}

func finalizeTouchEndSlot(tr *touchTrackSlot, pos Vec2, tSec float64, cancelled bool) TouchInfo {
	if !cancelled {
		moveDist := math.Hypot(float64(pos[0]-tr.lastPos[0]), float64(pos[1]-tr.lastPos[1]))
		if moveDist > 0.25 && tSec > tr.lastMoveT {
			recordTouchMoveSlot(tr, pos, tSec)
		} else {
			if tSec-tr.lastMoveT > touchVelStaleSec {
				tr.vel = Vec2{}
			}
			dx := pos[0] - tr.origin[0]
			dy := pos[1] - tr.origin[1]
			if dist := float32(math.Hypot(float64(dx), float64(dy))); dist > tr.maxTravel {
				tr.maxTravel = dist
			}
			tr.lastPos = pos
		}
	}
	vel := tr.vel
	if cancelled {
		vel = Vec2{}
	}
	ended := TouchInfo{
		Active:    false,
		Id:        tr.id,
		Pos:       tr.lastPos,
		Origin:    tr.origin,
		Vel:       vel,
		MaxTravel: tr.maxTravel,
		Cancelled: cancelled,
		Claimed:   tr.claimed,
	}
	*tr = touchTrackSlot{}
	return ended
}

// RecordTouchBegin records a new hardware touch contact in slot with hardware
// timestamp tSec (seconds), populating Input.Touches[slot] and FrameInput.TouchesBegan.
func RecordTouchBegin(slot int, id uint32, pos Vec2, tSec float64) {
	if slot < 0 || slot >= MaxTouches || id == 0 {
		return
	}
	wallSec := ui.touchNowSec()
	initTouchTrackSlot(&ui.touchSlots[slot], id, pos, pos, tSec, wallSec, true, false)
	ui.Host.Input.Touches[slot] = TouchInfo{
		Active: true,
		Id:     id,
		Pos:    pos,
		Origin: pos,
	}
	fi := &ui.Host.FrameInput
	for i := 0; i < fi.TouchesBeganCount; i++ {
		if fi.TouchesBegan[i] == id {
			return
		}
	}
	if fi.TouchesBeganCount < MaxTouches {
		fi.TouchesBegan[fi.TouchesBeganCount] = id
		fi.TouchesBeganCount++
	}
}

// RecordTouchMove records a hardware touch movement sample in slot at hardware
// timestamp tSec (seconds), updating Origin, MaxTravel, and recency-weighted Vel.
func RecordTouchMove(slot int, pos Vec2, tSec float64) {
	if slot < 0 || slot >= MaxTouches {
		return
	}
	tr := &ui.touchSlots[slot]
	inTouch := &ui.Host.Input.Touches[slot]
	if !tr.active {
		if !inTouch.Active || inTouch.Id == 0 {
			return
		}
		initTouchTrackSlot(tr, inTouch.Id, inTouch.Pos, inTouch.Pos, tSec, ui.touchNowSec(), true, inTouch.Claimed)
	}
	tr.explicit = true
	tr.lastWallSec = ui.touchNowSec()
	if inTouch.Claimed {
		tr.claimed = true
	}
	recordTouchMoveSlot(tr, pos, tSec)
	inTouch.Active = true
	inTouch.Id = tr.id
	inTouch.Pos = pos
	inTouch.Origin = tr.origin
	inTouch.Vel = tr.vel
	inTouch.MaxTravel = tr.maxTravel
	inTouch.Claimed = tr.claimed
}

// RecordTouchEnd finalizes an ending or cancelled touch contact in slot at
// hardware timestamp tSec (seconds), clears Input.Touches[slot], records the
// snapshot into FrameInput.TouchesEnded / EndedTouches, and returns it.
func RecordTouchEnd(slot int, pos Vec2, tSec float64, cancelled bool) TouchInfo {
	if slot < 0 || slot >= MaxTouches {
		return TouchInfo{}
	}
	tr := &ui.touchSlots[slot]
	inTouch := &ui.Host.Input.Touches[slot]
	if !tr.active {
		if !inTouch.Active || inTouch.Id == 0 {
			*inTouch = TouchInfo{}
			return TouchInfo{}
		}
		origin := inTouch.Origin
		if origin == (Vec2{}) && inTouch.MaxTravel == 0 {
			origin = inTouch.Pos
		}
		initTouchTrackSlot(tr, inTouch.Id, origin, inTouch.Pos, tSec, ui.touchNowSec(), true, inTouch.Claimed)
		if inTouch.MaxTravel > tr.maxTravel {
			tr.maxTravel = inTouch.MaxTravel
		}
	}
	if inTouch.Claimed {
		tr.claimed = true
	}
	ended := finalizeTouchEndSlot(tr, pos, tSec, cancelled)
	*inTouch = TouchInfo{}

	if ended.Id != 0 {
		fi := &ui.Host.FrameInput
		placed := false
		for i := 0; i < fi.TouchesEndedCount; i++ {
			if fi.TouchesEnded[i] == ended.Id {
				fi.EndedTouches[i] = ended
				placed = true
				break
			}
		}
		if !placed && fi.TouchesEndedCount < MaxTouches {
			idx := fi.TouchesEndedCount
			fi.TouchesEnded[idx] = ended.Id
			fi.EndedTouches[idx] = ended
			fi.TouchesEndedCount++
		}
	}
	return ended
}

// reconcileTouchTrackingLocked synchronizes ui.touchSlots with any direct
// mutations to ui.Host.Input.Touches / FrameInput.TouchesEnded (used by
// headless RunFrameFn tests and web backends).
func reconcileTouchTrackingLocked() {
	nowSec := ui.touchNowSec()
	fi := &ui.Host.FrameInput

	storeEnded := func(ended TouchInfo) {
		if ended.Id == 0 {
			return
		}
		for k := 0; k < fi.TouchesEndedCount; k++ {
			if fi.TouchesEnded[k] == ended.Id {
				if fi.EndedTouches[k].Id == 0 {
					if fi.EndedTouches[k].Cancelled {
						ended.Cancelled = true
						ended.Vel = Vec2{}
					}
					if fi.EndedTouches[k].Claimed {
						ended.Claimed = true
					}
					fi.EndedTouches[k] = ended
				}
				return
			}
		}
	}

	for slot := range MaxTouches {
		inTouch := &ui.Host.Input.Touches[slot]
		tr := &ui.touchSlots[slot]

		if inTouch.Active && inTouch.Id != 0 {
			if tr.active && tr.id != inTouch.Id {
				ended := finalizeTouchEndSlot(tr, tr.lastPos, nowSec, false)
				storeEnded(ended)
			}
			if !tr.active {
				origin := inTouch.Origin
				if origin == (Vec2{}) && inTouch.MaxTravel == 0 {
					origin = inTouch.Pos
				}
				initTouchTrackSlot(tr, inTouch.Id, origin, inTouch.Pos, nowSec, nowSec, false, inTouch.Claimed)
				if inTouch.MaxTravel > tr.maxTravel {
					tr.maxTravel = inTouch.MaxTravel
				}
			} else {
				if inTouch.Claimed {
					tr.claimed = true
				}
				if inTouch.Pos != tr.lastPos {
					tr.explicit = false
					tr.lastWallSec = nowSec
					recordTouchMoveSlot(tr, inTouch.Pos, nowSec)
				} else {
					idleSec := nowSec - tr.lastMoveT
					if tr.explicit {
						idleSec = nowSec - tr.lastWallSec
					}
					if idleSec > touchVelStaleSec {
						tr.vel = Vec2{}
					}
				}
			}
			inTouch.Origin = tr.origin
			inTouch.Vel = tr.vel
			inTouch.MaxTravel = tr.maxTravel
			inTouch.Claimed = tr.claimed
		} else if tr.active {
			tEnd := nowSec
			if tr.explicit {
				tEnd = tr.lastMoveT + max(0.0, nowSec-tr.lastWallSec)
			}
			ended := finalizeTouchEndSlot(tr, tr.lastPos, tEnd, false)
			storeEnded(ended)
		}
	}
}

// EndedTouchById returns the finalized TouchInfo snapshot for a contact that
// ended during the current frame, if present in FrameInput.TouchesEnded.
func EndedTouchById(id uint32) (TouchInfo, bool) {
	if id == 0 {
		return TouchInfo{}, false
	}
	fi := &ui.Host.FrameInput
	for i := 0; i < fi.TouchesEndedCount; i++ {
		if fi.EndedTouches[i].Id == id {
			return fi.EndedTouches[i], true
		}
		if fi.TouchesEnded[i] == id {
			et := fi.EndedTouches[i]
			et.Id = id
			return et, true
		}
	}
	return TouchInfo{}, false
}

// ClaimTouch marks contact id as owned by a drag/swipe/spring-catch gesture so
// underlying buttons drop Active press state and never fire Clicked on lift.
func ClaimTouch(id uint32) {
	if id == 0 {
		return
	}
	for slot := range MaxTouches {
		if ui.touchSlots[slot].active && ui.touchSlots[slot].id == id {
			ui.touchSlots[slot].claimed = true
		}
		if ui.Host.Input.Touches[slot].Active && ui.Host.Input.Touches[slot].Id == id {
			ui.Host.Input.Touches[slot].Claimed = true
		}
	}
	fi := &ui.Host.FrameInput
	for i := 0; i < fi.TouchesEndedCount; i++ {
		if fi.TouchesEnded[i] == id || fi.EndedTouches[i].Id == id {
			fi.EndedTouches[i].Id = id
			fi.EndedTouches[i].Claimed = true
		}
	}
}

// IsTouchTapCandidate reports whether contact id is still eligible to complete
// a tap/click (not cancelled, not claimed by a gesture, and MaxTravel < TouchTapSlop).
func IsTouchTapCandidate(id uint32) bool {
	if id == 0 {
		return false
	}
	if ti, ok := TouchById(id); ok {
		return !ti.Cancelled && !ti.Claimed && ti.MaxTravel < TouchTapSlop
	}
	if et, ok := EndedTouchById(id); ok {
		return !et.Cancelled && !et.Claimed && et.MaxTravel < TouchTapSlop
	}
	return false
}
