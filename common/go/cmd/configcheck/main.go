// configcheck 校验配置单一事实源（common/go/config/spec.json）与仓库内全部配置、Go 默认值、端口文档和示例的一致性。
// 用法：
//   go run ./common/go/cmd/configcheck              # 全仓库校验
//   go run ./common/go/cmd/configcheck -schema y-IDC # 输出指定模块的 JSON Schema
//   go run ./common/go/cmd/configcheck -write-schemas # 将全部模块的 JSON Schema 写入 config/schema/
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"netbar-common/config"
)

var (
	reHostPort  = regexp.MustCompile(`(?:127\.0\.0\.1|localhost|0\.0\.0\.0|[A-Za-z0-9_.-]+\.(?:com|cn|local|net|org)):(\d{2,5})\b`)
	reBarePort  = regexp.MustCompile(`(?:"[:](\d{2,5})"|[\s(=][:](\d{2,5})\b)`)
	reTablePort = regexp.MustCompile("^\\|\\s*`(\\d+)`\\s*\\|\\s*`([^`]+)`\\s*\\|")
)

// portRefs 提取文本中的端口引用，只匹配「主机:端口」与独立监听地址（":21000" / " :21000"），
// 避免 JSON 数值（"chunks":16384）、UID:GID（10001:10001）等误报。
func portRefs(src string) []int {
	ports := []int{}
	add := func(s string) {
		if n, err := strconv.Atoi(s); err == nil {
			ports = append(ports, n)
		}
	}
	for _, m := range reHostPort.FindAllStringSubmatch(src, -1) {
		add(m[1])
	}
	for _, m := range reBarePort.FindAllStringSubmatch(src, -1) {
		if m[1] != "" {
			add(m[1])
		} else {
			add(m[2])
		}
	}
	return ports
}

func main() {
	root, err := findRoot()
	if err != nil {
		fatal(err)
	}
	schemaModule := flag.String("schema", "", "输出指定模块的 JSON Schema")
	writeSchemas := flag.Bool("write-schemas", false, "写入全部模块的 JSON Schema 到 config/schema/")
	flag.Parse()

	spec, err := config.LoadSpec()
	if err != nil {
		fatal(err)
	}
	if *schemaModule != "" {
		m, err := spec.Module(*schemaModule)
		if err != nil {
			fatal(err)
		}
		fmt.Println(string(schemaOf(m)))
		return
	}
	if *writeSchemas {
		if err := writeAllSchemas(root, spec); err != nil {
			fatal(err)
		}
		fmt.Printf("已写入 %d 份 JSON Schema 到 config/schema/\n", len(spec.Modules))
		return
	}

	errs := []string{}
	canonical := map[int]bool{}
	for _, m := range spec.Modules {
		for _, ks := range m.Keys {
			if ks.Port != 0 {
				canonical[ks.Port] = true
			}
		}
	}
	allowed := map[int]bool{}
	for p := range canonical {
		allowed[p] = true
	}
	for _, p := range spec.Ports.ProtocolDefaults {
		allowed[p] = true
	}
	for _, p := range spec.Ports.ExamplePorts {
		allowed[p] = true
	}

	// 1. 各模块 JSON 配置与规范一致（含端口默认值）
	for _, m := range spec.Modules {
		path := filepath.Join(root, filepath.FromSlash(m.Config))
		if err := config.ValidateFile(m.Name, path, true); err != nil {
			errs = append(errs, err.Error())
		} else {
			fmt.Printf("  PASS 配置 %s\n", m.Config)
		}
	}

	// 2. Go 默认值与规范一致
	for _, m := range spec.Modules {
		if m.GoDefaults == "" {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(m.GoDefaults))
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("读取 Go 默认值文件 %s 失败: %v", m.GoDefaults, err))
			continue
		}
		src := string(data)
		if strings.Contains(src, `config.Defaults("`+m.Name+`"`) {
			fmt.Printf("  PASS Go 默认值 %s（引用 spec）\n", m.GoDefaults)
			continue
		}
		// 未接入 config.Defaults 的界面/游戏模块：校验源码中的端口字面量必须在规范端口集内
		bad := []string{}
		for _, p := range portRefs(src) {
			if p >= 1000 && !allowed[p] {
				bad = append(bad, fmt.Sprintf(":%d", p))
			}
		}
		if len(bad) > 0 {
			errs = append(errs, fmt.Sprintf("%s 含不在规范内的端口字面量: %s", m.GoDefaults, strings.Join(bad, ", ")))
		} else {
			fmt.Printf("  PASS Go 默认值 %s（端口字面量与 spec 一致）\n", m.GoDefaults)
		}
	}

	// 3. docs/PORTS.md 默认端口表与规范一致
	portsDoc := filepath.Join(root, "docs", "PORTS.md")
	data, err := os.ReadFile(portsDoc)
	if err != nil {
		errs = append(errs, fmt.Sprintf("读取 docs/PORTS.md 失败: %v", err))
	} else {
		documented := map[int]bool{}
		for _, line := range strings.Split(string(data), "\n") {
			match := reTablePort.FindStringSubmatch(line)
			if match == nil {
				continue
			}
			p, _ := strconv.Atoi(match[1])
			program := match[2]
			documented[p] = true
			if !canonical[p] {
				errs = append(errs, fmt.Sprintf("docs/PORTS.md 表格端口 %d（%s）不在规范默认端口集内", p, program))
				continue
			}
			found := false
			for _, mod := range spec.Modules {
				if mod.Name != program {
					continue
				}
				for _, ks := range mod.Keys {
					if ks.Port == p {
						found = true
					}
				}
			}
			if !found {
				errs = append(errs, fmt.Sprintf("docs/PORTS.md 表格端口 %d 与程序 %s 不匹配", p, program))
			}
		}
		for _, listener := range spec.Ports.ExclusiveListeners {
			if !documented[listener] && canonical[listener] {
				errs = append(errs, fmt.Sprintf("docs/PORTS.md 缺少规范默认端口 %d", listener))
			}
		}
		if len(errs) == 0 {
			fmt.Println("  PASS docs/PORTS.md 默认端口表与 spec 一致")
		}
	}

	// 4. 文档与脚本示例中的端口引用
	checked := 0
	errWalk := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == ".workbuddy" || name == ".run" || name == "node_modules" || name == "dist" || name == "data" || name == "bin" || name == "docs/images" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if !isScannable(ext, rel) {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		checked++
		for i, line := range strings.Split(string(content), "\n") {
			for _, p := range portRefs(line) {
				if p < 1000 || p > 65535 {
					continue
				}
				if allowed[p] || (p >= spec.Ports.TestRange[0] && p <= spec.Ports.TestRange[1]) {
					continue
				}
				errs = append(errs, fmt.Sprintf("%s:%d 端口 %d 不在规范端口集内", rel, i+1, p))
			}
		}
		return nil
	})
	if errWalk != nil {
		errs = append(errs, errWalk.Error())
	}
	fmt.Printf("  PASS 已扫描 %d 个文档/脚本/配置文件的示例端口\n", checked)

	if len(errs) > 0 {
		sort.Strings(errs)
		fmt.Println("\n配置一致性校验失败：")
		for _, e := range errs {
			fmt.Println("  FAIL", e)
		}
		os.Exit(1)
	}
	fmt.Println("\n配置一致性校验全部通过")
}

func isScannable(ext, rel string) bool {
	switch ext {
	case ".md", ".sh", ".yml", ".yaml", ".json":
	default:
		return false
	}
	skip := []string{
		"CHANGELOG", "HISTORY.md", "DONE.md", "TODO.md",
		"docs/GAME-LIST.csv", "package-lock.json", "project.config.json",
		"games.json", "spec.json", "docs/translations.json",
	}
	for _, s := range skip {
		if rel == s || strings.HasSuffix(rel, "/"+s) {
			return false
		}
	}
	if strings.HasPrefix(rel, "y-IDC/web/dist/") || strings.HasPrefix(rel, "docs/images/") || strings.HasPrefix(rel, "tools/") {
		return false
	}
	return true
}

func schemaOf(m *config.ModuleSpec) []byte {
	props := map[string]any{}
	required := []string{}
	keys := make([]string, 0, len(m.Keys))
	for k := range m.Keys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ks := m.Keys[k]
		props[k] = map[string]any{
			"type":    jsonType(ks.Type),
			"default": ks.Default,
		}
		required = append(required, k)
	}
	doc := map[string]any{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"title":                m.Name + " 配置",
		"type":                 "object",
		"additionalProperties": false,
		"properties":           props,
		"required":             required,
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	return b
}

func jsonType(typ string) string {
	switch typ {
	case "int":
		return "integer"
	case "bool":
		return "boolean"
	case "array":
		return "array"
	case "object":
		return "object"
	default:
		return "string"
	}
}

func writeAllSchemas(root string, spec *config.Spec) error {
	dir := filepath.Join(root, "config", "schema")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for i := range spec.Modules {
		m := &spec.Modules[i]
		p := filepath.Join(dir, m.Name+".schema.json")
		if err := os.WriteFile(p, append(schemaOf(m), '\n'), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("未找到仓库根目录（go.work）")
		}
		dir = parent
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "FAIL", err)
	os.Exit(1)
}

