package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func TestSidebarLocationsReorderAndPinPersist(t *testing.T) {
	app, eng, _, sshHost, daemonHost, _ := newGlobalSidebarTestApp(t, nil)
	app.SetChromePlatform("darwin")
	app.macVolumes = []macVolumeInfo{{Name: "Macintosh HD", Path: "/", Kind: macVolumeInternal}}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	ids := app.sidebarOrderedLocationIDs()
	indexOf := func(list []string, id string) int {
		for i, item := range list {
			if item == id {
				return i
			}
		}
		return -1
	}
	volID := sidebarVolumeLocationID("/")
	sshID := sidebarRemoteLocationID(sshHost.id)
	daemonID := sidebarRemoteLocationID(daemonHost.id)
	if indexOf(ids, sidebarICloudLocationID) < 0 || indexOf(ids, volID) < 0 || indexOf(ids, sshID) < 0 ||
		indexOf(ids, daemonID) < 0 || indexOf(ids, sidebarSpaceLocationID) < 0 {
		t.Fatalf("expected Locations entries for local, remote, and Space; got %v", ids)
	}
	if !(indexOf(ids, volID) < indexOf(ids, sshID) && indexOf(ids, sshID) < indexOf(ids, daemonID)) {
		t.Fatalf("unexpected default order: %v", ids)
	}

	// Drag the daemon device above the mounted volume using pointer input.
	volRect, ok := tt.Find("Macintosh HD")
	if !ok {
		t.Fatal("could not find Macintosh HD row")
	}
	nasRect, ok := tt.Find("nas")
	if !ok {
		t.Fatal("could not find nas row")
	}
	startX, startY := nasRect.X+nasRect.W/2, nasRect.Y+nasRect.H/2
	endX, endY := volRect.X+volRect.W/2, volRect.Y+2
	tt.Press(startX, startY)
	tt.Move(startX, startY-12)
	tt.Move(endX, endY)
	tt.Frame()
	tt.Release(endX, endY)
	tt.Frame()

	ids = app.sidebarOrderedLocationIDs()
	if !(indexOf(ids, daemonID) < indexOf(ids, volID)) {
		t.Fatalf("drag did not move remote device before volume: %v", ids)
	}
	if !(indexOf(ids, volID) < indexOf(ids, sshID)) {
		t.Fatalf("dragging a row before volume should keep unrelated rows in relative order: %v", ids)
	}

	// Pin a location via its context menu; pinned entries sort to the top and persist.
	if err := tt.RightClick("nas"); err != nil {
		t.Fatalf("right-click remote location: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("sidebar.pin_location")); err != nil {
		t.Fatalf("choose pin: %v", err)
	}
	tt.Frame()
	order, pinned := eng.SidebarLocationsSnapshot()
	if len(pinned) != 1 || pinned[0] != daemonID || len(order) == 0 || order[0] != daemonID {
		t.Fatalf("pin did not persist at top: order=%v pinned=%v", order, pinned)
	}
	if ids = app.sidebarOrderedLocationIDs(); ids[0] != daemonID {
		t.Fatalf("pinned location should render first, got %v", ids)
	}
	if !tt.HasText(app.t("sidebar.location_pinned_tip")) {
		t.Fatalf("expected pinned marker tooltip; texts=%v", tt.Texts())
	}

	// Dragging an unpinned row above a pinned row promotes it into the pinned group.
	app.reorderSidebarLocation(sshID, daemonID, false)
	order, pinned = eng.SidebarLocationsSnapshot()
	if order[0] != sshID || len(pinned) != 2 || pinned[0] != sshID || pinned[1] != daemonID {
		t.Fatalf("cross-boundary drag should pin dragged row at top: order=%v pinned=%v", order, pinned)
	}

	// Unpin via context menu moves the item below remaining pinned rows.
	tt.Frame()
	if err := tt.RightClick("linux-box"); err != nil {
		t.Fatalf("right-click pinned remote location: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("sidebar.unpin_location")); err != nil {
		t.Fatalf("choose unpin: %v", err)
	}
	tt.Frame()
	order, pinned = eng.SidebarLocationsSnapshot()
	if len(pinned) != 1 || pinned[0] != daemonID || order[0] != daemonID {
		t.Fatalf("unpin should leave other pinned item on top: order=%v pinned=%v", order, pinned)
	}
	if ids = app.sidebarOrderedLocationIDs(); ids[0] != daemonID || ids[1] != sshID {
		t.Fatalf("unpinned row should move to first unpinned slot: %v", ids)
	}

	// Dropping unpinned Space below a pinned row places it at the start of the
	// unpinned group without adding a pin; pinning it then moves it to the top.
	app.reorderSidebarLocation(sidebarSpaceLocationID, daemonID, true)
	order, pinned = eng.SidebarLocationsSnapshot()
	if len(pinned) != 1 || pinned[0] != daemonID || order[0] != daemonID || order[1] != sidebarSpaceLocationID {
		t.Fatalf("dropping unpinned Space below pinned row should keep it unpinned after daemon: order=%v pinned=%v", order, pinned)
	}
	app.setSidebarLocationPinned(sidebarSpaceLocationID, true)
	order, pinned = eng.SidebarLocationsSnapshot()
	if order[0] != sidebarSpaceLocationID || pinned[0] != sidebarSpaceLocationID {
		t.Fatalf("pinning Space should move it to the very top: order=%v pinned=%v", order, pinned)
	}

	// Dragging a pinned item below an unpinned item moves it into the unpinned group.
	app.reorderSidebarLocation(daemonID, volID, true)
	order, pinned = eng.SidebarLocationsSnapshot()
	if len(pinned) != 1 || pinned[0] != sidebarSpaceLocationID {
		t.Fatalf("dragging pinned row below unpinned rows should unpin it: order=%v pinned=%v", order, pinned)
	}
	if indexOf(order, daemonID) <= indexOf(order, volID) {
		t.Fatalf("dragged row should land after volume: order=%v", order)
	}
}

func TestSidebarRemoteConnectionPopoverOnHover(t *testing.T) {
	app, eng, _, _, _, _ := newGlobalSidebarTestApp(t, nil)
	relay := &offlineTestProvider{
		stubRemoteProvider: &stubRemoteProvider{
			id:      "relay-host",
			name:    "RelayBox",
			kind:    "daemon",
			homeDir: "/srv/relay",
			online:  true,
		},
		path: provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: provider.ConnectionPathNotSameLAN},
	}
	eng.Registry.Register(relay)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, hidden := range []string{app.t("device.connect_badge"), app.t("settings.path_relay")} {
		if tt.HasText(hidden) {
			t.Fatalf("connection badge %q should not render inline before hover; texts=%v", hidden, tt.Texts())
		}
	}

	rect, ok := tt.Find("RelayBox")
	if !ok {
		t.Fatalf("could not find RelayBox row; texts=%v", tt.Texts())
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	for _, want := range []string{
		app.t("device.connect_badge"),
		app.t("settings.path_relay"),
		app.connectionPathReasonLabel(provider.ConnectionPathNotSameLAN),
		app.t("sidebar.conn_type"),
		app.t("sidebar.conn_status"),
		app.t("sidebar.conn_link"),
		app.t("sidebar.conn_folder"),
		app.t("device.online"),
		"/srv/relay",
	} {
		if !tt.HasText(want) {
			t.Fatalf("connection popover missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Moving away hides the popover.
	tt.Move(1000, 650)
	tt.Frame()
	if tt.HasText(app.t("settings.path_relay")) {
		t.Fatalf("connection popover should hide after pointer leaves row; texts=%v", tt.Texts())
	}

	relay.path = provider.ConnectionPath{Mode: provider.ConnectionPathLAN, Address: "192.168.1.20"}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	for _, want := range []string{app.t("settings.path_lan"), "192.168.1.20"} {
		if !tt.HasText(want) {
			t.Fatalf("LAN connection popover missing %q; texts=%v", want, tt.Texts())
		}
	}
}
