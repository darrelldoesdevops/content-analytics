package fakeyoutube

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

const reachHeader = "date,channel_id,video_id,traffic_source_type,traffic_source_detail,operating_system,device_type,video_thumbnail_impressions,video_thumbnail_impressions_ctr\n"

var (
	reportTypes  = []string{"channel_reach_basic_a1", "channel_reach_combined_a1"}
	reportParams = []string{"createdAfter", "startTimeAtOrAfter", "startTimeBefore", "pageSize", "pageToken"}
)

type reportingJob struct {
	ID           string `json:"id"`
	ReportTypeID string `json:"reportTypeId"`
	Name         string `json:"name"`
	CreateTime   string `json:"createTime"`
}

// ReportingURL is the YouTube Reporting API's base.
func (s *Server) ReportingURL() string { return s.URL + "/v1" }

// Created is how many reporting jobs the server has made.
func (s *Server) Created() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.created)
}

// Downloads is the id of every report file the server has served, in order.
func (s *Server) Downloads() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.downloads)
}

func (s *Server) reporting(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/jobs", s.authed(s.listJobs))
	mux.HandleFunc("POST /v1/jobs", s.authed(s.createJob))
	mux.HandleFunc("GET /v1/jobs/{job}/reports", s.authed(s.listReports))
	mux.HandleFunc("GET /v1/media/jobs/{job}/reports/{report}", s.authed(s.download))
}

func reportingError(w http.ResponseWriter, code int, status, message string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"code": code, "message": message, "status": status}})
}

func (s *Server) jobs() ([]reportingJob, error) {
	var f struct{ Jobs []reportingJob }
	_, err := s.load("reach-jobs.json", &f)
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(f.Jobs, s.created...), err
}

func (s *Server) listJobs(w http.ResponseWriter, _ *http.Request) {
	jobs, err := s.jobs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	var j reportingJob
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&j); err != nil || j.ID != "" || j.CreateTime != "" || !slices.Contains(reportTypes, j.ReportTypeID) {
		reportingError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "The query is not supported: only a documented reportTypeId and a name may be given.")
		return
	}
	jobs, err := s.jobs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if slices.ContainsFunc(jobs, func(o reportingJob) bool { return o.ReportTypeID == j.ReportTypeID }) {
		reportingError(w, http.StatusConflict, "ALREADY_EXISTS", "Job already exists.")
		return
	}
	s.mu.Lock()
	j.ID, j.CreateTime = fmt.Sprintf("made-up-job-%d", len(s.created)+1), s.now().UTC().Format(time.RFC3339)
	s.created = append(s.created, j)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, j)
}

func (s *Server) jobReports(w http.ResponseWriter, job string) ([]map[string]string, bool) {
	jobs, err := s.jobs()
	var f struct{ Reports []map[string]string }
	if err == nil {
		_, err = s.load("reach-reports.json", &f)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return nil, false
	}
	if !slices.ContainsFunc(jobs, func(j reportingJob) bool { return j.ID == job }) {
		reportingError(w, http.StatusNotFound, "NOT_FOUND", "Requested entity was not found.")
		return nil, false
	}
	var out []map[string]string
	for _, r := range f.Reports {
		if r["jobId"] == job && r["createTime"] <= s.now().UTC().Format(time.RFC3339) {
			r["downloadUrl"] = s.URL + "/v1/media/jobs/" + job + "/reports/" + r["id"] + "?alt=media"
			out = append(out, r)
		}
	}
	return out, true
}

func (s *Server) listReports(w http.ResponseWriter, r *http.Request) {
	for k := range r.URL.Query() {
		if !slices.Contains(reportParams, k) {
			reportingError(w, http.StatusBadRequest, "INVALID_ARGUMENT", "The query is not supported: jobs.reports.list has no parameter "+k+".")
			return
		}
	}
	all, ok := s.jobReports(w, r.PathValue("job"))
	if !ok {
		return
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
	end := min(start+pageSize, len(all))
	body := map[string]any{"reports": all[min(start, end):end]}
	if end < len(all) {
		body["nextPageToken"] = strconv.Itoa(end)
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	all, ok := s.jobReports(w, r.PathValue("job"))
	id := r.PathValue("report")
	if !ok {
		return
	}
	if !slices.ContainsFunc(all, func(r map[string]string) bool { return r["id"] == id }) || filepath.Base(id) != id {
		reportingError(w, http.StatusNotFound, "NOT_FOUND", "Requested entity was not found.")
		return
	}
	b, err := os.ReadFile(filepath.Join(s.dir, "reach-"+id+".csv"))
	if os.IsNotExist(err) {
		b, err = []byte(reachHeader), nil
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	s.downloads = append(s.downloads, id)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(b)
}
