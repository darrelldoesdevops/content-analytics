package youtube

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

// ReachReport is the Reporting API report type the collector keeps.
const ReachReport = "channel_reach_combined_a1"

type reach struct {
	Jobs    []json.RawMessage `json:"jobs,omitempty"`
	Created json.RawMessage   `json:"created,omitempty"`
	Reports []json.RawMessage `json:"reports,omitempty"`
	Files   []reachFile       `json:"files,omitempty"`
}

type reachFile struct {
	Report json.RawMessage `json:"report"`
	CSV    string          `json:"csv"`
}

type reportMeta struct {
	ID           string `json:"id"`
	JobID        string `json:"jobId"`
	ReportTypeID string `json:"reportTypeId"`
	StartTime    string `json:"startTime"`
	EndTime      string `json:"endTime"`
	CreateTime   string `json:"createTime"`
	DownloadURL  string `json:"downloadUrl"`
}

// KeptReachIn is a KeptReach that reads the store in dataDir.
func KeptReachIn(dataDir string) func() (map[string]bool, error) {
	return func() (map[string]bool, error) {
		db, err := store.Open(dataDir)
		if err != nil {
			return nil, err
		}
		defer func() { _ = db.Close() }()
		return store.KeptReach(db)
	}
}

func (c *Collector) readReach(now time.Time, r *response) error {
	if c.KeptReach == nil {
		return nil
	}
	r.Reach = &reach{}
	kept, err := c.KeptReach()
	if err == nil {
		err = c.fetchReach(now, r, kept)
	}
	return c.reachFailed(r, "report "+ReachReport, err)
}

func (c *Collector) reachFailed(r *response, what string, err error) error {
	var skip *pass.SkipError
	if err == nil || errors.As(err, &skip) {
		return err
	}
	r.Failures = append(r.Failures, failure{Report: what, Error: err.Error()})
	_, _ = fmt.Fprintf(c.Log, "youtube: the Reporting API %s failed, so its numbers are not read this pass: %s\n", what, err)
	return nil
}

func (c *Collector) pages(now time.Time, path string, kept *[]json.RawMessage, each func(json.RawMessage) error) error {
	q := url.Values{}
	for range maxPages {
		body, err := c.get(now, c.ReportingURL, path, q)
		if err != nil {
			return err
		}
		*kept = append(*kept, body)
		var page struct {
			Jobs, Reports []json.RawMessage
			NextPageToken string
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for _, item := range append(page.Jobs, page.Reports...) {
			if err := each(item); err != nil {
				return err
			}
		}
		if page.NextPageToken == "" {
			return nil
		}
		q.Set("pageToken", page.NextPageToken)
	}
	return fmt.Errorf("%s: more than %d pages", path, maxPages)
}

func (c *Collector) fetchReach(now time.Time, r *response, kept map[string]bool) error {
	rr := r.Reach
	var job string
	err := c.pages(now, "/jobs", &rr.Jobs, func(item json.RawMessage) error {
		var j struct{ ID, ReportTypeID string }
		if json.Unmarshal(item, &j) == nil && j.ReportTypeID == ReachReport {
			job = j.ID
		}
		return nil
	})
	if err != nil {
		return err
	}
	if job == "" {
		if job, err = c.createJob(now, rr); err != nil {
			return err
		}
	}
	return c.pages(now, "/jobs/"+url.PathEscape(job)+"/reports", &rr.Reports, func(item json.RawMessage) error {
		var m reportMeta
		err := json.Unmarshal(item, &m)
		if err == nil && kept[m.ID] {
			return nil
		}
		var file []byte
		if err == nil {
			file, err = c.download(now, m.DownloadURL)
		}
		f := reachFile{Report: item, CSV: string(file)}
		if err == nil {
			_, err = reachIn(f, now)
		}
		if err != nil {
			return c.reachFailed(r, "reach file "+m.ID, err)
		}
		rr.Files = append(rr.Files, f)
		return nil
	})
}

func (c *Collector) createJob(now time.Time, rr *reach) (string, error) {
	req, err := http.NewRequest(http.MethodPost, c.ReportingURL+"/jobs", strings.NewReader(`{"reportTypeId":"`+ReachReport+`","name":"content-analytics reach"}`))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if rr.Created, err = c.send(now, req, "/jobs"); err != nil {
		return "", err
	}
	var j reportMeta
	if err := json.Unmarshal(rr.Created, &j); err != nil || j.ID == "" {
		return "", fmt.Errorf("the new reach job has no id (%v)", err)
	}
	return j.ID, nil
}

func (c *Collector) download(now time.Time, link string) ([]byte, error) {
	u, err := url.Parse(link)
	base, berr := url.Parse(c.ReportingURL)
	if err != nil || berr != nil || u.Scheme != base.Scheme || u.Host != base.Host {
		return nil, fmt.Errorf("the download URL %q is not on the Reporting API", link)
	}
	req, err := http.NewRequest(http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	return c.send(now, req, "report download")
}

func reachIn(f reachFile, at time.Time) (raw.Reach, error) {
	var m reportMeta
	if err := json.Unmarshal(f.Report, &m); err != nil {
		return raw.Reach{}, err
	}
	r := raw.Reach{Report: m.ID, Job: m.JobID, ReadAt: at}
	var errs [4]error
	r.Start, errs[0] = rfc3339("startTime", m.StartTime)
	r.End, errs[1] = rfc3339("endTime", m.EndTime)
	r.Created, errs[2] = rfc3339("createTime", m.CreateTime)
	r.Rows, errs[3] = reachRows(f.CSV)
	if err := errors.Join(errs[:]...); err != nil || m.ID == "" || !r.End.After(r.Start) {
		return raw.Reach{}, fmt.Errorf("a reach file needs an id, an end after its start and rows (%v)", err)
	}
	return r, nil
}

func rfc3339(name, s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return t, fmt.Errorf("%s %q is not an RFC 3339 time", name, s)
	}
	return t, nil
}

func reachRows(file string) ([]raw.ReachRow, error) {
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(file, "\ufeff"))).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, errors.New("no header row")
	}
	col := map[string]int{}
	for i, h := range records[0] {
		col[h] = i
	}
	for _, name := range []string{"date", "video_id", "traffic_source_type", "video_thumbnail_impressions", "video_thumbnail_impressions_ctr"} {
		if _, ok := col[name]; !ok {
			return nil, fmt.Errorf("no %s column", name)
		}
	}
	var out []raw.ReachRow
	for _, rec := range records[1:] {
		text := func(name string) string {
			if i, ok := col[name]; ok {
				return rec[i]
			}
			return ""
		}
		number := func(name string) (*float64, error) {
			if text(name) == "" {
				return nil, nil
			}
			v, err := strconv.ParseFloat(text(name), 64)
			if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%s %q is not a count or rate", name, text(name))
			}
			return &v, nil
		}
		row := raw.ReachRow{Video: text("video_id"), TrafficSourceType: text("traffic_source_type"), TrafficSourceDetail: text("traffic_source_detail"),
			OperatingSystem: text("operating_system"), DeviceType: text("device_type")}
		var errs [3]error
		day, err := time.Parse("20060102", strings.ReplaceAll(text("date"), "-", ""))
		row.Day, errs[0] = day.Format(time.DateOnly), err
		row.Impressions, errs[1] = number("video_thumbnail_impressions")
		row.CTR, errs[2] = number("video_thumbnail_impressions_ctr")
		if err := errors.Join(errs[:]...); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}
