# 实战：用 QEMU 离线完成 Windows 10 OOBE，制作“开机直进桌面”的无盘母盘

> 背景：用 [`scripts/build-windows-image.ps1`](../scripts/build-windows-image.ps1) 构建或直接复制的 `win10-x64.img`（DISM 应用 `install.wim` + `bcdboot`，未带 `-Unattend`）首次启动会进入 OOBE（区域 / 键盘 / 账户 / 隐私 / 重启），在无盘环境里如果每次启动都是新会话（差分盘丢弃），就会表现为「配置完要重启 → 重启又回到配置」的死循环；即使持久化，也需要人工点完所有 OOBE 才能看到桌面。
>
> 本文记录一次已实测成功的做法：在**第一次启动之前**把 `unattend.xml` 离线写入母盘的 `Windows\Panther`，让 Windows 自己跑完 specialize / oobeSystem 并自动登录到桌面，再通过 qcow2 overlay `commit` 增量回写母盘。全程不需要管理员权限、不需要挂载 NTFS、不需要重构镜像。
>
> 关联文档：[`DISKLESS-IMAGE.md`](./DISKLESS-IMAGE.md)（母盘制作与 `-Unattend` 参数）、[`DISKLESS-VM-TEST.md`](./DISKLESS-VM-TEST.md)（QEMU/OVMF/WHPX 环境说明）。

## 1. 实测环境

| 项 | 值 |
|---|---|
| 宿主 | Windows 11，QEMU 11.2.0（`C:\Program Files\qemu`，含 `qemu-img` / `qemu-system-x86_64`） |
| 加速器 | `-accel whpx`（WHPX 可用；仅有无害告警 `WHPX: Failed to set register 00002095`） |
| 固件 | OVMF：`C:\Users\<user>\AppData\Local\netbar\ovmf\OVMF_CODE_4M.fd`（只读）+ 复制一份 `OVMF_VARS_4M.fd` 作可变 NVRAM |
| 母盘 | `y-server/disklessd/data/images/win10-x64.img`（64 GiB raw，UEFI/GPT，NTFS 系统分区，Windows 10 Enterprise Eval 22H2 en-US） |
| 安装 ISO | `y-server/disklessd/data/images/originals/Windows10_Enterprise_Eval_22H2_x64_en-us.iso`（仅借用其 WinPE） |
| 显示 | `-display gtk -vga std`（界面版，直接看到启动与桌面）+ `-monitor tcp:127.0.0.1:27420,server=on,wait=off`（脚本抓屏/发键） |
| 磁盘 | 64 GiB 母盘不能直接整盘复制（空间不足）。用 qcow2 overlay 作工作盘，每次写入只落在 overlay，成功后 `qemu-img commit` 增量回写母盘 |

## 2. 为什么这些做法不行（踩过的坑）

| 尝试 | 结果 / 原因 |
|---|---|
| 通过 disklessd 会话启动并人工完成 OOBE | 新机器/新 session 每次都是空白差分盘，配置重启后全部丢失 → 死循环；必须把完成后的状态写回母盘 |
| 直接在 QEMU 里对 raw 母盘启动 | 可以跑，但写入不可回退；应改用 qcow2 overlay 保护母盘 |
| `-drive if=floppy,file=fat:ro:dir` | QEMU 报 `Block node is read-only`，floppy 驱动不支持只读 vvfat；改 `fat:rw` 后 OOBE 的 cmd 里访问 `A:` 仍报 `Incorrect function`，不可靠 |
| 把 `Autounattend.xml` 放 U 盘（`usb-storage` + `fat:rw:dir`）随后正常启动 | OOBE 的「区域选择」照常出现：可移动介质上的 `Autounattend.xml` 只在安装程序的 windowsPE 阶段搜索，DISM 应用后首次启动的 specialize/oobeSystem 不认 |
| 在 OOBE 界面里 Shift+F10 开 cmd，把 unattend 复制到 `C:\Windows\Panther` 后重启 | 仍然回到 OOBE：oobeSystem 阶段的答案文件搜索在本次启动开头已经做过，中途补文件不会被重新读取 |
| 在运行中的 OOBE cmd 里 `net user` 建账户 + 写 `Setup\OOBE\SkipMachineOOBE` / `SkipUserOOBE` / `UnattendCreatedUser` 等旧注册表值再重启 | Win10 的 CloudExperienceHost (COOBE) 不再受这些旧开关影响，仍然回到区域选择 |
| 手工点完 OOBE 界面 | 22H2 的 COOBE 有区域/键盘/网络/本地账户/密码/**3 个安全问题**/隐私等十余屏，脚本化脆弱。不如离线注入 unattend |

结论：**必须在一台「干净母盘 + 全新 overlay」的第一次启动之前，把 `unattend.xml` 放进 `Windows\Panther`**。由于本机无法直接挂载 raw 的 NTFS 卷（没有管理员权限/WSL 被安全沙箱拦截），借助安装 ISO 的 WinPE 以 SYSTEM 身份 `copy` 进去是成本最低、最稳定的办法。

## 3. 准备工作

1. **准备应答文件** `unattend.xml`（UTF-8，本次实测可用版本，按需改账户/密码/区域）：

```xml
<?xml version="1.0" encoding="utf-8"?>
<unattend xmlns="urn:schemas-microsoft-com:unattend">
  <settings pass="specialize">
    <component name="Microsoft-Windows-Shell-Setup" processorArchitecture="amd64" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS" xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
      <ComputerName>NETBAR-PC</ComputerName>
      <TimeZone>China Standard Time</TimeZone>
    </component>
  </settings>
  <settings pass="oobeSystem">
    <component name="Microsoft-Windows-International-Core" processorArchitecture="amd64" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS" xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
      <InputLocale>en-US</InputLocale>
      <SystemLocale>en-US</SystemLocale>
      <UILanguage>en-US</UILanguage>
      <UserLocale>en-US</UserLocale>
    </component>
    <component name="Microsoft-Windows-Shell-Setup" processorArchitecture="amd64" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS" xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
      <OOBE>
        <HideEULAPage>true</HideEULAPage>
        <HideLocalAccountScreen>true</HideLocalAccountScreen>
        <HideOEMRegistrationScreen>true</HideOEMRegistrationScreen>
        <HideOnlineAccountScreens>true</HideOnlineAccountScreens>
        <HideWirelessSetupInOOBE>true</HideWirelessSetupInOOBE>
        <NetworkLocation>Work</NetworkLocation>
        <ProtectYourPC>3</ProtectYourPC>
      </OOBE>
      <UserAccounts>
        <LocalAccounts>
          <LocalAccount wcm:action="add">
            <Password>
              <Value>netbar</Value>
              <PlainText>true</PlainText>
            </Password>
            <Name>netbar</Name>
            <DisplayName>netbar</DisplayName>
            <Group>Administrators</Group>
          </LocalAccount>
        </LocalAccounts>
      </UserAccounts>
      <AutoLogon>
        <Password>
          <Value>netbar</Value>
          <PlainText>true</PlainText>
        </Password>
        <Enabled>true</Enabled>
        <LogonCount>999</LogonCount>
        <Username>netbar</Username>
      </AutoLogon>
      <RegisteredOwner>Netbar</RegisteredOwner>
      <RegisteredOrganization>Netbar</RegisteredOrganization>
    </component>
  </settings>
</unattend>
```

说明：
- 镜像本身是 en-US 版本时语言保持 `en-US`（设 `zh-CN` 但没有中文语言包会回退/异常；需要中文界面请先打语言包）。
- 只放 `specialize` + `oobeSystem` 两段即可（windowsPE 段用不到）；不要加 Win10 schema 已移除的旧元素（如 `SkipMachineOOBE`），避免「无法分析应答文件」导致重启循环。
- `LogonCount` 会在每次自动登录后递减，这里 999 次；下文第 7 步会删掉 `AutoLogonCount` 改为永久自动登录。

2. **准备 USB 注入目录**（QEMU vvfat 虚拟盘，把目录挂成可写 FAT 盘）：

```
<work>\floppy\
  unattend.xml
  p.cmd
```

`p.cmd`（在 WinPE 里遍历盘符，找到含 `Windows\System32\config\SAM` 的系统盘并复制应答文件）：

```bat
@echo off
for %%d in (c d e f g h i j) do (
  if exist %%d:\Windows\System32\config\SAM (
    if not exist %%d:\Windows\Panther mkdir %%d:\Windows\Panther
    if not exist %%d:\Windows\Panther\Unattend mkdir %%d:\Windows\Panther\Unattend
    copy /y "%~dp0unattend.xml" %%d:\Windows\Panther\unattend.xml
    copy /y "%~dp0unattend.xml" %%d:\Windows\Panther\Unattend\unattend.xml
    echo injected %%d >> %~dp0inject.log
  )
)
```

> 注意：vvfat 的目录快照在 QEMU 启动时建立，**运行中新加/改名的文件在 guest 里看不到**（同路径同大小覆盖才可见）；所有文件都要在启动 QEMU 前放好。`%~dp0inject.log` 会写回宿主的这个目录，用来确认注入结果。

3. **创建全新工作 overlay**（保持母盘不动）：

```bash
cd <work>
qemu-img create -f qcow2 -F raw \
  -b "D:/code/netbar/y-server/disklessd/data/images/win10-x64.img" \
  overlay.qcow2
cp "<OVMF_VARS_4M.fd>" ./OVMF_VARS.fd
```

## 4. 第一步：从 ISO 启动 WinPE，离线注入 unattend

关键点：
- 盘顺序：CD 在前（`bootindex=0` + `-boot order=d`），硬盘不设 bootindex（否则会直接进硬盘 OOBE）。
- Windows ISO 的 UEFI 光驱引导有「Press any key to boot from CD or DVD...」，QEMU 启动约 10 秒后才开始，需从 QEMU 启动起持续向 monitor 发 `sendkey spc`（每 0.25~0.45 秒一发，持续 20~25 秒）以命中按键窗口。
- monitor 用 TCP 打开，脚本连上去发 HMP 命令；`screendump shots/x.ppm` 抓屏（QEMU 当前目录相对路径即可），用 Python 把 P6 PPM 转 PNG 后看图判断进度。

```bash
cd <work>
QEMU="C:/Program Files/qemu/qemu-system-x86_64.exe"
OVMF_CODE="C:/Users/<user>/AppData/Local/netbar/ovmf/OVMF_CODE_4M.fd"

# 先起按键连发（后台，自动等待 monitor 端口就绪）
python spam.py 27420 25 spc &

"$QEMU" -machine pc -accel whpx -m 4096 -smp 2 -cpu max \
  -drive if=pflash,unit=0,format=raw,readonly=on,file="$OVMF_CODE" \
  -drive if=pflash,unit=1,format=raw,file=<work>/OVMF_VARS.fd \
  -drive file=<work>/overlay.qcow2,format=qcow2,if=none,id=vmdisk \
  -drive if=none,id=cd,media=cdrom,readonly=on,file=D:/code/netbar/y-server/disklessd/data/images/originals/Windows10_Enterprise_Eval_22H2_x64_en-us.iso \
  -device ich9-ahci,id=sata \
  -device ide-hd,drive=vmdisk,bus=sata.0 \
  -device ide-cd,drive=cd,bus=sata.1,bootindex=0 \
  -drive if=none,id=unatt,format=raw,file=fat:rw:floppy \
  -device qemu-xhci -device usb-storage,drive=unatt -device usb-tablet \
  -boot order=d -display gtk -vga std \
  -monitor tcp:127.0.0.1:27420,server=on,wait=off
```

等屏幕出现 **Windows Setup 语言选择界面**（WinPE 已启动）后：

1. 发 `sendkey shift-f10` 打开命令提示符（`X:\windows\system32>`）。
2. 查盘符：输入 `fsutil fsinfo drives`，本次结果是 `A:\ C:\ D:\ E:\ X:\`：
   - `X:` WinPE 内存盘
   - `C:` 目标硬盘的 Windows 分区（含 `Windows\System32\config\SAM`）
   - `D:` QEMU vvfat U 盘（里面有 `p.cmd`、`unattend.xml`）——个别情况可能是 E:，用 `dir d:\` 确认即可
3. 运行 `d:\p.cmd`，看到两行 `1 file(s) copied.`。在宿主 `<work>\floppy\inject.log` 应出现 `injected c`。
4. 正常关闭 WinPE：`wpeutil shutdown`（QEMU 进程自动退出，保证 NTFS 干净）。

> 注：也可以用 `-device usb-storage` 之外的方式挂 U 盘；关键是 guest 里能看到含 `p.cmd` 的盘符并在 WinPE cmd 里执行它。

## 5. 第二步：从 overlay 启动，自动跑完 OOBE 进桌面

去掉 ISO、去掉 USB，只保留 overlay 作为硬盘，**再次用界面版启动**：

```bash
"$QEMU" -machine pc -accel whpx -m 4096 -smp 2 -cpu max \
  -drive if=pflash,unit=0,format=raw,readonly=on,file="$OVMF_CODE" \
  -drive if=pflash,unit=1,format=raw,file=<work>/OVMF_VARS.fd \
  -drive file=<work>/overlay.qcow2,format=qcow2,if=none,id=vmdisk \
  -device ich9-ahci,id=sata \
  -device ide-hd,drive=vmdisk,bus=sata.0,bootindex=0 \
  -device qemu-xhci -device usb-tablet \
  -boot order=c -display gtk -vga std \
  -monitor tcp:127.0.0.1:27420,server=on,wait=off
```

本次实测的时间线（WHPX + 热缓存，供判断卡住还是正常）：

| 时间（自 guest 启动） | 屏幕 | 说明 |
|---|---|---|
| ~30s | TianoCore logo + "Getting ready" | specialize 阶段读取 `Windows\Panther\unattend.xml` |
| ~80–110s | "Just a moment..." | oobeSystem 创建本地账户、应用 OOBE 设置，耗时较长，耐心等 |
| ~3–4 分钟 | "OK, we got through this part of setup." → "This might take several minutes / Don't turn off your PC" | 正在完成配置 |
| ~5–6 分钟 | 自动登录 `netbar`，**直接进入 Windows 桌面** | 成功标志（可能弹出一次 Networks 发现提示，Esc 可关） |

好屏幕用 monitor `screendump` 抓取 PNG 确认。若超过 8 分钟仍停在 "Just a moment" 或弹出「无法分析应答文件」错误，按 §8 排查。

## 6. 进入桌面后的收尾（可选但建议）

自动登录使用了 unattend 的 `LogonCount=999`，Windows 会写在 `Winlogon\AutoLogonCount` 并在每次自动登录后递减。无盘网吧希望永久自动登录，进入桌面后把它删掉：

1. 桌面上 `Win` 键 → 输入 `cmd` → **Ctrl+Shift+Enter** 打开**管理员**命令提示符（UAC 弹窗按左方向键选 Yes 再回车）。
   - 普通 cmd 写 `HKLM` 会报 `Access is denied.`（UAC）。
2. 执行：

```bat
reg delete "HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon" /v AutoLogonCount /f
reg add    "HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon" /v AutoAdminLogon  /t REG_SZ /d 1 /f
```

3. 关机：monitor 发 `system_powerdown`（ACPI 优雅关机，让 NTFS 落盘；也可以桌面上 Alt+F4 选 Shut down），等 QEMU 进程退出再 commit。

> 若该镜像只装了一次、后续不需要再进 OOBE，`C:\Windows\Panther\unattend.xml` 留在镜像里无害（不会被再次执行）。

## 7. 第三步：回写母盘并验证

```bash
cd <work>
qemu-img commit overlay.qcow2
qemu-img info "D:/code/netbar/y-server/disklessd/data/images/win10-x64.img"
# 期望：virtual size 64 GiB / 68719476736 字节不变，disk size 增加约 1.9 GiB（9.2 → 11.1 GiB）
```

再**新建**一个 overlay 对提交后的母盘做验证（母盘保持干净、可回退）：

```bash
qemu-img create -f qcow2 -F raw \
  -b "D:/code/netbar/y-server/disklessd/data/images/win10-x64.img" \
  verify.qcow2
# 用 §5 的 QEMU 命令把 overlay.qcow2 换成 verify.qcow2 启动
```

验收标准（本次连续两次全新启动均符合）：
- 无区域/键盘/账户/隐私 OOBE 界面，无重启循环；
- 自动登录 `netbar` 直达桌面，任务栏/开始菜单正常；
- 首次登录后桌面干净（仅有回收站；Explorer 窗口不会重复出现）。

验证通过后清理：`verify.qcow2`、`overlay.qcow2`、`floppy/`、OVMF VARS 副本等临时文件；母盘本身不要再用 raw 直接启动（避免测试写脏）。

需要同时启动多台界面版实例查看桌面/并发验证时，直接用配套脚本 `scripts/run-win10-qemu.sh`（默认一次启动 3 台，每台独立 overlay），说明见 [`DISKLESS-WIN10-QEMU.md`](./DISKLESS-WIN10-QEMU.md)。

## 8. 排查清单

| 现象 | 检查 |
|---|---|
| QEMU 直接进了硬盘 OOBE，没进 WinPE | 确认 CD `bootindex=0`、硬盘无 `bootindex`、加 `-boot order=d`；`sendkey spc` 连发必须在 QEMU 启动的整个引导窗口内持续命中「Press any key」，窗口比想象中早/晚都会错过 |
| WinPE cmd 里看不到 U 盘盘符 | 用 `fsutil fsinfo drives` 查看实际盘符；`usb-storage` 挂在 `qemu-xhci` 下，WinPE 自带驱动；vwfat 目录可以写但新文件要在启动前放好 |
| `p.cmd` 没输出 `1 file(s) copied.` | `p.cmd` 里的 `%~dp0` 是否指向 U 盘；目标盘是否满足 `\Windows\System32\config\SAM` 存在；也可以直接打 `d:\p.cmd` 并看输出 |
| 提示 Windows 无法分析/处理应答文件 | XML 有 schema 非法元素、大小写/命名空间错误；只保留本文示例中的元素；改完重新做 §3–§5 |
| 卡在 "Just a moment..." | 正常需 1~3 分钟（WHPX 下也慢）；先用 `screendump` 看是否在动（文字/动画变化），超过 8 分钟再排查是否 unattend 有问题 |
| `reg add/delete` 报 `Access is denied` | 命令提示符未提权（UAC）；用 Win 搜索 `cmd` + Ctrl+Shift+Enter，UAC 里左键选 Yes 回车 |
| 在 OOBE/桌面里用 monitor `sendkey` 打字缺字符 | HMP `sendkey` 键名只接受小写（`a`、`shift-a`、`shift-semicolon`、`backslash` 等）；大写字母必须映射成 `shift-<lower>`；`:` `\` `"` 等符号分别映射；建议每个字符间隔 0.06~0.08s；输入长路径可用批处理文件减少键入 |
| `qemu-img` 直接对 raw 母盘操作 | 不要；所有修改都在 overlay，确认成功再 `commit` |
| 担心损坏母盘 | 母盘 64 GiB 复制不现实，所以用 overlay；每完成一个阶段可保留 overlay 作快照，出问题删除 overlay 重来，母盘始终可回退 |

## 9. 脚本小工具

仓库自带 [`scripts/qemu-hmp.py`](../scripts/qemu-hmp.py)（仅 Python 标准库，通过 QEMU monitor TCP 操作），覆盖制作过程中的全部辅助操作：

```bash
# 抓屏并转 PNG（内部 screendump PPM，纯 Python zlib 转 PNG）
python scripts/qemu-hmp.py shot 27420 C:/work/shot.png

# 逐字符键入（自动映射大写/符号，可加 --enter 回车）与发送按键组合
python scripts/qemu-hmp.py type 27420 'd:\i.cmd' --enter
python scripts/qemu-hmp.py key 27420 shift-f10,ret

# 发送原始 HMP 命令（关机等）
python scripts/qemu-hmp.py raw 27420 system_powerdown

# 连发按键：UEFI 光驱「Press any key to boot from CD or DVD...」引导窗口
python scripts/qemu-hmp.py spam 27420 25 --key spc
```

键名与注意点：HMP `sendkey` 只接受小写键名，大写字母需 `shift-<lower>`，符号映射为 `shift-semicolon`（`:`）、`backslash`（`\`）、`shift-apostrophe`（`"`）、`dot` 等；逐字符发送间隔建议 0.06~0.08s，过快客户机会丢字符（尤其大写与符号）。抓屏/发键同样适用于 `DISKLESS-WIN10-QEMU.md` 的多台实例。

## 10. 本次产出的母盘状态（2026-12-31）

- `win10-x64.img`：64 GiB raw / 约 11.1 GiB 实际占用；UEFI/GPT；
- 账户：本地管理员 `netbar` / 密码 `netbar`；计算机名 `NETBAR-PC`；时区 China Standard Time；
- `AutoAdminLogon=1`、`DefaultUserName=netbar`、已删除 `AutoLogonCount`（永久自动登录）；区域/语言 en-US；
- 答案文件已写入 `Windows\Panther\unattend.xml` 与 `Windows\Panther\Unattend\unattend.xml`；
- 验证：两次全新 overlay 启动均直达桌面。注意：所有客户机共用同一计算机名/SID，且该镜像为 Windows 10 Enterprise Evaluation（90 天评估版），过期后桌面会有水印/提示；如需长期使用请换正式版 ISO 重做。
