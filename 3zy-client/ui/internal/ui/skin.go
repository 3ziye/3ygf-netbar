package ui

// Skins and game themes: skin colors are delivered by the server via bootstrap and switchable at runtime.

type Skin struct {
	ID         string
	Name       string
	Primary    string
	Accent     string
	Background string
	Text       string
}

var fallbackSkin = Skin{
	ID:         "neon",
	Name:       "霓虹",
	Primary:    "#2563eb",
	Accent:     "#7c3aed",
	Background: "#0f172a",
	Text:       "#ffffff",
}

type SkinManager struct {
	skins []Skin
	index int
}

func LoadSkins(boot map[string]any) *SkinManager {
	s := &SkinManager{}
	if boot == nil {
		return s
	}
	if raw, ok := boot["skins"].([]any); ok {
		for _, item := range raw {
			m, ok2 := item.(map[string]any)
			if !ok2 {
				continue
			}
			s.skins = append(s.skins, Skin{
				ID:         str(m, "id"),
				Name:       str(m, "name"),
				Primary:    str(m, "primary"),
				Accent:     str(m, "accent"),
				Background: str(m, "background"),
				Text:       str(m, "text"),
			})
		}
	}
	if oem, ok := boot["oem"].(map[string]any); ok {
		want := str(oem, "default_skin")
		for idx, sk := range s.skins {
			if sk.ID == want {
				s.index = idx
				break
			}
		}
	}
	return s
}

func (s *SkinManager) Current() Skin {
	if s == nil || len(s.skins) == 0 || s.index >= len(s.skins) {
		return fallbackSkin
	}
	return s.skins[s.index]
}

func (s *SkinManager) Next() Skin {
	if s == nil || len(s.skins) == 0 {
		return fallbackSkin
	}
	s.index = (s.index + 1) % len(s.skins)
	return s.Current()
}
