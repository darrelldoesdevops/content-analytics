package raw

import "time"

// Reach is one downloaded file of YouTube's channel_reach_combined_a1 report:
// the Reporting API report's id, job and times (Start inclusive, End
// exclusive) and every row. A file with no rows is still kept.
type Reach struct {
	Report, Job, Path           string
	Start, End, Created, ReadAt time.Time
	Rows                        []ReachRow
}

// ReachRow is one row of a reach file. Day is YYYY-MM-DD. Video is empty for
// a deleted video or a channel-level row. CTR is as Google gives it; a number
// Google left empty is nil.
type ReachRow struct {
	Day, Video, TrafficSourceType, TrafficSourceDetail, OperatingSystem, DeviceType string
	Impressions, CTR                                                                *float64
}
