package stats

import (
	"strconv"

	"github.com/wzshiming/jumpway/app/traffic"
)

// Source is the statistics of the runtime the service reads and manages.
type Source interface {
	Snapshot() traffic.Snapshot
	Summary() traffic.Summary
	Reset()
	Disconnect(id uint64) error
}

// StatsService exposes traffic statistics of the running rules
// #path:"/stats/"#
type StatsService struct {
	source Source
}

// NewStatsService returns the service that reads and manages the statistics of source.
func NewStatsService(source Source) *StatsService {
	return &StatsService{source: source}
}

// Get the traffic statistics of every enabled rule, with their hops, targets and live connections
// #route:"GET /"#
func (s *StatsService) Get() (snapshot *traffic.Snapshot, err error) {
	current := s.source.Snapshot()
	return &current, nil
}

// GetSummary gets the totals of every enabled rule, without their hops, targets and live connections
// #route:"GET /summary"#
func (s *StatsService) GetSummary() (summary *traffic.Summary, err error) {
	current := s.source.Summary()
	return &current, nil
}

// Reset all traffic statistics
// #route:"DELETE /"#
func (s *StatsService) Reset() (err error) {
	s.source.Reset()
	return nil
}

// Disconnect closes one current connection
// #route:"DELETE /connections/{id}"#
func (s *StatsService) Disconnect(id string /* #name:"id"# */) (err error) {
	parsed, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return err
	}
	return s.source.Disconnect(parsed)
}
