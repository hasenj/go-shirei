package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync/atomic"
	"time"
)

// AudioFillFn fills out with mono float32 samples at the sample rate passed
// to StartAudio. It is called on the platform's audio thread — keep it quick
// and allocation-free (a mixer draining its voices, not a place to do work).
type AudioFillFn func(out []float32)

// audioFill is both the started-guard and the dispatch target: platform
// callbacks pull samples through it. It is written before the platform
// starts its audio thread (thread creation orders the write) and only
// cleared on a failed start, before any audio thread exists — so the audio
// thread reads it without locking. Like SetupWindow, StartAudio is a
// startup-time call, not something to race from multiple goroutines.
var audioFill AudioFillFn

// StartAudio opens the default output device and begins pulling mono float32
// samples from fill on a dedicated audio thread. Call it once, at startup;
// there is no StopAudio — audio lives for the process, the way Run owns the
// window. A second call is an error (two consumers would each steal every
// other buffer from the first). On error nothing is started and a later
// retry is allowed.
//
// Buffering targets interactive use: ~17ms on darwin, ~30ms on linux,
// ~46ms on windows (see the per-platform audio_*.go for the choices).
//
// The darwin and windows backends self-heal: if the device path silently
// dies (waking from a long sleep can restart the audio server and orphan
// the stream), a watchdog rebuilds it within a few seconds. On linux, ALSA
// suspend/resume recovery is handled in the feeder loop via snd_pcm_recover.
func StartAudio(sampleRate int, fill AudioFillFn) error {
	return StartAudioChannels(sampleRate, 1, fill)
}

// audioStartCh is set by platform files that open multi-channel streams
// natively (Linux ALSA, Windows waveOut, iOS AudioQueue, Android AAudio).
// Platforms that leave it nil use audioStart (mono), and StartAudioChannels
// downmixes stereo to mono for them.
var audioStartCh func(sampleRate, channels int) error

// audioLatencyNs holds the last measured output buffer delay in nanoseconds
// reported by the audio backend (0 when unavailable).
var audioLatencyNs atomic.Int64

// AudioLatency returns the current estimated output buffer delay reported by
// the audio device, or 0 if the platform backend does not measure it.
func AudioLatency() time.Duration {
	ns := audioLatencyNs.Load()
	if ns <= 0 {
		return 0
	}
	return time.Duration(ns)
}

// StartAudioChannels opens the default output device for 1 (mono) or 2
// (interleaved stereo L,R) float32 channels. Platforms without native stereo
// output fall back to downmixing stereo frames into the mono device.
func StartAudioChannels(sampleRate, channels int, fill AudioFillFn) error {
	if fill == nil {
		return errors.New("StartAudio: nil fill function")
	}
	if channels != 1 && channels != 2 {
		return fmt.Errorf("StartAudio: unsupported channel count %d", channels)
	}
	if audioFill != nil {
		return errors.New("StartAudio: audio already started")
	}
	if audioStartCh != nil {
		audioFill = fill
		if err := audioStartCh(sampleRate, channels); err != nil {
			audioFill = nil
			return err
		}
		return nil
	}
	if channels == 2 {
		var scratch []float32
		audioFill = func(mono []float32) {
			need := len(mono) * 2
			if cap(scratch) < need {
				scratch = make([]float32, need)
			}
			st := scratch[:need]
			fill(st)
			for i := range mono {
				mono[i] = 0.5 * (st[i*2] + st[i*2+1])
			}
		}
	} else {
		audioFill = fill
	}
	if err := audioStart(sampleRate); err != nil {
		audioFill = nil
		return err
	}
	return nil
}

// audioLastFill is the wall-clock time (unix nanos) of the most recent pull
// through audioFill. Backends stamp it via audioNoteFill on every buffer
// they fill. Audio pulls continuously (~6-12ms) even when the app is silent
// — silence is rendered, never skipped — so a stall of a few seconds means
// the device path is dead, not idle.
var audioLastFill atomic.Int64

func audioNoteFill() {
	audioLastFill.Store(time.Now().UnixNano())
}

// errAudioUnavailable reports that no usable output path currently exists
// (for example while the host is asleep, in macOS DarkWake, or has no
// connected output endpoint). Backends return or wrap it from their restart
// hook so the watchdog retries quietly until an output path returns.
var errAudioUnavailable = errors.New("audio output unavailable")

// audioWakeCh nudges audioWatchdog to attempt revival immediately when a
// backend receives an OS wake notification.
var audioWakeCh = make(chan struct{}, 1)

func signalAudioWake() {
	select {
	case audioWakeCh <- struct{}{}:
	default:
	}
}

type audioWatchdogConfig struct {
	checkEvery       time.Duration
	deadAfter        time.Duration
	maxBackoff       time.Duration
	logAfterFailures int
	restart          func() error
	wake             <-chan struct{}
	stop             <-chan struct{}
	logOut           io.Writer
}

// audioWatchdog revives audio when the platform stream silently dies. When
// nothing has pulled samples for deadAfter, restart rebuilds the stream from
// scratch. Expected unavailability (sleep, DarkWake, no output device) retries
// quietly; persistent unexpected errors are logged once per distinct message
// per stall episode with bounded backoff. Started by backends that need it
// after a successful audioStart.
func audioWatchdog(restart func() error) {
	runAudioWatchdog(audioWatchdogConfig{
		checkEvery:       1 * time.Second,
		deadAfter:        2500 * time.Millisecond,
		maxBackoff:       15 * time.Second,
		logAfterFailures: 2,
		restart:          restart,
		wake:             audioWakeCh,
		logOut:           os.Stderr,
	})
}

func runAudioWatchdog(cfg audioWatchdogConfig) {
	ticker := time.NewTicker(cfg.checkEvery)
	defer ticker.Stop()

	logThreshold := max(1, cfg.logAfterFailures)
	var (
		lastAttempt   time.Time
		retryDelay    = cfg.deadAfter
		errStreak     int
		lastLoggedErr string
	)

	for {
		woke := false
		select {
		case <-cfg.stop:
			return
		case <-cfg.wake:
			woke = true
		case <-ticker.C:
		}

		now := time.Now()
		lastFillNs := audioLastFill.Load()
		if !lastAttempt.IsZero() && lastFillNs > lastAttempt.UnixNano() {
			lastAttempt = time.Time{}
			retryDelay = cfg.deadAfter
			errStreak = 0
			lastLoggedErr = ""
		}

		stalled := lastFillNs <= 0 || now.Sub(time.Unix(0, lastFillNs)) >= cfg.deadAfter
		if !stalled {
			lastAttempt = time.Time{}
			retryDelay = cfg.deadAfter
			errStreak = 0
			lastLoggedErr = ""
			continue
		}

		if !woke && !lastAttempt.IsZero() && now.Sub(lastAttempt) < retryDelay {
			continue
		}

		err := cfg.restart()
		lastAttempt = time.Now()
		if err == nil {
			retryDelay = cfg.deadAfter
			errStreak = 0
			continue
		}
		if errors.Is(err, errAudioUnavailable) {
			retryDelay = cfg.checkEvery
			errStreak = 0
			continue
		}

		shift := min(errStreak, 4)
		retryDelay = min(cfg.deadAfter<<shift, cfg.maxBackoff)
		errStreak++
		if cfg.logOut != nil && errStreak >= logThreshold {
			if msg := err.Error(); msg != lastLoggedErr {
				fmt.Fprintf(cfg.logOut, "audio: restart after stall failed: %s\n", msg)
				lastLoggedErr = msg
			}
		}
	}
}
