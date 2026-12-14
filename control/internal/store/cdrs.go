package store

import (
	"context"
	"strings"
	"time"
)

// CDR is one call leg record from Asterisk (one row per pair of channels).
type CDR struct {
	ID          int64  `json:"id"`
	UniqueID    string `json:"uniqueid"`
	LinkedID    string `json:"linkedid"`
	StartTS     int64  `json:"start_ts"`
	AnswerTS    int64  `json:"answer_ts"`
	EndTS       int64  `json:"end_ts"`
	Duration    int    `json:"duration"`
	Billsec     int    `json:"billsec"`
	Src         string `json:"src"`
	Dst         string `json:"dst"`
	CLID        string `json:"clid"`
	DContext    string `json:"dcontext"`
	Channel     string `json:"channel"`
	DstChannel  string `json:"dstchannel"`
	LastApp     string `json:"lastapp"`
	Disposition string `json:"disposition"` // ANSWERED | NO ANSWER | BUSY | FAILED | CONGESTION
	Direction   string `json:"direction"`   // inbound | outbound | internal
	Recording   string `json:"recording"`   // path relative to the recordings directory
}

const cdrCols = `id,uniqueid,linkedid,start_ts,answer_ts,end_ts,duration,billsec,src,dst,clid,dcontext,channel,dstchannel,lastapp,disposition,direction,recording`

func (s *Store) AddCDR(c *CDR) error {
	res, err := s.DB.Exec(`INSERT INTO cdrs(uniqueid,linkedid,start_ts,answer_ts,end_ts,duration,billsec,src,dst,clid,dcontext,channel,dstchannel,lastapp,disposition,direction,recording)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, c.UniqueID, c.LinkedID, c.StartTS, c.AnswerTS, c.EndTS, c.Duration, c.Billsec,
		c.Src, c.Dst, c.CLID, c.DContext, c.Channel, c.DstChannel, c.LastApp, c.Disposition, c.Direction, c.Recording)
	if err == nil {
		c.ID, _ = res.LastInsertId()
	}
	return err
}

type CDRQuery struct {
	Q         string
	Direction string
	Status    string // answered | missed
	HasRec    bool
	Since     int64
	Limit     int
	Offset    int
}

func (s *Store) ListCDRs(q CDRQuery) ([]CDR, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if q.Q != "" {
		like := "%" + strings.NewReplacer("%", "", "_", "").Replace(q.Q) + "%"
		where = append(where, "(src LIKE ? OR dst LIKE ? OR clid LIKE ? OR channel LIKE ? OR dstchannel LIKE ? OR linkedid=?)")
		args = append(args, like, like, like, like, like, q.Q)
	}
	if q.Direction != "" {
		where = append(where, "direction=?")
		args = append(args, q.Direction)
	}
	switch q.Status {
	case "answered":
		where = append(where, "disposition='ANSWERED'")
	case "missed":
		where = append(where, "disposition<>'ANSWERED'")
	}
	if q.HasRec {
		where = append(where, "recording<>''")
	}
	if q.Since > 0 {
		where = append(where, "start_ts>=?")
		args = append(args, q.Since)
	}
	w := strings.Join(where, " AND ")
	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM cdrs WHERE `+w, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if q.Limit <= 0 || q.Limit > 1000 {
		q.Limit = 50
	}
	rows, err := s.DB.Query(`SELECT `+cdrCols+` FROM cdrs WHERE `+w+` ORDER BY start_ts DESC, id DESC LIMIT ? OFFSET ?`,
		append(args, q.Limit, q.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []CDR{}
	for rows.Next() {
		var c CDR
		if err := rows.Scan(&c.ID, &c.UniqueID, &c.LinkedID, &c.StartTS, &c.AnswerTS, &c.EndTS, &c.Duration, &c.Billsec, &c.Src, &c.Dst,
			&c.CLID, &c.DContext, &c.Channel, &c.DstChannel, &c.LastApp, &c.Disposition, &c.Direction, &c.Recording); err != nil {
			return nil, 0, err
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// RecordingKnown reports whether a recording path belongs to a call record.
func (s *Store) RecordingKnown(path string) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM cdrs WHERE recording=?`, path).Scan(&n)
	return n > 0
}

type CallSummary struct {
	Total    int     `json:"total"`
	Answered int     `json:"answered"`
	Missed   int     `json:"missed"`
	Inbound  int     `json:"inbound"`
	Outbound int     `json:"outbound"`
	Internal int     `json:"internal"`
	AvgTalk  float64 `json:"avg_talk"`
	Minutes  float64 `json:"minutes"`
}

// Summary counts calls (by linked id, so a call through a ring group counts once) since a time.
func (s *Store) Summary(since int64) (CallSummary, error) {
	var c CallSummary
	err := s.DB.QueryRow(`WITH calls AS (
		SELECT linkedid, MAX(disposition='ANSWERED') AS ans, MIN(direction) AS dir, MAX(billsec) AS talk
		FROM cdrs WHERE start_ts>=? GROUP BY CASE WHEN linkedid='' THEN uniqueid ELSE linkedid END)
		SELECT COUNT(*), COALESCE(SUM(ans),0), COALESCE(SUM(dir='inbound'),0), COALESCE(SUM(dir='outbound'),0),
			COALESCE(SUM(dir='internal'),0), COALESCE(AVG(CASE WHEN ans THEN talk END),0), COALESCE(SUM(talk),0)/60.0 FROM calls`, since).
		Scan(&c.Total, &c.Answered, &c.Inbound, &c.Outbound, &c.Internal, &c.AvgTalk, &c.Minutes)
	c.Missed = c.Total - c.Answered
	return c, err
}

type HourBucket struct {
	T        int64 `json:"t"`
	Inbound  int   `json:"inbound"`
	Outbound int   `json:"outbound"`
	Internal int   `json:"internal"`
}

// Hourly counts calls per hour and direction since a time.
func (s *Store) Hourly(since int64) ([]HourBucket, error) {
	rows, err := s.DB.Query(`WITH calls AS (
		SELECT MIN(start_ts) AS ts, MIN(direction) AS dir FROM cdrs WHERE start_ts>=?
		GROUP BY CASE WHEN linkedid='' THEN uniqueid ELSE linkedid END)
		SELECT (ts/3600)*3600 AS h, SUM(dir='inbound'), SUM(dir='outbound'), SUM(dir='internal') FROM calls GROUP BY h ORDER BY h`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byHour := map[int64]HourBucket{}
	for rows.Next() {
		var b HourBucket
		if err := rows.Scan(&b.T, &b.Inbound, &b.Outbound, &b.Internal); err != nil {
			return nil, err
		}
		byHour[b.T] = b
	}
	out := []HourBucket{}
	for h := (since / 3600) * 3600; h <= time.Now().Unix(); h += 3600 {
		b := byHour[h]
		b.T = h
		out = append(out, b)
	}
	return out, rows.Err()
}

// Prune deletes call records older than the retention period and returns
// the recordings they referenced, so the caller can delete the files.
func (s *Store) Prune(ctx context.Context, now time.Time, cdrDays, recDays int) ([]string, error) {
	recCut := now.AddDate(0, 0, -recDays).Unix()
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT recording FROM cdrs WHERE recording<>'' AND start_ts<?`, recCut)
	if err != nil {
		return nil, err
	}
	var recs []string
	for rows.Next() {
		var r string
		if rows.Scan(&r) == nil {
			recs = append(recs, r)
		}
	}
	rows.Close()
	if _, err := s.DB.ExecContext(ctx, `UPDATE cdrs SET recording='' WHERE recording<>'' AND start_ts<?`, recCut); err != nil {
		return nil, err
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM cdrs WHERE start_ts<?`, now.AddDate(0, 0, -cdrDays).Unix())
	return recs, err
}
