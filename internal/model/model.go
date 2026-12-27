package model

import "time"

type TargetKind string

const (
	TargetGateway  TargetKind = "gateway"
	TargetISP      TargetKind = "isp"
	TargetInternet TargetKind = "internet"
)

type Target struct {
	ID      int64      `json:"id"`
	Kind    TargetKind `json:"kind"`
	Address string     `json:"address"`
	Label   string     `json:"label"`
}

type Adapter struct {
	Index       int      `json:"index"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Kind        string   `json:"kind"`
	LinkMbps    float64  `json:"linkMbps"`
	Address     string   `json:"address"`
	Gateway     string   `json:"gateway"`
	DNS         []string `json:"dns"`
	DHCP        bool     `json:"dhcp"`
	WiFi        *WiFi    `json:"wifi,omitempty"`
}

type WiFi struct {
	SSID     string  `json:"ssid"`
	Signal   int     `json:"signal"`
	Channel  int     `json:"channel"`
	Band     string  `json:"band"`
	Standard string  `json:"standard"`
	RxMbps   float64 `json:"rxMbps"`
	TxMbps   float64 `json:"txMbps"`
}

const (
	AdapterEthernet = "ethernet"
	AdapterWiFi     = "wifi"
	AdapterMobile   = "mobile"
	AdapterVPN      = "vpn"
	AdapterOther    = "other"
)

type LinkSample struct {
	Second  int
	Down    float64
	Up      float64
	Signal  int
	Testing bool
}

type PingSample struct {
	TargetID int64
	Second   int
	RTT      float64
	Lost     bool
}

type DNSSample struct {
	Second int
	MS     float64
	Failed bool
}

type AppKind string

const (
	AppProgram AppKind = "program"
	AppSystem  AppKind = "system"
)

type App struct {
	ID        int64   `json:"id"`
	Key       string  `json:"key"`
	Name      string  `json:"name"`
	Publisher string  `json:"publisher"`
	Path      string  `json:"path"`
	Kind      AppKind `json:"kind"`
}

type TrafficSample struct {
	AppID       int64
	Slot        int
	Down        int64
	Up          int64
	Local       int64
	Retransmits int64
}

const SlotSeconds = 5

type SessionStatus string

const (
	SessionRunning     SessionStatus = "running"
	SessionCompleted   SessionStatus = "completed"
	SessionStopped     SessionStatus = "stopped"
	SessionInterrupted SessionStatus = "interrupted"
)

type Session struct {
	ID             int64         `json:"id"`
	StartedAt      time.Time     `json:"startedAt"`
	EndedAt        time.Time     `json:"endedAt"`
	PlannedSeconds int           `json:"plannedSeconds"`
	ElapsedSeconds int           `json:"elapsedSeconds"`
	Status         SessionStatus `json:"status"`
	Adapter        Adapter       `json:"adapter"`
	ISP            string        `json:"isp"`
	PerApp         bool          `json:"perApp"`
	Score          int           `json:"score"`
	Grade          string        `json:"grade"`
	Incidents      int           `json:"incidents"`
}

type SpeedTest struct {
	ID           int64     `json:"id"`
	SessionID    int64     `json:"sessionId"`
	StartedAt    time.Time `json:"startedAt"`
	Provider     string    `json:"provider"`
	Server       string    `json:"server"`
	Location     string    `json:"location"`
	ISP          string    `json:"isp"`
	Connection   string    `json:"connection"`
	Mode         string    `json:"mode"`
	PingMS       float64   `json:"pingMs"`
	JitterMS     float64   `json:"jitterMs"`
	LossPct      float64   `json:"lossPct"`
	DownMbps     float64   `json:"downMbps"`
	UpMbps       float64   `json:"upMbps"`
	LoadedDownMS float64   `json:"loadedDownMs"`
	LoadedUpMS   float64   `json:"loadedUpMs"`
	BytesUsed    int64     `json:"bytesUsed"`
	Second       int       `json:"second"`
}

type RemedyRun struct {
	ID         int64     `json:"id"`
	RemedyID   string    `json:"remedyId"`
	SessionID  int64     `json:"sessionId"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	Outcome    string    `json:"outcome"`
	Message    string    `json:"message"`
	BeforeMS   float64   `json:"beforeMs"`
	AfterMS    float64   `json:"afterMs"`
	BeforeLoss float64   `json:"beforeLoss"`
	AfterLoss  float64   `json:"afterLoss"`
	UndoData   string    `json:"-"`
	Undoable   bool      `json:"undoable"`
	UndoneAt   time.Time `json:"undoneAt"`
}

type Settings struct {
	Theme         string  `json:"theme"`
	View          string  `json:"view"`
	PlanDown      float64 `json:"planDown"`
	PlanUp        float64 `json:"planUp"`
	RedactReports bool    `json:"redactReports"`
	RetentionDays int     `json:"retentionDays"`
	MidTests      bool    `json:"midTests"`
}

func DefaultSettings() Settings {
	return Settings{Theme: "system", View: "simple", RedactReports: true, RetentionDays: 90, MidTests: true}
}
