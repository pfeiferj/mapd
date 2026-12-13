package cli

import (
	"fmt"
	"sort"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"pfeifer.dev/mapd/cereal/custom"
	ms "pfeifer.dev/mapd/settings"
)

type downloadModel struct {
	list      list.Model
	path      string
	rootPaths []downloadItem
	state     downloadState
	menu      ms.DownloadMenu
}

type downloadState int

const (
	showRootDownloadMenu downloadState = iota
	showSubDownloadMenu
)

type downloadItem struct {
	title, desc string
}

func (i downloadItem) Title() string {
	return i.title
}

func (i downloadItem) Description() string {
	return i.desc
}
func (i downloadItem) FilterValue() string { return i.title }

func getDownloadModel() downloadModel {
	menu := ms.GetDownloadMenu()
	var keys []string
	for k := range menu {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	dItems := []downloadItem{}
	for _, k := range keys {
		dItem := downloadItem{title: k}
		dItems = append(dItems, dItem)
	}
	items := []list.Item{}
	for _, item := range dItems {
		items = append(items, item)
	}

	listDelegate := list.NewDefaultDelegate()

	m := downloadModel{list: list.New(items, listDelegate, 0, 0), menu: menu}
	m.list.Title = "Select Download Area"
	m.rootPaths = dItems
	return m
}

func (m downloadModel) Update(msg tea.Msg, mm *uiModel) (downloadModel, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.Type == tea.KeyEnter && m.list.FilterState() != list.Filtering {
		if m.state == showRootDownloadMenu {
			return m.openSubmenu()
		}
		if m.state == showSubDownloadMenu {
			return m.startDownload(mm)
		}
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		h, v := docStyle.GetFrameSize()
		m.list.SetSize(size.Width-h, size.Height-v)
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m downloadModel) openSubmenu() (downloadModel, tea.Cmd) {
	it := m.list.SelectedItem().(downloadItem)
	m.path = it.title
	keys := make([]string, 0, len(m.menu[m.path]))
	for k := range m.menu[m.path] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	items := make([]list.Item, 0, len(keys))
	for _, k := range keys {
		items = append(items, downloadItem{title: m.menu[m.path][k].FullName, desc: k})
	}
	m.list.SetItems(items)
	m.list.ResetSelected()
	m.state = showSubDownloadMenu
	return m, nil
}

func (m downloadModel) startDownload(mm *uiModel) (downloadModel, tea.Cmd) {
	it := m.list.SelectedItem().(downloadItem)
	msg, input := mm.pub.NewMessage(true)
	input.SetType(custom.MapdInputType_download)
	if err := input.SetStr(fmt.Sprintf("%s.%s", m.path, it.desc)); err != nil {
		panic(err)
	}
	if err := mm.pub.Send(msg); err != nil {
		panic(err)
	}
	m.state = showRootDownloadMenu
	mm.state = showMenu
	m.list.SetItems(downloadItems(m.rootPaths))
	m.list.ResetSelected()
	return m, nil
}

func downloadItems(items []downloadItem) []list.Item {
	result := make([]list.Item, 0, len(items))
	for _, item := range items {
		result = append(result, item)
	}
	return result
}

func (m downloadModel) View() string {
	return docStyle.Render(m.list.View())
}
