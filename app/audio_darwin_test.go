//go:build darwin && !ios

package app

import (
	"errors"
	"testing"
	"time"
	"unsafe"
)

func TestAudioQueueLayouts(t *testing.T) {
	if g, w := unsafe.Sizeof(audioStreamBasicDescription{}), uintptr(40); g != w {
		t.Fatalf("AudioStreamBasicDescription size %d, want %d", g, w)
	}
	if g, w := unsafe.Sizeof(audioQueueBuffer{}), uintptr(56); g != w {
		t.Fatalf("AudioQueueBuffer size %d, want %d", g, w)
	}
	b := audioQueueBuffer{}
	if g, w := unsafe.Offsetof(b.audioData), uintptr(8); g != w {
		t.Fatalf("mAudioData offset %d, want %d", g, w)
	}
	if g, w := unsafe.Offsetof(b.audioDataByteSize), uintptr(16); g != w {
		t.Fatalf("mAudioDataByteSize offset %d, want %d", g, w)
	}
	if g, w := unsafe.Sizeof(audioObjectPropertyAddress{}), uintptr(12); g != w {
		t.Fatalf("AudioObjectPropertyAddress size %d, want %d", g, w)
	}
	addr := audioObjectPropertyAddress{}
	if g, w := unsafe.Offsetof(addr.scope), uintptr(4); g != w {
		t.Fatalf("mScope offset %d, want %d", g, w)
	}
	if g, w := unsafe.Offsetof(addr.element), uintptr(8); g != w {
		t.Fatalf("mElement offset %d, want %d", g, w)
	}
}

func TestDarwinAudioBindingsAndSleepWakeLifecycle(t *testing.T) {
	if err := bindAudioToolbox(); err != nil {
		t.Fatalf("bindAudioToolbox: %v", err)
	}
	if audioObjectGetPropertyData == nil {
		t.Fatal("expected CoreAudio AudioObjectGetPropertyData bound")
	}
	if gIOPMRootEntry == 0 || gCFStrSystemCapabilities == 0 {
		t.Fatalf("expected IOPMrootDomain entry and capability key bound (entry=%d key=%#x)", gIOPMRootEntry, gCFStrSystemCapabilities)
	}

	// Live queries against IOKit IOPMrootDomain and CoreAudio HAL must execute cleanly.
	_ = systemAudioCapable()
	_ = defaultOutputDeviceAlive()

	// Exercise the WillSleep -> restart gated -> HasPoweredOn lifecycle without
	// sending synthetic notification IDs to the live kernel power port.
	savedPort := gPMRootPort.Swap(0)
	savedSleep := gSleepUntilNano.Load()
	savedLastFill := audioLastFill.Load()
	t.Cleanup(func() {
		gSleepUntilNano.Store(savedSleep)
		gPMRootPort.Store(savedPort)
		audioLastFill.Store(savedLastFill)
	})

	select {
	case <-audioWakeCh:
	default:
	}

	audioLastFill.Store(time.Now().UnixNano())
	handlePowerMessage(kIOMessageSystemWillSleep, 0)
	if !systemSleeping() {
		t.Fatal("expected systemSleeping() true after kIOMessageSystemWillSleep")
	}
	if audioOutputReady() {
		t.Fatal("expected audioOutputReady() false while systemSleeping()")
	}

	// Wait for the async audioSuspendForSleep goroutine to clear audioLastFill.
	deadline := time.Now().Add(500 * time.Millisecond)
	for audioLastFill.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("expected audioSuspendForSleep to zero audioLastFill")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// While sleeping, audioRestart must return errAudioUnavailable promptly
	// rather than blocking inside AudioQueueStart for 15s.
	start := time.Now()
	err := audioRestart()
	if !errors.Is(err, errAudioUnavailable) {
		t.Fatalf("audioRestart while sleeping = %v, want errAudioUnavailable", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("audioRestart while sleeping took %v, expected immediate fast-fail", elapsed)
	}

	handlePowerMessage(kIOMessageSystemHasPoweredOn, 0)
	if systemSleeping() {
		t.Fatal("expected systemSleeping() false after kIOMessageSystemHasPoweredOn")
	}
	select {
	case <-audioWakeCh:
	default:
		t.Fatal("expected kIOMessageSystemHasPoweredOn to signal audioWakeCh")
	}
}

func TestDarwinCallbackSkipsStoppingQueue(t *testing.T) {
	savedFill := audioFill
	savedLastFill := audioLastFill.Load()
	savedStopping := gStoppingQueue.Load()
	t.Cleanup(func() {
		audioFill = savedFill
		audioLastFill.Store(savedLastFill)
		gStoppingQueue.Store(savedStopping)
	})

	fillCalls := 0
	audioFill = func(out []float32) {
		fillCalls++
	}
	audioLastFill.Store(777)

	const fakeQueue = uintptr(0xDEADBEEF)
	var samples [aqChunkFrames]float32
	buf := audioQueueBuffer{
		audioDataBytesCapacity: aqChunkFrames * 4,
		audioData:              uintptr(unsafe.Pointer(&samples[0])),
	}

	gStoppingQueue.Store(fakeQueue)
	aqCallback(0, fakeQueue, uintptr(unsafe.Pointer(&buf)))

	if fillCalls != 0 {
		t.Fatalf("aqCallback called audioFill %d times on stopping queue, want 0", fillCalls)
	}
	if got := audioLastFill.Load(); got != 777 {
		t.Fatalf("aqCallback modified audioLastFill to %d on stopping queue, want 777", got)
	}
}
