//go:build windows

// winsvc 是通用 Windows 服务宿主：把任意Go程序（portal-ui / cashier / resource-layer3d 等）
// 注册为系统服务，带自动重启。c-guardian 自带 winsvc，无需本工具。
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func usage() string {
	return "用法：\n" +
		"  winsvc install <服务名> <程序路径> [程序参数...]\n" +
		"  winsvc uninstall <服务名>\n" +
		"  winsvc start|stop|status <服务名>\n" +
		"  winsvc run <服务名> <程序路径> [程序参数...]   (由 SCM 调用)\n"
}

func errf(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}

func main() {
	if len(os.Args) < 3 {
		fmt.Print(usage())
		os.Exit(2)
	}
	action, name := os.Args[1], os.Args[2]
	var err error
	switch action {
	case "install":
		if len(os.Args) < 4 {
			err = errf("install 需要程序路径")
		} else {
			var host string
			host, err = os.Executable()
			if err == nil {
				err = install(name, host, os.Args[3], os.Args[4:])
			}
		}
	case "uninstall":
		err = uninstall(name)
	case "start":
		err = control(name, func(s *mgr.Service) error { return s.Start() })
	case "stop":
		err = control(name, func(s *mgr.Service) error {
			_, e := s.Control(svc.Stop)
			return e
		})
	case "status":
		err = control(name, func(s *mgr.Service) error {
			st, e := s.Query()
			if e == nil {
				fmt.Printf("%s: %s\n", name, stateName(uint32(st.State)))
			}
			return e
		})
	case "run":
		if len(os.Args) < 4 {
			err = errf("run 需要程序路径")
		} else {
			err = svc.Run(name, &runner{name: name, exe: os.Args[3], args: os.Args[4:]})
		}
	default:
		fmt.Print(usage())
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func install(name, host, exe string, args []string) error {
	abs, err := filepath.Abs(exe)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); err != nil {
		return errf("程序不存在: %s: %w", abs, err)
	}
	m, err := mgr.Connect()
	if err != nil {
		return errf("连接服务管理器失败（需管理员权限）: %w", err)
	}
	defer m.Disconnect()
	if s, err := m.OpenService(name); err == nil {
		s.Close()
		return errf("服务 %s 已存在", name)
	}
	s, err := m.CreateService(name, host, mgr.Config{
		StartType:   mgr.StartAutomatic,
		DisplayName: "NetBar " + name,
		Description: "三叶芽 Windows 服务宿主：" + abs,
	}, buildServiceArgs(name, abs, args)...)
	if err != nil {
		return err
	}
	defer s.Close()
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400); err != nil {
		return errf("设置失败重启策略失败: %w", err)
	}
	fmt.Printf("服务已安装: %s -> %s\n", name, abs)
	return nil
}

func uninstall(name string) error {
	return control(name, func(s *mgr.Service) error {
		if st, err := s.Query(); err == nil && st.State != svc.Stopped {
			_, _ = s.Control(svc.Stop)
			deadline := time.Now().Add(15 * time.Second)
			for time.Now().Before(deadline) {
				st, err = s.Query()
				if err == nil && st.State == svc.Stopped {
					break
				}
				time.Sleep(300 * time.Millisecond)
			}
		}
		if err := s.Delete(); err != nil {
			return err
		}
		fmt.Printf("服务已卸载: %s\n", name)
		return nil
	})
}

func control(name string, fn func(*mgr.Service) error) error {
	m, err := mgr.Connect()
	if err != nil {
		return errf("连接服务管理器失败（需管理员权限）: %w", err)
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return errf("打开服务 %s 失败: %w", name, err)
	}
	defer s.Close()
	return fn(s)
}

type runner struct {
	name string
	exe  string
	args []string
}

func (r *runner) Execute(args []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	status <- svc.Status{State: svc.StartPending}
	cmd := exec.Command(r.exe, r.args...)
	cmd.Dir = filepath.Dir(r.exe)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "启动子进程失败:", err)
		return false, 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	status <- svc.Status{State: svc.Running, Accepts: accepted}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				// 终止整个进程树，避免子进程残留占用端口
				_ = exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(cmd.Process.Pid)).Run()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
				return false, 0
			}
		case err := <-done:
			if err != nil {
				return false, 1 // 触发 SCM 自动重启
			}
			return false, 0
		}
	}
}
