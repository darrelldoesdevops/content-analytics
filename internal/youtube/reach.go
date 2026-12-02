package youtube

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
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
		err = c.fetchReach(now, r.Reach, kept)
	}
	var skip *pass.SkipError
	if err == nil || errors.As(err, &skip) {
		return err
	}
	f := failure{Report: "reporting " + ReachReport, Error: err.Error()}
	r.Failures = append(r.Failures, f)
	_, _ = fmt.Fprintf(c.Log, "youtube: the Reporting API report %s failed, so its numbers are not read this pass: %s\n", ReachReport, f.Error)
	return nil
}

func (c *Collector) pages(now time.Time, path string, kept *[]json.RawMessage, each func(json.RawMessage) (bool, error)) error {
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
			if done, err := each(item); done || err != nil {
				return err
			}
		}
		if page.NextPageToken == "" {
			return nil
		}
		q.Set("pageToken", page.NextPageToken)
	}
	return nil
}

func (c *Collector) fetchReach(now time.Time, rr *reach, kept map[string]bool) error {
	var job string
	err := c.pages(now, "/jobs", &rr.Jobs, func(item json.RawMessage) (bool, error) {
		var j reportMeta
		err := json.Unmarshal(item, &j)
		if j.ReportTypeID == ReachReport && j.ID != "" {
			job = j.ID
		}
		return job != "", err
	})
	if err == nil && job == "" {
		job, err = c.createJob(now, rr)
	}
	if err != nil {
		return err
	}
	return c.pages(now, "/jobs/"+url.PathEscape(job)+"/reports", &rr.Reports, func(item json.RawMessage) (bool, error) {
		var m reportMeta
		if err := json.Unmarshal(item, &m); err != nil || m.ID == "" || kept[m.ID] {
			return false, err
		}
		file, err := c.download(now, m.DownloadURL)
		if err != nil {
			return false, fmt.Errorf("report %s: %w", m.ID, err)
		}
		rr.Files = append(rr.Files, reachFile{Report: item, CSV: string(file)})
		kept[m.ID] = true
		return false, nil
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

func reachIn(files []reachFile, at time.Time) ([]raw.Reach, error) {
	var out []raw.Reach
	for _, f := range files {
		var m reportMeta
		if err := json.Unmarshal(f.Report, &m); err != nil {
			return nil, fmt.Errorf("reach report: %w", err)
		}
		r := raw.Reach{Report: m.ID, Job: m.JobID, ReadAt: at}
		var errs [4]error
		r.Start, errs[0] = time.Parse(time.RFC3339, m.StartTime)
		r.End, errs[1] = time.Parse(time.RFC3339, m.EndTime)
		r.Created, errs[2] = time.Parse(time.RFC3339, m.CreateTime)
		r.Rows, errs[3] = reachRows(f.CSV)
		if err := errors.Join(errs[:]...); err != nil || m.ID == "" || !r.End.After(r.Start) {
			return nil, fmt.Errorf("reach report %q needs an id, an end after its start and rows (%v)", m.ID, err)
		}
		out = append(out, r)
	}
	return out, nil
}

func reachRows(file string) ([]raw.ReachRow, error) {
	records, err := csv.NewReader(strings.NewReader(file)).ReadAll()
	if err != nil || len(records) == 0 {
		return nil, err
	}
	col := map[string]int{}
	for i, h := range records[0] {
		col[strings.ToLower(strings.TrimSpace(h))] = i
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
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		number := func(name string) (*float64, error) {
			v, err := strconv.ParseFloat(text(name), 64)
			if text(name) == "" {
				return nil, nil
			}
			if err != nil || v < 0 {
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
