package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
	update "github.com/dalugm/veer/engine/coreupdate"
	"github.com/dalugm/veer/geofile"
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

	snapshot         session.Snapshot
	activeConnection *connectionDetails
	info             engine.Info
	traffic          trafficHistory
	now              time.Time

	version         string
	coreVersionSeq  uint64
	versionChannels map[string]update.Channel
	updates         appUpdate

	geoDir   string
	geoSeq   uint64
	geoFiles []geofile.FileInfo

	page                  Page
	width, height, cursor int
	pendingG              bool
	showHelp              bool
	showDetails           bool
	detailOffset          int
	profileFilter         string
	search                *listSearch
	logs                  logState

	form         *form
	qr           *qrModal
	auth         *authorization
	confirmation string
	pathReading  bool
	pathCancel   context.CancelFunc

	notice              string
	bad, busy, quitting bool
	busyLabel           string
	downloads           *downloadState
	cancelWork          context.CancelFunc
	phase               int
}

type (
	tickMsg   time.Time
	actionMsg struct {
		geoDir     string
		focusID    string
		geoUpdated bool
		err        error
		notice     string
		config     *settings.Config
		closeForm  bool
		info       engine.Info
	}
)

// New loads preferences and creates the terminal model.
func New(ctx context.Context, path string, backend privilege.Backend) (*Model, error) {
	c, err := settings.Load(path)
	if err != nil {
		return nil, err
	}
	m := &Model{
		geoDir:             engine.GeoDirectory(c.EnginePath, settings.GeoDirectory(path)),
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
		snapshot:           backend.Snapshot(),
		version:            "Checking…",
	}
	m.refreshInfo()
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

func (m *Model) refreshInfo() {
	m.info = inspectSelected(m.config)
}

func (m *Model) begin(label string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(m.ctx)
	m.busy = true
	m.busyLabel = label
	m.downloads = nil
	m.cancelWork = cancel
	m.bad = false
	m.notice = label
	return ctx, cancel
}

func inspectSelected(c settings.Config) engine.Info {
	if p, ok := c.Active(); ok {
		info, _ := engine.Inspect(p.Path)
		return info
	}
	return engine.Info{}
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
