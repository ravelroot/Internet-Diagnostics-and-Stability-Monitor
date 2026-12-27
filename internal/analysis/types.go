package analysis

import (
	"time"

	"sismo/internal/model"
)

type TargetSeries struct {
	Target  model.Target
	Samples []model.PingSample
}

type AppSeries struct {
	App     model.App
	Samples []model.TrafficSample
}

type Input struct {
	Session    model.Session
	Targets    []TargetSeries
	Link       []model.LinkSample
	DNS        []model.DNSSample
	Apps       []AppSeries
	SpeedTests []model.SpeedTest
	PlanDown   float64
	PlanUp     float64
}

type IncidentKind string

const (
	KindOutage  IncidentKind = "outage"
	KindLoss    IncidentKind = "loss"
	KindLatency IncidentKind = "latency"
	KindJitter  IncidentKind = "jitter"
	KindDNS     IncidentKind = "dns"
	KindLocal   IncidentKind = "local"
)

type Origin string

const (
	OriginLocal      Origin = "local"
	OriginCongestion Origin = "congestion"
	OriginISP        Origin = "isp"
	OriginRoute      Origin = "route"
	OriginDNS        Origin = "dns"
	OriginUnknown    Origin = "unknown"
)

type Incident struct {
	Kind         IncidentKind `json:"kind"`
	Origin       Origin       `json:"origin"`
	Severity     int          `json:"severity"`
	From         int          `json:"from"`
	To           int          `json:"to"`
	Seconds      int          `json:"seconds"`
	StartedAt    time.Time    `json:"startedAt"`
	PeakMS       float64      `json:"peakMs"`
	LossPct      float64      `json:"lossPct"`
	LinkUsagePct float64      `json:"linkUsagePct"`
	AppID        int64        `json:"appId"`
	AppName      string       `json:"appName"`
	AppSharePct  float64      `json:"appSharePct"`
	Title        string       `json:"title"`
	Explanation  string       `json:"explanation"`
}

type TargetStats struct {
	Target     model.Target `json:"target"`
	Sent       int          `json:"sent"`
	Lost       int          `json:"lost"`
	LossPct    float64      `json:"lossPct"`
	Min        float64      `json:"min"`
	Avg        float64      `json:"avg"`
	Median     float64      `json:"median"`
	P95        float64      `json:"p95"`
	P99        float64      `json:"p99"`
	Max        float64      `json:"max"`
	Jitter     float64      `json:"jitter"`
	Responsive bool         `json:"responsive"`
}

type DNSStats struct {
	Queries   int     `json:"queries"`
	Failures  int     `json:"failures"`
	FailedPct float64 `json:"failedPct"`
	Median    float64 `json:"median"`
	P95       float64 `json:"p95"`
}

type Verdict string

const (
	VerdictCulprit Verdict = "culprit"
	VerdictSuspect Verdict = "suspect"
	VerdictHeavy   Verdict = "heavy"
	VerdictClear   Verdict = "clear"
)

type AppReport struct {
	App             model.App `json:"app"`
	Down            int64     `json:"down"`
	Up              int64     `json:"up"`
	Local           int64     `json:"local"`
	SharePct        float64   `json:"sharePct"`
	PeakMbps        float64   `json:"peakMbps"`
	ActiveSeconds   int       `json:"activeSeconds"`
	Retransmits     int64     `json:"retransmits"`
	LatencyActive   float64   `json:"latencyActive"`
	LatencyInactive float64   `json:"latencyInactive"`
	Incidents       int       `json:"incidents"`
	Verdict         Verdict   `json:"verdict"`
	Explanation     string    `json:"explanation"`
	Spark           []float64 `json:"spark"`
}

type Usage struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Level  string `json:"level"`
	Reason string `json:"reason"`
}

type Advice struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Why      string   `json:"why"`
	Steps    []string `json:"steps"`
	RemedyID string   `json:"remedyId"`
	Priority int      `json:"priority"`
}

type SpeedSummary struct {
	Tests       int     `json:"tests"`
	DownAvg     float64 `json:"downAvg"`
	DownMin     float64 `json:"downMin"`
	DownMax     float64 `json:"downMax"`
	UpAvg       float64 `json:"upAvg"`
	UpMin       float64 `json:"upMin"`
	UpMax       float64 `json:"upMax"`
	LoadedMS    float64 `json:"loadedMs"`
	IdleMS      float64 `json:"idleMs"`
	BloatGrade  string  `json:"bloatGrade"`
	PlanDownPct float64 `json:"planDownPct"`
	PlanUpPct   float64 `json:"planUpPct"`
}

type Trace struct {
	StepSeconds int        `json:"stepSeconds"`
	Latency     []*float64 `json:"latency"`
	Gateway     []*float64 `json:"gateway"`
	Loss        []float64  `json:"loss"`
	Down        []float64  `json:"down"`
	Up          []float64  `json:"up"`
	Signal      []int      `json:"signal"`
	Testing     []bool     `json:"testing"`
}

type Report struct {
	Session         model.Session     `json:"session"`
	Seconds         int               `json:"seconds"`
	Measured        int               `json:"measured"`
	Baseline        float64           `json:"baseline"`
	Threshold       float64           `json:"threshold"`
	Latency         TargetStats       `json:"latency"`
	Targets         []TargetStats     `json:"targets"`
	DNS             DNSStats          `json:"dns"`
	Incidents       []Incident        `json:"incidents"`
	BadSeconds      int               `json:"badSeconds"`
	OutageSeconds   int               `json:"outageSeconds"`
	AvailabilityPct float64           `json:"availabilityPct"`
	MOS             float64           `json:"mos"`
	Speed           SpeedSummary      `json:"speed"`
	SpeedTests      []model.SpeedTest `json:"speedTests"`
	Apps            []AppReport       `json:"apps"`
	TotalDown       int64             `json:"totalDown"`
	TotalUp         int64             `json:"totalUp"`
	Usages          []Usage           `json:"usages"`
	Advice          []Advice          `json:"advice"`
	Score           int               `json:"score"`
	Grade           string            `json:"grade"`
	Headline        string            `json:"headline"`
	Summary         string            `json:"summary"`
	ISPText         string            `json:"ispText"`
	Trace           Trace             `json:"trace"`
}
