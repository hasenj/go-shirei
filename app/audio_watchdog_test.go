//go:build darwin || windows

package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAudioWatchdogSleepUnavailableAndWakeRecovery(t *testing.T) {
	savedLastFill := audioLastFill.Load()
	t.Cleanup(func() { audioLastFill.Store(savedLastFill) })

	var (
		restarts            atomic.Int64
		unavailableAttempts atomic.Int64
		available           atomic.Bool
		filling             atomic.Bool
		logBuf              bytes.Buffer
	)

	wake := make(chan struct{}, 1)
	stop := make(chan struct{})
	done := make(chan struct{})

	// Simulate the audio thread stamping audioNoteFill whenever filling is true.
	feederStop := make(chan struct{})
	feederDone := make(chan struct{})
	filling.Store(true)
	audioNoteFill()
	go func() {
		defer close(feederDone)
		tk := time.NewTicker(8 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-feederStop:
				return
			case <-tk.C:
				if filling.Load() {
					audioNoteFill()
				}
			}
		}
	}()
	defer func() {
		close(feederStop)
		<-feederDone
	}()

	go func() {
		defer close(done)
		runAudioWatchdog(audioWatchdogConfig{
			checkEvery:       15 * time.Millisecond,
			deadAfter:        40 * time.Millisecond,
			maxBackoff:       120 * time.Millisecond,
			logAfterFailures: 2,
			restart: func() error {
				restarts.Add(1)
				if !available.Load() {
					unavailableAttempts.Add(1)
					return fmt.Errorf("%w: AudioQueue error -66681", errAudioUnavailable)
				}
				filling.Store(true)
				audioNoteFill()
				return nil
			},
			wake:   wake,
			stop:   stop,
			logOut: &logBuf,
		})
	}()

	// Phase 1: stream is healthy — watchdog must not restart.
	time.Sleep(70 * time.Millisecond)
	if got := restarts.Load(); got != 0 {
		close(stop)
		<-done
		t.Fatalf("healthy stream triggered %d restarts, want 0", got)
	}

	// Phase 2: enter sleep / DarkWake — pulls stop and output is unavailable.
	filling.Store(false)
	audioLastFill.Store(0)

	deadline := time.Now().Add(1 * time.Second)
	for unavailableAttempts.Load() < 4 {
		if time.Now().After(deadline) {
			close(stop)
			<-done
			t.Fatalf("expected repeated quiet unavailable retries, got %d", unavailableAttempts.Load())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Phase 3: system wakes — output becomes available and wake signal fires.
	available.Store(true)
	wake <- struct{}{}

	deadline = time.Now().Add(500 * time.Millisecond)
	for !filling.Load() {
		if time.Now().After(deadline) {
			close(stop)
			<-done
			t.Fatal("watchdog did not revive stream after wake signal")
		}
		time.Sleep(5 * time.Millisecond)
	}

	close(stop)
	<-done

	if got := logBuf.String(); got != "" {
		t.Fatalf("expected zero stderr output across sleep/DarkWake unavailability, got:\n%s", got)
	}
}

func TestAudioWatchdogErrorDeduplicationAndEpisodeReset(t *testing.T) {
	savedLastFill := audioLastFill.Load()
	t.Cleanup(func() { audioLastFill.Store(savedLastFill) })

	var (
		mode     atomic.Int32
		attempts atomic.Int32
		logBuf   bytes.Buffer
	)

	const (
		modeHealthy           = 0
		modeOneShotRace       = 1
		modeFail66675         = 2
		modeFail66682         = 3
		modeRecover           = 4
		modeSecondEpisodeFail = 5
	)

	wake := make(chan struct{}, 1)
	stop := make(chan struct{})
	done := make(chan struct{})

	audioNoteFill()
	go func() {
		defer close(done)
		runAudioWatchdog(audioWatchdogConfig{
			checkEvery:       15 * time.Millisecond,
			deadAfter:        35 * time.Millisecond,
			maxBackoff:       80 * time.Millisecond,
			logAfterFailures: 2,
			restart: func() error {
				n := attempts.Add(1)
				switch mode.Load() {
				case modeOneShotRace:
					if n == 1 {
						return errors.New("AudioQueue error -66681")
					}
					mode.Store(modeHealthy)
					audioNoteFill()
					return nil
				case modeFail66675, modeSecondEpisodeFail:
					return errors.New("AudioQueue error -66675")
				case modeFail66682:
					return errors.New("AudioQueue error -66682")
				case modeRecover:
					mode.Store(modeHealthy)
					audioNoteFill()
					return nil
				default:
					audioNoteFill()
					return nil
				}
			},
			wake:   wake,
			stop:   stop,
			logOut: &logBuf,
		})
	}()

	waitForAttempt := func(target int32, label string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for attempts.Load() < target {
			if time.Now().After(deadline) {
				close(stop)
				<-done
				t.Fatalf("%s: timed out at %d attempts (want >= %d)", label, attempts.Load(), target)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	// Episode 1: single mid-wake transient failure followed immediately by success
	// must be absorbed silently without logging.
	mode.Store(modeOneShotRace)
	audioLastFill.Store(0)
	wake <- struct{}{}
	waitForAttempt(2, "one-shot race recovery")
	audioNoteFill()
	time.Sleep(25 * time.Millisecond)

	// Episode 2: 4 consecutive identical unexpected failures (-66675) log once,
	// then switching to a distinct error (-66682) logs the new error once.
	base := attempts.Load()
	mode.Store(modeFail66675)
	audioLastFill.Store(0)
	wake <- struct{}{}
	waitForAttempt(base+4, "persistent -66675 failures")

	base = attempts.Load()
	mode.Store(modeFail66682)
	wake <- struct{}{}
	waitForAttempt(base+2, "distinct -66682 failures")

	// Recover stream and let real fills flow so the stall episode resets.
	base = attempts.Load()
	mode.Store(modeRecover)
	wake <- struct{}{}
	waitForAttempt(base+1, "episode 2 recovery")
	audioNoteFill()
	time.Sleep(25 * time.Millisecond)

	// Episode 3: a fresh stall after real fills resumed logs -66675 once again.
	base = attempts.Load()
	mode.Store(modeSecondEpisodeFail)
	audioLastFill.Store(0)
	wake <- struct{}{}
	waitForAttempt(base+3, "episode 3 persistent -66675")

	close(stop)
	<-done

	gotLines := strings.Split(strings.TrimSpace(logBuf.String()), "\n")
	wantLines := []string{
		"audio: restart after stall failed: AudioQueue error -66675",
		"audio: restart after stall failed: AudioQueue error -66682",
		"audio: restart after stall failed: AudioQueue error -66675",
	}
	if len(gotLines) != len(wantLines) {
		t.Fatalf("logged %d lines, want %d:\ngot:\n%s", len(gotLines), len(wantLines), logBuf.String())
	}
	for i := range wantLines {
		if gotLines[i] != wantLines[i] {
			t.Fatalf("log line %d = %q, want %q\nfull log:\n%s", i, gotLines[i], wantLines[i], logBuf.String())
		}
	}
}

// TestAudioWatchdogRevival opens the real output device, pauses the stream
// to simulate it dying (the post-sleep symptom: pulls silently stop), and
// asserts the watchdog rebuilds it and pulls resume. Gated behind an env
// var because it touches audio hardware (it only ever renders silence):
//
//	SHIREI_AUDIO_DEVICE_TESTS=1 go test ./app -run AudioWatchdog -v
//
// On windows, run it under wine with a cross-compiled test binary:
//
//	GOOS=windows GOARCH=amd64 go test -c -o /tmp/apptest.exe ./app
//	SHIREI_AUDIO_DEVICE_TESTS=1 wine /tmp/apptest.exe -test.run AudioWatchdog -test.v
func TestAudioWatchdogRevival(t *testing.T) {
	if os.Getenv("SHIREI_AUDIO_DEVICE_TESTS") == "" {
		t.Skip("set SHIREI_AUDIO_DEVICE_TESTS=1 to run (opens the audio device)")
	}

	var fills atomic.Int64
	err := StartAudio(44100, func(out []float32) {
		fills.Add(1)
		clear(out) // silence
	})
	if errors.Is(err, errAudioUnavailable) {
		t.Skipf("StartAudio: %v (host audio output currently offline / DarkWake)", err)
	}
	if err != nil {
		t.Fatalf("StartAudio: %v", err)
	}

	waitFills := func(label string) {
		start := fills.Load()
		deadline := time.Now().Add(3 * time.Second)
		for fills.Load() < start+10 {
			if time.Now().After(deadline) {
				t.Fatalf("%s: callbacks not flowing (%d new fills)", label, fills.Load()-start)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	waitFills("initial start")

	if err := audioPause(); err != nil {
		t.Fatalf("pause: %v", err)
	}
	// confirm the queue is actually dead before trusting the revival
	time.Sleep(500 * time.Millisecond)
	base := fills.Load()
	time.Sleep(500 * time.Millisecond)
	if got := fills.Load() - base; got != 0 {
		t.Fatalf("queue still filling after pause (%d fills) — test setup is wrong", got)
	}

	// the watchdog checks every 1s and declares death after 2.5s; allow
	// two full cycles of slack
	deadline := time.Now().Add(8 * time.Second)
	for fills.Load() == base {
		if time.Now().After(deadline) {
			t.Fatal("watchdog did not revive the paused queue within 8s")
		}
		time.Sleep(100 * time.Millisecond)
	}
	waitFills("after revival")
	t.Logf("queue revived; callbacks flowing again (%d total fills)", fills.Load())
}
