package main

import "fmt"

// buildServiceArgs 构造传给 CreateService 的参数列表：
// winsvc.exe run <服务名> <程序路径> [程序参数...]
// SCM 会对每个含空格的参数自动加引号，因此这里保持原始路径即可。
func buildServiceArgs(name, exe string, args []string) []string {
	out := []string{"run", name, exe}
	return append(out, args...)
}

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

func stateName(state uint32) string {
	switch state {
	case 1:
		return "stopped"
	case 2:
		return "start_pending"
	case 3:
		return "stop_pending"
	case 4:
		return "running"
	case 5:
		return "continue_pending"
	case 6:
		return "pause_pending"
	case 7:
		return "paused"
	default:
		return fmt.Sprintf("unknown(%d)", state)
	}
}
