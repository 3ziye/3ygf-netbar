//go:build windows

// Package winsvc wraps y-client-netbar-user-guardian's Windows service capabilities:
//   - install/uninstall/start/stop through SCM, with auto-restart on failure;
//   - run inside the service (svc.Handler wrapper; non-zero exit triggers SCM restart);
//   - launch GUI programs from the service (session 0) into the logged-in user's desktop session.
package winsvc

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// ServiceName is the name registered with the system.
const ServiceName = "NetBarGuardian"

// Install registers the exe as an auto-start system service (with -service run as its start args)
// and sets failure recovery to restart after 5s / 5s / 30s, resetting the failure count after 24 hours.
// Requires administrator privileges.
func Install(exePath string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务管理器失败（需要管理员权限运行）: %w", err)
	}
	defer m.Disconnect()
	if s, err := m.OpenService(ServiceName); err == nil {
		s.Close()
		return fmt.Errorf("服务 %s 已存在，请先执行 -service uninstall", ServiceName)
	}
	s, err := m.CreateService(ServiceName, exePath, mgr.Config{
		StartType:   mgr.StartAutomatic,
		DisplayName: "NetBar 守护服务",
		Description: "网吧顾客机守护服务（本地 API/计费/锁机/事件队列）。被结束后由系统自动重启，并守护ui与patcher。",
	}, "-service", "run")
	if err != nil {
		return fmt.Errorf("创建服务失败: %w", err)
	}
	defer s.Close()
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400); err != nil {
		return fmt.Errorf("设置失败自动重启策略失败: %w", err)
	}
	return nil
}

// Remove stops and deletes the service. Requires administrator privileges.
func Remove() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务管理器失败（需要管理员权限运行）: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		return fmt.Errorf("服务 %s 不存在: %w", ServiceName, err)
	}
	defer s.Close()
	// If running, stop it first (failure doesn't block deletion).
	if st, err := s.Query(); err == nil && st.State != svc.Stopped {
		_, _ = s.Control(svc.Stop)
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if st, err = s.Query(); err == nil && st.State == svc.Stopped {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
	}
	if err := s.Delete(); err != nil {
		return fmt.Errorf("删除服务失败: %w", err)
	}
	return nil
}

// Start starts the service. Requires administrator privileges (or service authorization).
func Start() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务管理器失败（需要管理员权限运行）: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		return fmt.Errorf("服务 %s 不存在，请先执行 -service install: %w", ServiceName, err)
	}
	defer s.Close()
	return s.Start()
}

// Stop stops the service (waits up to 15 seconds). Requires administrator privileges.
func Stop() error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接服务管理器失败（需要管理员权限运行）: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if err != nil {
		return fmt.Errorf("服务 %s 不存在: %w", ServiceName, err)
	}
	defer s.Close()
	st, err := s.Control(svc.Stop)
	if err != nil {
		return fmt.Errorf("发送停止指令失败: %w", err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for st.State != svc.Stopped && time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if st, err = s.Query(); err != nil {
			return err
		}
	}
	if st.State != svc.Stopped {
		return fmt.Errorf("停止超时，服务仍在运行")
	}
	return nil
}

// Run is invoked by the service manager (y-client-netbar-user-guardian -service run).
// fn runs in the service loop; if it returns an error the service exits with a non-zero code,
// triggering SCM's failure recovery (the core mechanism that makes the daemon "unkillable").
func Run(fn func(ctx context.Context) error) error {
	inService, err := svc.IsWindowsService()
	if err != nil {
		return fmt.Errorf("判断服务运行环境失败: %w", err)
	}
	if !inService {
		return fmt.Errorf("-service run 只能由系统服务管理器调用（安装：y-client-netbar-user-guardian.exe -service install）")
	}
	return svc.Run(ServiceName, &runner{fn: fn})
}

type runner struct {
	fn func(ctx context.Context) error
}

// Execute implements svc.Handler: it starts fn, responds to Stop/Shutdown,
// and returns a non-zero exit code if fn exits abnormally so SCM restarts the service.
func (r *runner) Execute(args []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	status <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.fn(ctx) }()
	status <- svc.Status{State: svc.Running, Accepts: accepted}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				cancel()
				status <- svc.Status{State: svc.StopPending}
				select {
				case <-done:
				case <-time.After(15 * time.Second):
				}
				return false, 0
			}
		case err := <-done:
			if err != nil {
				return false, 1 // non-zero exit code -> SCM restarts per its recovery policy
			}
			return false, 0
		}
	}
}
