//go:build darwin && !ios

package app

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// AudioQueue output via purego — no cgo, so this file is not what keeps
// darwin builds on CGO_ENABLED=1 (cocoabackend still is). 3 × 256 frames
// at 44.1kHz ≈ 17ms of output latency.
//
// Sleep, DarkWake, and revival: when a MacBook enters sleep or clamshell
// DarkWake, macOS drops the kIOPMSystemCapabilityAudio power capability while
// user-space goroutines continue running during DarkWake maintenance windows.
// Calling AudioQueueStart in that state blocks inside AudioToolbox for 15s
// (holding coreaudiod idle-sleep assertions) before failing with -66681
// (kAudioQueueErr_CannotStart). We observe IOKit system power transitions to
// tear down the queue cleanly on WillSleep and nudge the watchdog on
// HasPoweredOn, and gate queue creation on both IOPMrootDomain's live audio
// capability and an alive CoreAudio default output device.

const (
	audioToolboxPath   = "/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox"
	coreAudioPath      = "/System/Library/Frameworks/CoreAudio.framework/CoreAudio"
	ioKitPath          = "/System/Library/Frameworks/IOKit.framework/IOKit"
	coreFoundationPath = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	libSystemPath      = "/usr/lib/libSystem.B.dylib"

	kAudioFormatLinearPCM        = 0x6C70636D // 'lpcm'
	kLinearPCMFormatFlagIsFloat  = 1
	kLinearPCMFormatFlagIsPacked = 8

	kAudioQueueErr_CannotStart    = -66681
	kAudioQueueErr_InvalidDevice  = -66680
	kAudioQueueErr_CannotStartYet = -66665

	kAudioObjectUnknown                       = 0
	kAudioObjectSystemObject                  = 1
	kAudioObjectPropertyScopeGlobal           = 0x676C6F62 // 'glob'
	kAudioObjectPropertyElementMain           = 0
	kAudioHardwarePropertyDefaultOutputDevice = 0x644F7574 // 'dOut'
	kAudioHardwarePropertyIsInitingOrExiting  = 0x696E6F74 // 'inot'
	kAudioDevicePropertyDeviceIsAlive         = 0x6C69766E // 'livn'

	kCFStringEncodingUTF8 = 0x08000100
	kCFNumberSInt32Type   = 3

	kIOMessageCanSystemSleep     = 0xE0000270
	kIOMessageSystemWillSleep    = 0xE0000280
	kIOMessageSystemWillNotSleep = 0xE0000290
	kIOMessageSystemHasPoweredOn = 0xE0000300

	kIOPMSystemCapabilityAudio = 0x04

	// sleepQuiesceWindow bounds how long a WillSleep notification suppresses
	// restarts before deferring to IOPMrootDomain's live System Capabilities
	// bitmask (macOS enforces a 30s sleep acknowledgement ceiling).
	sleepQuiesceWindow = 35 * time.Second

	aqChunkFrames = 256
	aqNumBufs     = 3
)

// audioStreamBasicDescription is CoreAudio's AudioStreamBasicDescription (40 bytes).
type audioStreamBasicDescription struct {
	sampleRate       float64
	formatID         uint32
	formatFlags      uint32
	bytesPerPacket   uint32
	framesPerPacket  uint32
	bytesPerFrame    uint32
	channelsPerFrame uint32
	bitsPerChannel   uint32
	reserved         uint32
}

// audioQueueBuffer is AudioQueueBuffer on 64-bit Darwin (56 bytes).
type audioQueueBuffer struct {
	audioDataBytesCapacity    uint32
	_                         uint32
	audioData                 uintptr
	audioDataByteSize         uint32
	_2                        uint32
	userData                  uintptr
	packetDescriptionCapacity uint32
	_3                        uint32
	packetDescriptions        uintptr
	packetDescriptionCount    uint32
	_4                        uint32
}

// audioObjectPropertyAddress is CoreAudio's AudioObjectPropertyAddress (12 bytes).
type audioObjectPropertyAddress struct {
	selector uint32
	scope    uint32
	element  uint32
}

var (
	audioOnce    sync.Once
	audioBindErr error

	audioQueueNewOutput      func(asbd *audioStreamBasicDescription, callback, userData, runLoop, runLoopMode uintptr, flags uint32, outAQ *uintptr) int32
	audioQueueAllocateBuffer func(aq uintptr, byteSize uint32, outBuf *uintptr) int32
	audioQueueEnqueueBuffer  func(aq, buf uintptr, numPacketDescs uint32, packetDescs uintptr) int32
	audioQueueStart          func(aq, startTime uintptr) int32
	audioQueuePause          func(aq uintptr) int32
	audioQueueDispose        func(aq uintptr, immediate uint8) int32

	audioObjectGetPropertyData func(objectID uint32, address *audioObjectPropertyAddress, qualifierDataSize uint32, qualifierData uintptr, dataSize *uint32, outData *uint32) int32

	cfStringCreateWithCString func(alloc uintptr, cStr string, encoding uint32) uintptr
	cfGetTypeID               func(cf uintptr) uintptr
	cfNumberGetTypeID         func() uintptr
	cfNumberGetValue          func(number uintptr, theType uintptr, valuePtr *int32) uint8
	cfRelease                 func(cf uintptr)

	ioServiceMatching                  func(name string) uintptr
	ioServiceGetMatchingService        func(mainPort uint32, matching uintptr) uint32
	ioRegistryEntryCreateCFProperty    func(entry uint32, key uintptr, allocator uintptr, options uint32) uintptr
	ioRegisterForSystemPower           func(refcon uintptr, portRef *uintptr, callback uintptr, notifier *uint32) uint32
	ioNotificationPortSetDispatchQueue func(notify uintptr, queue uintptr)
	ioNotificationPortDestroy          func(notify uintptr)
	ioAllowPowerChange                 func(kernelPort uint32, notificationID uintptr) int32

	dispatchQueueCreate func(label string, attr uintptr) uintptr

	aqCallbackPC uintptr
	pmCallbackPC uintptr

	gIOPMRootEntry           uint32
	gCFStrSystemCapabilities uintptr
	gPMRootPort              atomic.Uint32
	gSleepUntilNano          atomic.Int64

	gQueueMu       sync.Mutex
	gQueue         uintptr
	gStoppingQueue atomic.Uintptr
	gSampleRate    float64
	gBufferFrames  int
)

func bindAudioToolbox() error {
	audioOnce.Do(func() {
		lib, err := purego.Dlopen(audioToolboxPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			audioBindErr = fmt.Errorf("AudioToolbox: %w", err)
			return
		}
		purego.RegisterLibFunc(&audioQueueNewOutput, lib, "AudioQueueNewOutput")
		purego.RegisterLibFunc(&audioQueueAllocateBuffer, lib, "AudioQueueAllocateBuffer")
		purego.RegisterLibFunc(&audioQueueEnqueueBuffer, lib, "AudioQueueEnqueueBuffer")
		purego.RegisterLibFunc(&audioQueueStart, lib, "AudioQueueStart")
		purego.RegisterLibFunc(&audioQueuePause, lib, "AudioQueuePause")
		purego.RegisterLibFunc(&audioQueueDispose, lib, "AudioQueueDispose")
		aqCallbackPC = purego.NewCallback(aqCallback)

		if caLib, err := purego.Dlopen(coreAudioPath, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			purego.RegisterLibFunc(&audioObjectGetPropertyData, caLib, "AudioObjectGetPropertyData")
		}

		cfLib, cfErr := purego.Dlopen(coreFoundationPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		ioLib, ioErr := purego.Dlopen(ioKitPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		sysLib, sysErr := purego.Dlopen(libSystemPath, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if cfErr == nil && ioErr == nil && sysErr == nil {
			purego.RegisterLibFunc(&cfStringCreateWithCString, cfLib, "CFStringCreateWithCString")
			purego.RegisterLibFunc(&cfGetTypeID, cfLib, "CFGetTypeID")
			purego.RegisterLibFunc(&cfNumberGetTypeID, cfLib, "CFNumberGetTypeID")
			purego.RegisterLibFunc(&cfNumberGetValue, cfLib, "CFNumberGetValue")
			purego.RegisterLibFunc(&cfRelease, cfLib, "CFRelease")

			purego.RegisterLibFunc(&ioServiceMatching, ioLib, "IOServiceMatching")
			purego.RegisterLibFunc(&ioServiceGetMatchingService, ioLib, "IOServiceGetMatchingService")
			purego.RegisterLibFunc(&ioRegistryEntryCreateCFProperty, ioLib, "IORegistryEntryCreateCFProperty")
			purego.RegisterLibFunc(&ioRegisterForSystemPower, ioLib, "IORegisterForSystemPower")
			purego.RegisterLibFunc(&ioNotificationPortSetDispatchQueue, ioLib, "IONotificationPortSetDispatchQueue")
			purego.RegisterLibFunc(&ioNotificationPortDestroy, ioLib, "IONotificationPortDestroy")
			purego.RegisterLibFunc(&ioAllowPowerChange, ioLib, "IOAllowPowerChange")

			purego.RegisterLibFunc(&dispatchQueueCreate, sysLib, "dispatch_queue_create")

			if match := ioServiceMatching("IOPMrootDomain"); match != 0 {
				// IOServiceGetMatchingService consumes the matching dictionary reference.
				gIOPMRootEntry = ioServiceGetMatchingService(0, match)
			}
			gCFStrSystemCapabilities = cfStringCreateWithCString(0, "System Capabilities", kCFStringEncodingUTF8)

			pmCallbackPC = purego.NewCallback(pmCallback)
			if dq := dispatchQueueCreate("go.hasen.dev.shirei.audio.pm", 0); dq != 0 {
				var notifyPort uintptr
				var notifier uint32
				rootPort := ioRegisterForSystemPower(0, &notifyPort, pmCallbackPC, &notifier)
				if rootPort != 0 && notifyPort != 0 {
					gPMRootPort.Store(rootPort)
					ioNotificationPortSetDispatchQueue(notifyPort, dq)
				} else if notifyPort != 0 {
					ioNotificationPortDestroy(notifyPort)
				}
			}
		}
	})
	return audioBindErr
}

func ptr[T any](p uintptr) *T {
	return *(**T)(unsafe.Pointer(&p))
}

func aqCallback(_, aq, buf uintptr) {
	// AudioQueueDispose synchronously flushes enqueued buffers through this
	// callback; skip filling and re-enqueuing on a queue being torn down.
	if aq == 0 || aq == gStoppingQueue.Load() {
		return
	}
	b := ptr[audioQueueBuffer](buf)
	n := int(b.audioDataBytesCapacity / 4)
	out := unsafe.Slice(ptr[float32](b.audioData), n)
	audioNoteFill()
	if fill := audioFill; fill != nil {
		fill(out)
	} else {
		clear(out)
	}
	b.audioDataByteSize = b.audioDataBytesCapacity
	audioQueueEnqueueBuffer(aq, buf, 0, 0)
}

func disposeQueueLocked(aq uintptr) {
	if aq == 0 {
		return
	}
	gStoppingQueue.Store(aq)
	audioQueueDispose(aq, 1)
	gStoppingQueue.Store(0)
}

func systemSleeping() bool {
	until := gSleepUntilNano.Load()
	return until > 0 && time.Now().UnixNano() < until
}

// systemAudioCapable queries IOPMrootDomain's "System Capabilities" bitmask to
// detect DarkWake / sleep states where CPU runs without the Audio capability.
func systemAudioCapable() bool {
	if gIOPMRootEntry == 0 || gCFStrSystemCapabilities == 0 || ioRegistryEntryCreateCFProperty == nil {
		return true
	}
	prop := ioRegistryEntryCreateCFProperty(gIOPMRootEntry, gCFStrSystemCapabilities, 0, 0)
	if prop == 0 {
		return true
	}
	defer cfRelease(prop)
	if cfGetTypeID(prop) != cfNumberGetTypeID() {
		return true
	}
	var caps int32
	if cfNumberGetValue(prop, kCFNumberSInt32Type, &caps) == 0 {
		return true
	}
	return caps&kIOPMSystemCapabilityAudio != 0
}

// defaultOutputDeviceAlive checks CoreAudio HAL for a live default output device.
func defaultOutputDeviceAlive() bool {
	if audioObjectGetPropertyData == nil {
		return true
	}
	initAddr := audioObjectPropertyAddress{
		selector: kAudioHardwarePropertyIsInitingOrExiting,
		scope:    kAudioObjectPropertyScopeGlobal,
		element:  kAudioObjectPropertyElementMain,
	}
	var initing uint32
	size := uint32(4)
	if st := audioObjectGetPropertyData(kAudioObjectSystemObject, &initAddr, 0, 0, &size, &initing); st == 0 && initing != 0 {
		return false
	}

	devAddr := audioObjectPropertyAddress{
		selector: kAudioHardwarePropertyDefaultOutputDevice,
		scope:    kAudioObjectPropertyScopeGlobal,
		element:  kAudioObjectPropertyElementMain,
	}
	var devID uint32
	size = 4
	if st := audioObjectGetPropertyData(kAudioObjectSystemObject, &devAddr, 0, 0, &size, &devID); st != 0 || devID == kAudioObjectUnknown {
		return false
	}

	aliveAddr := audioObjectPropertyAddress{
		selector: kAudioDevicePropertyDeviceIsAlive,
		scope:    kAudioObjectPropertyScopeGlobal,
		element:  kAudioObjectPropertyElementMain,
	}
	var alive uint32
	size = 4
	if st := audioObjectGetPropertyData(devID, &aliveAddr, 0, 0, &size, &alive); st == 0 && alive == 0 {
		return false
	}
	return true
}

func audioOutputReady() bool {
	if systemSleeping() {
		return false
	}
	if !systemAudioCapable() {
		return false
	}
	return defaultOutputDeviceAlive()
}

func handlePowerMessage(messageType uint32, messageArgument uintptr) {
	switch messageType {
	case kIOMessageCanSystemSleep:
		if root := gPMRootPort.Load(); root != 0 && ioAllowPowerChange != nil {
			ioAllowPowerChange(root, messageArgument)
		}
	case kIOMessageSystemWillSleep:
		gSleepUntilNano.Store(time.Now().Add(sleepQuiesceWindow).UnixNano())
		if root := gPMRootPort.Load(); root != 0 && ioAllowPowerChange != nil {
			ioAllowPowerChange(root, messageArgument)
		}
		go audioSuspendForSleep()
	case kIOMessageSystemWillNotSleep, kIOMessageSystemHasPoweredOn:
		gSleepUntilNano.Store(0)
		signalAudioWake()
	}
}

func pmCallback(_ uintptr, _ uint32, messageType uint32, messageArgument uintptr) {
	handlePowerMessage(messageType, messageArgument)
}

func audioSuspendForSleep() {
	gQueueMu.Lock()
	defer gQueueMu.Unlock()

	if !systemSleeping() {
		return
	}
	if gQueue != 0 {
		disposeQueueLocked(gQueue)
		gQueue = 0
	}
	audioLastFill.Store(0)
}

func createAndStartLocked() int32 {
	asbd := audioStreamBasicDescription{
		sampleRate:       gSampleRate,
		formatID:         kAudioFormatLinearPCM,
		formatFlags:      kLinearPCMFormatFlagIsFloat | kLinearPCMFormatFlagIsPacked,
		bytesPerPacket:   4,
		framesPerPacket:  1,
		bytesPerFrame:    4,
		channelsPerFrame: 1,
		bitsPerChannel:   32,
	}
	var aq uintptr
	st := audioQueueNewOutput(&asbd, aqCallbackPC, 0, 0, 0, 0, &aq)
	runtime.KeepAlive(&asbd)
	if st != 0 {
		return st
	}
	byteSize := uint32(gBufferFrames * 4)
	for i := 0; i < aqNumBufs; i++ {
		var buf uintptr
		if st := audioQueueAllocateBuffer(aq, byteSize, &buf); st != 0 {
			disposeQueueLocked(aq)
			return st
		}
		b := ptr[audioQueueBuffer](buf)
		out := unsafe.Slice(ptr[float32](b.audioData), gBufferFrames)
		clear(out)
		b.audioDataByteSize = b.audioDataBytesCapacity
		if st := audioQueueEnqueueBuffer(aq, buf, 0, 0); st != 0 {
			disposeQueueLocked(aq)
			return st
		}
	}
	if st := audioQueueStart(aq, 0); st != 0 {
		disposeQueueLocked(aq)
		return st
	}
	gQueue = aq
	return 0
}

func audioRestart() error {
	gQueueMu.Lock()
	defer gQueueMu.Unlock()

	if gQueue != 0 {
		disposeQueueLocked(gQueue)
		gQueue = 0
	}
	if !audioOutputReady() {
		return errAudioUnavailable
	}
	if st := createAndStartLocked(); st != 0 {
		if st == kAudioQueueErr_CannotStartYet || !audioOutputReady() {
			return fmt.Errorf("%w: AudioQueue error %d", errAudioUnavailable, st)
		}
		return fmt.Errorf("AudioQueue error %d", st)
	}
	return nil
}

func audioStart(sampleRate int) error {
	if err := bindAudioToolbox(); err != nil {
		return err
	}
	gSampleRate = float64(sampleRate)
	gBufferFrames = aqChunkFrames
	if err := audioRestart(); err != nil {
		return err
	}
	audioLastFill.Store(time.Now().UnixNano())
	go audioWatchdog(audioRestart)
	return nil
}

// audioPause stops callbacks without tearing the queue down — it simulates
// the queue dying, so the watchdog test can exercise the revival path.
// Test hook only.
func audioPause() error {
	gQueueMu.Lock()
	defer gQueueMu.Unlock()

	if gQueue == 0 {
		return fmt.Errorf("AudioQueue error -1")
	}
	if st := audioQueuePause(gQueue); st != 0 {
		return fmt.Errorf("AudioQueue error %d", st)
	}
	return nil
}
