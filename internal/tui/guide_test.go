package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestGuidePPPoEOpensForm(t *testing.T) {
	a := testApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	a.status.WANPort = "eth1"
	a.status.LANIP = "10.0.0.1"
	a.networkGuideAction()
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if a.form == nil {
		t.Fatalf("form should open, report=%+v stack=%d", a.report, len(a.stack))
	}
}

func TestGuideParamsChainsToConfirm(t *testing.T) {
	a := testApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	a.status.WANPort = "eth1"
	a.status.LANIP = "10.0.0.1"
	a.networkGuideAction()
	a.Update(tea.KeyPressMsg(tea.Key{Code: '1', Text: "1"}))
	if a.form == nil {
		t.Fatal("params form should open")
	}
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if a.form == nil {
		t.Fatal("summary confirm form must replace params form, not vanish")
	}
}

func TestGuideConfirmYesStartsApply(t *testing.T) {
	a := testApp(t)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	a.status.WANPort = "eth1"
	a.status.LANIP = "10.0.0.1"
	a.networkGuideAction()
	a.Update(tea.KeyPressMsg(tea.Key{Code: '1', Text: "1"}))
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if a.form == nil {
		t.Fatal("confirm form missing")
	}
	a.Update(tea.KeyPressMsg(tea.Key{Code: 'y', Text: "y"}))
	a.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	if a.task == nil {
		t.Fatal("confirming must start the apply task")
	}
}
