// dbbackup 为 SQLite 数据库生成 WAL 一致性快照并按数量保留最近备份。
//
// 用法：
//
//	go run ./cmd/dbbackup -db /data/portal-ui/portal-ui.db -out /backups/portal-ui -once
//	go run ./cmd/dbbackup -db /data/portal-ui/portal-ui.db -out /backups/portal-ui -every 6h -keep 14
//
// 一次执行（-once）适合 cron / Windows 任务计划程序；循环模式内置在进程内定时。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"netbar-common/db"
)

func main() {
	sqlitePath := flag.String("db", "", "SQLite 数据库文件路径（必填）")
	outDir := flag.String("out", "", "备份输出目录（必填）")
	every := flag.Duration("every", 6*time.Hour, "定时间隔（不带 -once 时生效）")
	keep := flag.Int("keep", 7, "保留最近 N 份备份")
	prefix := flag.String("prefix", "", "备份文件名前缀，默认取数据库文件名")
	once := flag.Bool("once", false, "只执行一次快照后退出")
	flag.Parse()
	if *sqlitePath == "" || *outDir == "" {
		flag.Usage()
		os.Exit(1)
	}

	sch, err := db.NewBackupScheduler(db.BackupOptions{
		DBPath: *sqlitePath,
		OutDir: *outDir,
		Every:  *every,
		Keep:   *keep,
		Prefix: *prefix,
	})
	if err != nil {
		fatal(err)
	}
	if *once {
		p, err := sch.RunOnce(context.Background())
		if err != nil {
			fatal(err)
		}
		fmt.Println(p)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Printf("定时快照已启动: db=%s out=%s every=%s keep=%d\n", *sqlitePath, *outDir, *every, *keep)
	sch.Start(ctx)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}
