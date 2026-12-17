package ui

// i18n: translation entries are delivered by the server via bootstrap and switchable at runtime.
// Two payload shapes are supported:
//   1. {"zh-CN": {"key": "text", ...}, "en-US": {...}}   -- grouped by language (preferred)
//   2. {"key": "text", ...}                              -- flat fallback entries

import (
	"sort"
)

type I18n struct {
	langs   []string
	dict    map[string]map[string]string
	current string
}

func LoadI18n(boot map[string]any, defaultLang string) *I18n {
	i := &I18n{dict: map[string]map[string]string{}}
	if defaultLang != "" {
		i.current = defaultLang
	} else {
		i.current = "zh-CN"
	}
	if boot == nil {
		return i
	}
	raw, _ := boot["i18n"].(map[string]any)
	for key, v := range raw {
		switch tv := v.(type) {
		case map[string]any:
			m := map[string]string{}
			for k, sv := range tv {
				if s, ok := sv.(string); ok {
					m[k] = s
				}
			}
			i.dict[key] = m
			i.langs = append(i.langs, key)
		case string:
			if i.dict[""] == nil {
				i.dict[""] = map[string]string{}
			}
			i.dict[""][key] = tv
		}
	}
	sort.Strings(i.langs)
	// The default language must be in the list, otherwise the language button can never cycle to it.
	if i.langIndex(i.current) < 0 && len(i.langs) > 0 {
		i.current = i.langs[0]
	}
	return i
}

func (i *I18n) langIndex(lang string) int {
	for idx, l := range i.langs {
		if l == lang {
			return idx
		}
	}
	return -1
}

func (i *I18n) T(key, fallback string) string {
	if i == nil {
		return fallback
	}
	if m, ok := i.dict[i.current]; ok {
		if s, ok2 := m[key]; ok2 && s != "" {
			return s
		}
	}
	if m, ok := i.dict[""]; ok {
		if s, ok2 := m[key]; ok2 && s != "" {
			return s
		}
	}
	if fallback != "" {
		return fallback
	}
	return key
}

func (i *I18n) Current() string {
	if i == nil {
		return "zh-CN"
	}
	return i.current
}

func (i *I18n) Languages() []string {
	if i == nil {
		return nil
	}
	return i.langs
}

// Next switches to the next language and returns its code.
func (i *I18n) Next() string {
	if i == nil || len(i.langs) == 0 {
		return ""
	}
	idx := i.langIndex(i.current)
	i.current = i.langs[(idx+1)%len(i.langs)]
	return i.current
}
