//go:build darwin

package app

import (
	"os"
	"os/exec"
	"strconv"
	"sync"
)

type darwinKeepAwake struct {
	mu  sync.Mutex
	cmd *exec.Cmd
}

func newKeepAwakeImpl() keepAwakeImpl {
	return &darwinKeepAwake{}
}

func (d *darwinKeepAwake) start() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cmd != nil && d.cmd.Process != nil {
		return nil
	}
	// -i 禁止因空闲睡眠；-s 在接电源时禁止系统睡眠；-w 跟随本进程退出自动解除
	cmd := exec.Command("caffeinate", "-i", "-s", "-w", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return err
	}
	d.cmd = cmd
	go func() {
		_ = cmd.Wait()
		d.mu.Lock()
		if d.cmd == cmd {
			d.cmd = nil
		}
		d.mu.Unlock()
	}()
	return nil
}

func (d *darwinKeepAwake) stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cmd != nil && d.cmd.Process != nil {
		_ = d.cmd.Process.Kill()
		d.cmd = nil
	}
	return nil
}
