package portal

import (
	"netbar-idc/protocol"
	"netbar-server/internal/clients"
)

// MenuEntry is a menu item delivered to clients; games and common software share the same structure.
// Clients click by ID only; whether to launch a local program or open a web page is decided by the local daemon.
type MenuEntry = protocol.MenuEntry

// BootResponse is the full set of data fetched in one request when a client starts.
type BootResponse struct {
	OEM   protocol.OEMConfig `json:"oem"`
	I18n  map[string]string  `json:"i18n"`
	Skins []protocol.Skin    `json:"skins"`
	// Games is kept for compatibility: game packages only (legacy field).
	Games []MenuEntry `json:"games"`
	// Menu is the full menu: game packages + common software packages + web entries.
	Menu []MenuEntry `json:"menu"`
	// Categories holds entries grouped by category name for sectioned display on the client.
	Categories map[string][]MenuEntry `json:"categories"`
	// UpdateList is the list of download/update tasks.
	UpdateList []MenuEntry `json:"update_list"`
	// Layout is the UI layout config delivered by IDC (overall theme + regions); clients render from it.
	Layout *protocol.LayoutConfig `json:"layout,omitempty"`
	// MenuTree is the menu tree delivered by IDC: top-level nodes can be groups, game lists, or web pages, with sub-menus under groups.
	MenuTree []protocol.MenuNode `json:"menu_tree,omitempty"`
	// IDCRevision is the manifest revision.
	IDCRevision string           `json:"idc_revision"`
	Modules     clients.Snapshot `json:"modules"`
	// Group is the client machine's group (id/name/disk_image), set only for a grouped bootstrap.
	Group map[string]any `json:"group,omitempty"`
}
