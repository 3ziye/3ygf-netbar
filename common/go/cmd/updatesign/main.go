// updatesign 管理桌面端自动更新通道的 Ed25519 密钥与签名清单。
//
// 用法：
//
//	updatesign genkey -priv <private.hex> -pub <public.hex>
//	updatesign sign -in <manifest.json> -priv <private.hex|HEX> -out <signed.json>
//	updatesign verify -in <signed.json> -pub <public.hex|HEX> [-artifact <installer.exe>] [-product c-ui]
//	updatesign hash -file <installer.exe>
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"netbar-common/update"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "genkey":
		err = genkey(os.Args[2:])
	case "sign":
		err = sign(os.Args[2:])
	case "verify":
		err = verify(os.Args[2:])
	case "hash":
		err = hash(os.Args[2:])
	default:
		usage()
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "用法: updatesign <genkey|sign|verify|hash> [参数]")
}

func genkey(args []string) error {
	fs := flag.NewFlagSet("genkey", flag.ExitOnError)
	privPath := fs.String("priv", "", "私钥输出文件（hex，权限 0600）")
	pubPath := fs.String("pub", "", "公钥输出文件（hex，可提交到仓库）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *privPath == "" || *pubPath == "" {
		return fmt.Errorf("需要 -priv 与 -pub")
	}
	pub, priv, err := update.GenerateKey()
	if err != nil {
		return err
	}
	if err := os.WriteFile(*privPath, []byte(hex.EncodeToString(priv)+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(*pubPath, []byte(hex.EncodeToString(pub)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("已生成密钥对：私钥 %s，公钥 %s\n", *privPath, *pubPath)
	return nil
}

func sign(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	in := fs.String("in", "", "待签名清单 JSON")
	priv := fs.String("priv", "", "私钥文件或十六进制私钥")
	out := fs.String("out", "", "签名后的清单输出路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" || *priv == "" || *out == "" {
		return fmt.Errorf("需要 -in、-priv 与 -out")
	}
	key, err := update.ParsePrivateKey(*priv)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	var m update.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	if err := m.Sign(key); err != nil {
		return err
	}
	signed, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, append(signed, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("已签名清单：%s（通道 %s，%d 个产品）\n", *out, m.Channel, len(m.Releases))
	return nil
}

func verify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	in := fs.String("in", "", "签名清单 JSON")
	pub := fs.String("pub", "", "公钥文件或十六进制公钥")
	artifact := fs.String("artifact", "", "可选：本地安装包路径，校验 SHA-256")
	product := fs.String("product", "", "可选：与 -artifact 搭配指定产品名")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" || *pub == "" {
		return fmt.Errorf("需要 -in 与 -pub")
	}
	key, err := update.ParsePublicKey(*pub)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	m, err := update.Parse(raw, key)
	if err != nil {
		return err
	}
	fmt.Printf("签名校验通过：通道 %s，%d 个产品\n", m.Channel, len(m.Releases))
	if *artifact != "" {
		var rel *update.Release
		if *product != "" {
			r, ok := m.ByProduct(*product)
			if !ok {
				return fmt.Errorf("清单中无产品 %s", *product)
			}
			rel = &r
		} else {
			got, _, err := update.HashFile(*artifact)
			if err != nil {
				return err
			}
			for i := range m.Releases {
				if strings.EqualFold(m.Releases[i].SHA256, got) {
					rel = &m.Releases[i]
					break
				}
			}
			if rel == nil {
				return fmt.Errorf("本地安装包哈希与清单中任何产品都不匹配")
			}
		}
		if err := update.VerifyFile(*artifact, rel.SHA256); err != nil {
			return err
		}
		fmt.Printf("安装包校验通过：产品 %s，版本 %s，SHA-256 %s\n", rel.Product, rel.Version, rel.SHA256)
	}
	return nil
}

func hash(args []string) error {
	fs := flag.NewFlagSet("hash", flag.ExitOnError)
	file := fs.String("file", "", "待计算 SHA-256 的文件")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return fmt.Errorf("需要 -file")
	}
	sum, size, err := update.HashFile(*file)
	if err != nil {
		return err
	}
	fmt.Printf("%s  %d  %s\n", sum, size, *file)
	return nil
}
