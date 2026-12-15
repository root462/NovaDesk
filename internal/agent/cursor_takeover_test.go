package agent

import "testing"

func TestCursorRowHasTakeoverWiring(t *testing.T) {
	a := cursor(t.TempDir())
	if a.Takeover == nil {
		t.Fatal("cursor row has no takeover hook")
	}
	if !a.ListsModels {
		t.Fatal("cursor row doesn't take its model menu from the catalog")
	}
	if a.Notice == nil || a.Notice() == "" {
		t.Fatal("cursor row has no restart notice")
	}
}

func TestCursorTakeoverLifecycle(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	a := cursor(t.TempDir())
	installed, wired, connects, disconnects := false, false, 0, 0
	a.Takeover = &TakeoverConnection{
		Installed:  func() bool { return installed },
		Wired:      func() bool { return wired },
		Connect:    func() error { connects++; wired = true; return nil },
		Disconnect: func() error { disconnects++; wired = false; return nil },
	}
	if a.Detected() {
		t.Fatal("not installed yet, but detected")
	}
	installed = true
	if !a.Detected() {
		t.Fatal("installed takeover app isn't detected")
	}
	if a.Wired() {
		t.Fatal("wired before connect")
	}
	how, err := a.ConnectHow()
	if err != nil || how.How != "takeover" || connects != 1 || !a.Wired() {
		t.Fatalf("ConnectHow = %+v err %v connects %d wired %v", how, err, connects, a.Wired())
	}
	how, err = a.ConnectHow()
	if err != nil || how.How != "kept" || connects != 1 {
		t.Fatalf("second ConnectHow = %+v err %v connects %d", how, err, connects)
	}
	if !a.Wired() {
		t.Fatal("not wired after connect")
	}
	if err := a.Disconnect(); err != nil || disconnects != 1 || a.Wired() {
		t.Fatalf("Disconnect err %v disconnects %d wired %v", err, disconnects, a.Wired())
	}
	if !a.Disconnected() {
		t.Fatal("Disconnect didn't mark the agent disconnected")
	}
	if _, err := a.ConnectHow(); err != nil {
		t.Fatal(err)
	}
	if a.Disconnected() {
		t.Fatal("ConnectHow left the disconnected mark")
	}
}
