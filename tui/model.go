package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
	update "github.com/dalugm/veer/engine/coreupdate"
	"github.com/dalugm/veer/privilege"
	"github.com/dalugm/veer/profile"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

// Page identifies a top-level screen.
type Page int

// Top-level pages appear in navigation order.
const (
	Overview Page = iota
	Profiles
	Logs
	Tools
	Settings
)

var pageNames = []string{"Overview", "Profiles", "Logs", "Tools", "Settings"}

// Model owns terminal navigation, forms and asynchronous session updates.
type Model struct {
	ctx     context.Context
	path    string
	config  settings.Config
	workers jobs

	backend            privilege.Backend
	preflight          func(context.Context, engine.Options) (engine.Info, error)
	checkAuthorization func(context.Context) (bool, error)
	authorize          func(context.Context, []byte) error
	readVersion        func(context.Context, string) (string, error)
	readPaths          func(context.Context, string, bool) ([]string, error)
	subscriptions      profile.Client

	connection connectionState
	profiles   profileState
	geo        geoState
	op         operationState
	traffic    trafficHistory
	now        time.Time

	version         string
	coreVersionSeq  uint64
	versionChannels map[string]update.Channel
	updates         appUpdate

	page          Page
	width, height int
	pendingG      bool
	showHelp      bool
	showDetails   bool
	detailOffset  int
	search        *listSearch
	logs          logState

	form         *form
	qr           *qrModal
	auth         *authorization
	confirmation string
	pathReading  bool
	pathCancel   context.CancelFunc

	notice        string
	bad, quitting bool
	phase         int
}

type operationState struct {
	afterSelection *profileConnect
	busy           bool
	label          string
	downloads      *downloadState
	cancel         context.CancelFunc
}

type tickMsg time.Time

// New loads preferences and creates the terminal model.
func New(ctx context.Context, path string, backend privilege.Backend) (*Model, error) {
	c, err := settings.Load(path)
	if err != nil {
		return nil, err
	}
	m := &Model{
		geo: geoState{
			dir: engine.GeoDirectory(c.EnginePath, settings.GeoDirectory(path)),
		},
		updates:            appUpdate{client: update.New()},
		readVersion:        engine.Version,
		ctx:                ctx,
		preflight:          session.Preflight,
		checkAuthorization: privilege.AuthorizationCached,
		readPaths:          completePaths,
		authorize:          privilege.Authorize,
		path:               path,
		config:             c,
		backend:            backend,
		width:              100,
		height:             32,
		connection:         connectionState{snapshot: backend.Snapshot(), info: inspectSelected(c)},
		version:            "Checking…",
	}
	return m, nil
}

// Init starts session updates and local core/version queries.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(tick(), m.probeVersion(false), m.loadGeoInfo())
}

func tick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) running() bool {
	s := m.backend.Snapshot()
	return s.CleanupPending || (s.State != session.Stopped && s.State != session.Failed)
}

func (m *Model) begin(label string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(m.ctx)
	m.op = operationState{busy: true, label: label, cancel: cancel}
	m.bad = false
	m.notice = label
	return ctx, cancel
}

// Release the foreground controls. A successful Start passes its context
// to the running session, which must outlive the start command.
func (m *Model) finishWork() {
	m.op = operationState{}
}

func (m *Model) cancelOperation() {
	if m.op.cancel == nil {
		return
	}
	// The selection may already be on disk while its completion message is queued.
	m.op.afterSelection = nil
	m.op.cancel()
	m.notice = "Cancelling…"
}

func (m *Model) resize(width, height int) {
	m.width, m.height = width, height
	if m.auth != nil {
		m.auth.input.SetWidth(max(8, min(32, width-22)))
	}
	if m.search != nil {
		m.search.input.SetWidth(max(12, width-8))
	}
	if m.form != nil {
		m.form.resize(width)
	}
}
