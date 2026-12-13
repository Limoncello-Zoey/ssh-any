package host

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/unix"
	"sshany/internal/command"
)

func supportsTerminal() bool { return true }

func startTerminal(cmd *exec.Cmd, req terminalRequest) (*shellChild, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			_ = master.Close()
		}
	}()
	fd := int(master.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return nil, err
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		return nil, err
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	defer slave.Close()
	slaveFD := int(slave.Fd())
	modes, err := unix.IoctlGetTermios(slaveFD, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	parseTerminalModes(req.Modes, func(op byte, v uint32) { applyTerminalMode(modes, op, v) })
	if err := unix.IoctlSetTermios(slaveFD, unix.TCSETS, modes); err != nil {
		return nil, err
	}
	resize := func(s terminalSize) error {
		raw, err := master.SyscallConn()
		if err != nil {
			return err
		}
		var ioctlErr error
		err = raw.Control(func(fd uintptr) {
			ioctlErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{
				Row: uint16(s.Rows), Col: uint16(s.Columns), Xpixel: uint16(s.Width), Ypixel: uint16(s.Height),
			})
		})
		if err != nil {
			return err
		}
		return ioctlErr
	}
	if err := resize(req.size()); err != nil {
		return nil, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	cmd.Env = append(cmd.Environ(), "TERM="+req.Name)
	proc, err := command.StartManaged(cmd)
	if err != nil {
		return nil, err
	}
	ready = true
	return &shellChild{collect: collectCmd(cmd), proc: proc, stdin: master, stdout: master, resize: resize, eof: func() {
		if modes.Lflag&unix.ICANON != 0 && modes.Cc[unix.VEOF] != 0 {
			_, _ = master.Write([]byte{modes.Cc[unix.VEOF]})
		}
	}}, nil
}

var ccMode = map[byte]uint8{
	1: unix.VINTR, 2: unix.VQUIT, 3: unix.VERASE, 4: unix.VKILL,
	5: unix.VEOF, 6: unix.VEOL, 7: unix.VEOL2, 8: unix.VSTART,
	9: unix.VSTOP, 10: unix.VSUSP, 12: unix.VREPRINT,
	13: unix.VWERASE, 14: unix.VLNEXT, 18: unix.VDISCARD,
}

var inputMode = map[byte]uint32{
	30: unix.IGNPAR, 31: unix.PARMRK, 32: unix.INPCK, 33: unix.ISTRIP,
	34: unix.INLCR, 35: unix.IGNCR, 36: unix.ICRNL,
	38: unix.IXON, 39: unix.IXANY, 40: unix.IXOFF, 41: unix.IMAXBEL, 42: unix.IUTF8,
}

var localMode = map[byte]uint32{
	50: unix.ISIG, 51: unix.ICANON, 53: unix.ECHO, 54: unix.ECHOE,
	55: unix.ECHOK, 56: unix.ECHONL, 57: unix.NOFLSH,
	58: unix.TOSTOP, 59: unix.IEXTEN, 60: unix.ECHOCTL, 61: unix.ECHOKE,
}

var outputMode = map[byte]uint32{
	70: unix.OPOST, 72: unix.ONLCR, 73: unix.OCRNL, 74: unix.ONOCR, 75: unix.ONLRET,
}

func applyTerminalMode(m *unix.Termios, op byte, v uint32) {
	if cc, ok := ccMode[op]; ok && v <= 255 {
		if v == 255 { // SSH's disabled control character; Linux uses NUL.
			v = 0
		}
		m.Cc[cc] = byte(v)
	}
	setBit := func(mask *uint32, flag uint32) {
		if v == 0 {
			*mask &^= flag
		} else {
			*mask |= flag
		}
	}
	setBit(&m.Iflag, inputMode[op])
	setBit(&m.Lflag, localMode[op])
	setBit(&m.Oflag, outputMode[op])
}
