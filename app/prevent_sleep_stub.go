//go:build !darwin && !windows

package app

import "fmt"

type stubKeepAwake struct{}

func newKeepAwakeImpl() keepAwakeImpl {
	return &stubKeepAwake{}
}

func (s *stubKeepAwake) start() error {
	return fmt.Errorf("当前系统暂不支持防止睡眠")
}

func (s *stubKeepAwake) stop() error {
	return nil
}
