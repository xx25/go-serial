//go:build linux && !android

package serial

import (
	"testing"

	"golang.org/x/sys/unix"
)

// Open needs three descriptors: the port and the two ends of the pipe
// that lets Close wake a blocked Read or Write. When the process has
// room for the first and not for the pipe, Open has to fail and give
// back the one it took. It used to run the whole of Close instead, with
// the pipe ends still unset at 0: a byte written to descriptor 0 and
// descriptor 0 closed, which in a daemon is whatever was opened first.
func TestOpenWithoutRoomForThePipeLeavesOtherDescriptorsAlone(t *testing.T) {
	slave, master := openPTYSlave(t)
	defer unix.Close(master)

	var zero unix.Stat_t
	if err := unix.Fstat(0, &zero); err != nil {
		t.Skipf("descriptor 0 is not open in this process: %v", err)
	}

	// The lowest free descriptor is the one Open will get. Cap the
	// table just above it, so there is none for the pipe.
	probe, err := unix.Open("/dev/null", unix.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = unix.Close(probe)
	var old unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &old); err != nil {
		t.Fatal(err)
	}
	capped := old
	capped.Cur = uint64(probe + 1)
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &capped); err != nil {
		t.Fatal(err)
	}
	p, err := Open(slave)
	if rerr := unix.Setrlimit(unix.RLIMIT_NOFILE, &old); rerr != nil {
		t.Fatal(rerr)
	}
	if err == nil {
		_ = p.Close()
		t.Fatal("Open succeeded with no descriptor left for its pipe")
	}

	if err := unix.Fstat(0, &zero); err != nil {
		t.Errorf("descriptor 0 was closed by the failed Open: %v", err)
	}
	// The port's own descriptor went back: the next open gets it again.
	again, err := unix.Open("/dev/null", unix.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(again)
	if again != probe {
		t.Errorf("descriptor %d was not released (next free is %d)", probe, again)
	}
}
