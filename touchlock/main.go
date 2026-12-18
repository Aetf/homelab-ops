// Command touchlock holds the touchscreen input device exclusively, so that
// Android receives no finger input while injected input (adb shell input),
// which does not pass through the device, keeps working.
//
// SIGUSR1 opens the touchscreen for the -open duration, counted again from
// each signal; SIGUSR2 closes it at once. The kernel drops the hold when the
// process exits, for whatever reason, so a failure leaves the phone usable.
//
// The state file holds one line: "locked", or "open until <RFC 3339 time>".
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

const (
	eviocgrab     = 0x40044590 // _IOW('E', 0x90, int)
	nameLen       = 256
	eviocgname    = 0x80000000 | nameLen<<16 | 0x4506 // EVIOCGNAME(nameLen)
	clockBoottime = 7
	// How late the touchscreen may close after the phone wakes from suspend.
	checkEvery = 5 * time.Second
)

func ioctl(f *os.File, req, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), req, arg); errno != 0 {
		return errno
	}
	return nil
}

// uptime includes time spent in suspend, which Go's own timers leave out.
func uptime() time.Duration {
	var ts syscall.Timespec
	if _, _, errno := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockBoottime, uintptr(unsafe.Pointer(&ts)), 0); errno != 0 {
		log.Fatalf("clock_gettime: %v", errno)
	}
	return time.Duration(ts.Nano())
}

func find(name string) (*os.File, error) {
	paths, err := filepath.Glob("/dev/input/event*")
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		var buf [nameLen]byte
		if err := ioctl(f, eviocgname, uintptr(unsafe.Pointer(&buf[0]))); err != nil {
			return nil, fmt.Errorf("%s: read name: %w", p, err)
		}
		if got, _, _ := bytes.Cut(buf[:], []byte{0}); string(got) == name {
			return f, nil
		}
		f.Close()
	}
	return nil, errors.New("no input device named " + name)
}

func main() {
	name := flag.String("device", "synaptics,s3320", "name of the input device to hold")
	open := flag.Duration("open", 30*time.Minute, "how long SIGUSR1 opens the touchscreen for")
	state := flag.String("state", "", "file to write the current state to")
	flag.Parse()

	report := func(s string) {
		log.Print(s)
		if *state == "" {
			return
		}
		tmp := *state + ".tmp"
		if err := os.WriteFile(tmp, []byte(s+"\n"), 0o600); err != nil {
			log.Fatal(err)
		}
		if err := os.Rename(tmp, *state); err != nil {
			log.Fatal(err)
		}
	}

	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGUSR1, syscall.SIGUSR2)

	dev, err := find(*name)
	if err != nil {
		log.Fatal(err)
	}
	held := false
	set := func(hold bool) {
		if hold == held {
			return
		}
		var arg uintptr
		if hold {
			arg = 1
		}
		if err := ioctl(dev, eviocgrab, arg); err != nil {
			log.Fatalf("%s: grab %v: %v", dev.Name(), hold, err)
		}
		held = hold
	}

	set(true)
	report("locked")
	var closeAt time.Duration
	tick := time.NewTicker(checkEvery)
	tick.Stop()
	for {
		select {
		case s := <-sig:
			if s == syscall.SIGUSR1 {
				closeAt = uptime() + *open
				set(false)
				tick.Reset(checkEvery)
				report("open until " + time.Now().Add(*open).Format(time.RFC3339))
				continue
			}
		case <-tick.C:
			if uptime() < closeAt {
				continue
			}
		}
		tick.Stop()
		set(true)
		report("locked")
	}
}
