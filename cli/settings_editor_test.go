package cli

import (
	"math"
	"testing"

	"capnproto.org/go/capnp/v3"
	tea "github.com/charmbracelet/bubbletea"
	"pfeifer.dev/mapd/cereal/custom"
)

func editorInput(t *testing.T) custom.MapdIn {
	t.Helper()
	_, seg, err := capnp.NewMessage(capnp.SingleSegment(nil))
	if err != nil {
		t.Fatal(err)
	}
	input, err := custom.NewRootMapdIn(seg)
	if err != nil {
		t.Fatal(err)
	}
	return input
}

func chooseSetting(t *testing.T, ui *uiModel, title string, want settingsState) {
	t.Helper()
	for i, entry := range ui.settings.list.Items() {
		if entry.FilterValue() == title {
			ui.settings.list.Select(i)
			updated, _ := ui.Update(tea.KeyMsg{Type: tea.KeyEnter})
			*ui = updated.(uiModel)
			if ui.settings.state != want {
				t.Fatalf("after selecting %q: state %d, want %d", title, ui.settings.state, want)
			}
			return
		}
	}
	t.Fatalf("%q not found in %s", title, ui.settings.list.Title)
}

func TestSettingsNavigation(t *testing.T) {
	ui := uiModel{state: showSettings, settings: getSettingsModel()}
	chooseSetting(t, &ui, "Personalities", showPersonalitiesMenu)
	chooseSetting(t, &ui, "Relaxed", showPersonalitySettings)
	chooseSetting(t, &ui, "Back to Personalities", showPersonalitiesMenu)
	chooseSetting(t, &ui, "Back to Settings", showSettingsMenu)
	chooseSetting(t, &ui, "Subscriber Settings", showSubscribersMenu)
	chooseSetting(t, &ui, "Back to Settings", showSettingsMenu)
	chooseSetting(t, &ui, "Return to Main Menu", showSettingsMenu)
	if ui.state != showMenu {
		t.Error("return did not exit settings")
	}
}

func TestSettingsSpeedEditor(t *testing.T) {
	for _, tc := range []struct {
		unit, text string
		want       float64
	}{
		{"m/s", "12.5", 12.5},
		{"mph", "60", 26.8224},
		{"kph", "72", 20},
	} {
		t.Run(tc.unit, func(t *testing.T) {
			ui := uiModel{state: showSettings, settings: getSettingsModel()}
			chooseSetting(t, &ui, "Personalities", showPersonalitiesMenu)
			chooseSetting(t, &ui, "Relaxed", showPersonalitySettings)
			chooseSetting(t, &ui, "Vision Minimum Target Velocity", unitsInput)
			chooseSetting(t, &ui, tc.unit, settingsInput)
			m := &ui.settings
			if m.selectedItem.jsonPath != "personalities.relaxed.vision_curve_min_target_v" || m.returnAfterInput != showPersonalitySettings {
				t.Fatalf("unexpected destination %q, return state %d", m.selectedItem.jsonPath, m.returnAfterInput)
			}
			m.textInput.SetValue(tc.text)
			input := editorInput(t)
			if err := m.setInputValue(input); err != nil {
				t.Fatal(err)
			}
			if got := input.Float(); !(math.Abs(float64(got)-tc.want) < 0.001) {
				t.Errorf("%s %s encoded as %g m/s, want %g", tc.text, tc.unit, got, tc.want)
			}
		})
	}
}

func TestSettingsBooleanChoices(t *testing.T) {
	for _, tc := range []struct {
		kind SettingType
		yes  string
		no   string
	}{{Bool, "Yes", "No"}, {Enable, "Enable", "Disable"}} {
		m := getSettingsModel()
		m.selectedItem = settingsItem{Type: tc.kind, value: func() string { return "" }}
		m.beginInput()
		checkBooleanChoice(t, &m, tc.yes, true)
		checkBooleanChoice(t, &m, tc.no, false)
	}
}

func checkBooleanChoice(t *testing.T, m *settingsModel, title string, want bool) {
	t.Helper()
	for i, option := range m.list.Items() {
		if option.FilterValue() != title {
			continue
		}
		m.list.Select(i)
		input := editorInput(t)
		input.SetBool(!want)
		if err := m.setInputValue(input); err != nil {
			t.Fatal(err)
		}
		if input.Bool() != want {
			t.Errorf("%s should encode %t", title, want)
		}
		return
	}
	t.Errorf("missing choice %s", title)
}

func TestSettingsQuitDuringEdit(t *testing.T) {
	ui := uiModel{state: showSettings, settings: getSettingsModel()}
	ui.settings.state = settingsInput
	ui.settings.textInput.SetValue("unfinished")
	_, cmd := ui.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("Ctrl+C did not produce a command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("expected Ctrl+C to quit without submitting the edit")
	}
}

func TestSettingsInvalidNumber(t *testing.T) {
	for _, text := range []string{"", "oops", "1e100", "NaN", "+Inf"} {
		t.Run(text, func(t *testing.T) {
			m := getSettingsModel()
			m.selectedItem = settingsItem{Type: Float}
			m.textInput.SetValue(text)
			input := editorInput(t)
			input.SetFloat(7)
			if err := m.setInputValue(input); err == nil {
				t.Errorf("expected validation error for %q", text)
			}
			if got := input.Float(); got != 7 {
				t.Errorf("invalid entry %q overwrote the existing value with %g", text, got)
			}
		})
	}
}
