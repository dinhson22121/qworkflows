package infrastructure

import "syscall"

func awaitLeaderExit(pid int) error {
	kq, err := syscall.Kqueue()
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(kq) }()
	register := syscall.Kevent_t{
		Ident:  uint64(pid),
		Filter: syscall.EVFILT_PROC,
		Flags:  syscall.EV_ADD | syscall.EV_ONESHOT,
		Fflags: syscall.NOTE_EXIT,
	}
	if _, err := syscall.Kevent(kq, []syscall.Kevent_t{register}, nil, nil); err != nil {
		return registrationError(pid, err)
	}
	return waitForExitEvent(kq)
}

func registrationError(pid int, err error) error {
	if err == syscall.ESRCH && syscall.Kill(pid, 0) == nil {
		return nil
	}
	return err
}

func waitForExitEvent(kq int) error {
	var event [1]syscall.Kevent_t
	for {
		n, err := syscall.Kevent(kq, nil, event[:], nil)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
	}
}
