//go:build windows

package winsvc

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

// LaunchInUserSession starts a GUI program in the desktop session of the currently logged-in user.
//
// Windows services run in session 0, so windows from a plain CreateProcess are invisible to the user;
// you must get the active console session's user token and call CreateProcessAsUser.
// WTSQueryUserToken requires SYSTEM privileges (available inside a service); in the foreground with
// normal privileges it fails, and the caller (watchdog) should fall back to a regular exec.Command.
func LaunchInUserSession(exe string, args []string, workDir string) error {
	sessionID := windows.WTSGetActiveConsoleSessionId()
	if sessionID == 0xFFFFFFFF {
		return fmt.Errorf("当前没有登录用户（无活动控制台会话），等用户登录后再拉起")
	}
	var token windows.Token
	if err := windows.WTSQueryUserToken(sessionID, &token); err != nil {
		return fmt.Errorf("获取用户会话 token 失败（需要 SYSTEM 权限）: %w", err)
	}
	defer token.Close()

	cmdline := `"` + exe + `"`
	for _, a := range args {
		if a != "" {
			cmdline += ` ` + a
		}
	}
	cmdPtr, err := windows.UTF16PtrFromString(cmdline)
	if err != nil {
		return fmt.Errorf("命令行编码失败: %w", err)
	}
	dirPtr, err := windows.UTF16PtrFromString(workDir)
	if err != nil {
		return fmt.Errorf("工作目录编码失败: %w", err)
	}
	si := &windows.StartupInfo{
		Desktop: windows.StringToUTF16Ptr(`winsta0\default`),
	}
	var pi windows.ProcessInformation
	// CREATE_UNICODE_ENVIRONMENT: pass nil env to inherit the service environment.
	if err := windows.CreateProcessAsUser(token,
		nil, cmdPtr, nil, nil, false,
		windows.CREATE_UNICODE_ENVIRONMENT,
		nil, dirPtr, si, &pi); err != nil {
		return fmt.Errorf("CreateProcessAsUser 失败: %w", err)
	}
	_ = windows.CloseHandle(pi.Process)
	_ = windows.CloseHandle(pi.Thread)
	return nil
}

// quoteArg is reserved for future GUI targets that need arguments (LaunchInUserSession currently inlines them).
func quoteArg(s string) string {
	if strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}
