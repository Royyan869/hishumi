// Package application provides SLA metrics aggregation for admin dashboard.
package application

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"
	supportEntity "github.com/hishumi/backend/internal/governance/support/entity"
	supportRepo "github.com/hishumi/backend/internal/governance/support/repository"
	"github.com/hishumi/backend/pkg/db"
)

// SLAService aggregates SLA metrics from support tickets.
type SLAService struct {
	transactor  Transactor
	supportRepo supportRepo.Repository
}

// NewSLAService creates a new SLA service.
func NewSLAService(
	transactor Transactor,
	supportRepo supportRepo.Repository,
) *SLAService {
	return &SLAService{
		transactor:  transactor,
		supportRepo: supportRepo,
	}
}

// SLAMetrics contains aggregated SLA metrics with trends and health.
type SLAMetrics struct {
	Support          *SLAMetricBreakdown       `json:"support"`
	AdminPerformance []AdminPerformanceMetrics `json:"admin_performance"`
	SystemHealth     SystemHealthStatus        `json:"system_health"`
	Trends           *TrendComparison          `json:"trends,omitempty"`
	GeneratedAt      time.Time                 `json:"generated_at"`
}

// SLAMetricBreakdown contains enhanced SLA metrics for a domain.
type SLAMetricBreakdown struct {
	// Timing metrics
	AvgFirstResponseTime *time.Duration `json:"avg_first_response_time"`
	P95FirstResponseTime *time.Duration `json:"p95_first_response_time"`
	AvgResolutionTime    *time.Duration `json:"avg_resolution_time"`
	P95ResolutionTime    *time.Duration `json:"p95_resolution_time"`

	// Status metrics
	OverdueRate  float64 `json:"overdue_rate"`
	OverdueCount int64   `json:"overdue_count"`
	TotalCount   int64   `json:"total_count"`

	// Context metrics
	ActiveCount   int64 `json:"active_count"`
	ResolvedCount int64 `json:"resolved_count"`

	// Health status
	HealthStatus string `json:"health_status"` // "good", "warning", "critical"
}

// AdminPerformanceMetrics contains per-admin SLA metrics with health.
type AdminPerformanceMetrics struct {
	AdminID           uuid.UUID      `json:"admin_id"`
	AvgResponseTime   *time.Duration `json:"avg_response_time"`
	P95ResponseTime   *time.Duration `json:"p95_response_time"`
	AvgResolutionTime *time.Duration `json:"avg_resolution_time"`
	P95ResolutionTime *time.Duration `json:"p95_resolution_time"`
	OverdueCount      int64          `json:"overdue_count"`
	OverdueRate       float64        `json:"overdue_rate"`
	HandledTickets    int64          `json:"handled_tickets"`
	ActiveWorkload    int64          `json:"active_workload"`
	HealthStatus      string         `json:"health_status"`
}

// SystemHealthStatus represents overall system health.
type SystemHealthStatus struct {
	Status string   `json:"status"` // "good", "warning", "critical"
	Score  float64  `json:"score"`  // 0-100
	Issues []string `json:"issues,omitempty"`
}

// TrendComparison contains metrics for trend analysis.
type TrendComparison struct {
	Last24Hours          *SLAMetricBreakdown `json:"last_24_hours"`
	Previous24Hours      *SLAMetricBreakdown `json:"previous_24_hours"`
	ResponseTimeChange   float64             `json:"response_time_change"`   // percentage
	ResolutionTimeChange float64             `json:"resolution_time_change"` // percentage
	OverdueRateChange    float64             `json:"overdue_rate_change"`    // percentage
}

// GetSLAMetrics returns aggregated SLA metrics with enhanced analytics.
func (s *SLAService) GetSLAMetrics(ctx context.Context) (*SLAMetrics, error) {
	var supportMetrics *SLAMetricBreakdown
	var adminPerf []AdminPerformanceMetrics
	var trends *TrendComparison

	// Query metrics within a transaction for consistency
	err := s.transactor.WithTx(ctx, func(tx db.Tx) error {
		var err error

		// Get current period metrics
		supportMetrics, err = s.computeSupportMetrics(ctx, tx, time.Now().Add(-24*time.Hour), nil)
		if err != nil {
			return err
		}

		// Get admin performance
		adminPerf, err = s.computeAdminPerformance(ctx, tx)
		if err != nil {
			return err
		}

		// Compute trends
		trends, err = s.computeTrends(ctx, tx)
		if err != nil {
			return err // Non-fatal, can continue
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	// Compute system health
	systemHealth := s.computeSystemHealth(supportMetrics, adminPerf)

	return &SLAMetrics{
		Support:          supportMetrics,
		AdminPerformance: adminPerf,
		SystemHealth:     systemHealth,
		Trends:           trends,
		GeneratedAt:      time.Now(),
	}, nil
}

// computeSupportMetrics calculates enhanced SLA metrics for support tickets.
func (s *SLAService) computeSupportMetrics(ctx context.Context, tx db.Tx, since time.Time, until *time.Time) (*SLAMetricBreakdown, error) {
	// Get all tickets
	tickets, err := s.supportRepo.ListTickets(ctx, tx, nil, nil, nil, 1000)
	if err != nil {
		return nil, err
	}

	// Filter by time range if specified
	var filteredTickets []*supportEntity.Ticket
	if !since.IsZero() {
		for _, ticket := range tickets {
			if until != nil && ticket.ResolvedAt != nil && ticket.ResolvedAt.After(*until) {
				continue
			}
			if ticket.CreatedAt.After(since) || ticket.ResolvedAt != nil && ticket.ResolvedAt.After(since) {
				filteredTickets = append(filteredTickets, ticket)
			}
		}
	} else {
		filteredTickets = tickets
	}

	// Batch-fetch status events for all tickets (single query, no N+1)
	ticketIDs := make([]uuid.UUID, len(filteredTickets))
	for i, t := range filteredTickets {
		ticketIDs[i] = t.ID
	}
	eventsByTicket, err := s.supportRepo.ListStatusEventsForTickets(ctx, tx, ticketIDs)
	if err != nil {
		// Fallback: use empty events — SLA will show wall-clock (degraded but non-fatal)
		eventsByTicket = make(map[uuid.UUID][]*supportEntity.Event)
	}

	// Batch-fetch first admin response timestamps for SLA-F04 (single query,
	// no N+1). Missing entries mean "no admin response yet".
	firstAdminResponses, err := s.supportRepo.ListFirstAdminResponsesByTicketIDs(ctx, tx, ticketIDs)
	if err != nil {
		firstAdminResponses = make(map[uuid.UUID]*time.Time)
	}

	var firstResponseTimes []time.Duration
	var resolutionTimes []time.Duration
	var overdueCount int64
	var activeCount int64
	var resolvedCount int64

	for _, ticket := range filteredTickets {
		// Canonical SLA: compute from status-change events (excludes waiting_user
		// time) and the first valid admin response message timestamp (SLA-F04).
		metrics := ticket.ComputeSLAMetricsFromEvents(eventsByTicket[ticket.ID], firstAdminResponses[ticket.ID])

		// First response metrics
		if metrics.FirstResponseTime != nil {
			firstResponseTimes = append(firstResponseTimes, *metrics.FirstResponseTime)
		}

		// Resolution metrics
		if metrics.ResolutionTime != nil {
			resolutionTimes = append(resolutionTimes, *metrics.ResolutionTime)
		}

		// Status counts
		if ticket.IsResolved() {
			resolvedCount++
		} else if ticket.IsOpen() || ticket.Status == supportEntity.StatusInProgress {
			activeCount++
		}

		// Overdue count
		if metrics.IsOverdue {
			overdueCount++
		}
	}

	metrics := &SLAMetricBreakdown{
		TotalCount:    int64(len(filteredTickets)),
		OverdueCount:  overdueCount,
		ActiveCount:   activeCount,
		ResolvedCount: resolvedCount,
	}

	if len(firstResponseTimes) > 0 {
		avg := s.averageDuration(firstResponseTimes)
		metrics.AvgFirstResponseTime = &avg
		p95 := s.percentileDuration(firstResponseTimes, 95)
		metrics.P95FirstResponseTime = &p95
	}

	if len(resolutionTimes) > 0 {
		avg := s.averageDuration(resolutionTimes)
		metrics.AvgResolutionTime = &avg
		p95 := s.percentileDuration(resolutionTimes, 95)
		metrics.P95ResolutionTime = &p95
	}

	if len(filteredTickets) > 0 {
		metrics.OverdueRate = float64(overdueCount) / float64(len(filteredTickets))
	}

	// Compute health status
	metrics.HealthStatus = s.computeMetricHealth(metrics.OverdueRate, metrics.AvgResolutionTime, 1*time.Hour)

	return metrics, nil
}

// computeAdminPerformance calculates enhanced per-admin SLA metrics.
func (s *SLAService) computeAdminPerformance(ctx context.Context, tx db.Tx) ([]AdminPerformanceMetrics, error) {
	// Canonical assignment lives on support_tickets.assigned_admin_id; the
	// support_admins workload pool was purged. Derive the agent set from the
	// tickets actually assigned to them.
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT assigned_admin_id
		FROM support_tickets
		WHERE assigned_admin_id IS NOT NULL
	`)
	if err != nil {
		return nil, err
	}
	var adminIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		adminIDs = append(adminIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	adminMetrics := make([]AdminPerformanceMetrics, 0, len(adminIDs))

	for _, adminID := range adminIDs {
		// Get tickets assigned to this admin
		tickets, err := s.supportRepo.ListTickets(ctx, tx, &supportRepo.TicketFilter{
			AssignedAdminID: &adminID,
		}, nil, nil, 1000)
		if err != nil {
			continue
		}

		// Batch-fetch status events for this admin's tickets
		ticketIDs := make([]uuid.UUID, len(tickets))
		for i, t := range tickets {
			ticketIDs[i] = t.ID
		}
		eventsByTicket, err := s.supportRepo.ListStatusEventsForTickets(ctx, tx, ticketIDs)
		if err != nil {
			eventsByTicket = make(map[uuid.UUID][]*supportEntity.Event)
		}

		// Batch-fetch first admin response timestamps for SLA-F04 (single
		// query, no N+1). Missing entries mean "no admin response yet".
		firstAdminResponses, err := s.supportRepo.ListFirstAdminResponsesByTicketIDs(ctx, tx, ticketIDs)
		if err != nil {
			firstAdminResponses = make(map[uuid.UUID]*time.Time)
		}

		var responseTimes []time.Duration
		var resolutionTimes []time.Duration
		var overdueCount int64
		var activeWorkload int64

		for _, ticket := range tickets {
			metrics := ticket.ComputeSLAMetricsFromEvents(eventsByTicket[ticket.ID], firstAdminResponses[ticket.ID])

			if metrics.FirstResponseTime != nil {
				responseTimes = append(responseTimes, *metrics.FirstResponseTime)
			}

			if metrics.ResolutionTime != nil {
				resolutionTimes = append(resolutionTimes, *metrics.ResolutionTime)
			}

			if metrics.IsOverdue {
				overdueCount++
			}

			// Count active workload
			if ticket.IsOpen() || ticket.Status == supportEntity.StatusInProgress {
				activeWorkload++
			}
		}

		perf := AdminPerformanceMetrics{
			AdminID:        adminID,
			HandledTickets: int64(len(tickets)),
			OverdueCount:   overdueCount,
			ActiveWorkload: activeWorkload,
		}

		if len(responseTimes) > 0 {
			avg := s.averageDuration(responseTimes)
			perf.AvgResponseTime = &avg
			p95 := s.percentileDuration(responseTimes, 95)
			perf.P95ResponseTime = &p95
		}

		if len(resolutionTimes) > 0 {
			avg := s.averageDuration(resolutionTimes)
			perf.AvgResolutionTime = &avg
			p95 := s.percentileDuration(resolutionTimes, 95)
			perf.P95ResolutionTime = &p95
		}

		if len(tickets) > 0 {
			perf.OverdueRate = float64(overdueCount) / float64(len(tickets))
		}

		// Compute health status
		perf.HealthStatus = s.computeMetricHealth(perf.OverdueRate, perf.AvgResolutionTime, 1*time.Hour)

		adminMetrics = append(adminMetrics, perf)
	}

	return adminMetrics, nil
}

// computeTrends calculates trend comparison between last 24h and previous 24h.
func (s *SLAService) computeTrends(ctx context.Context, tx db.Tx) (*TrendComparison, error) {
	now := time.Now()
	last24hStart := now.Add(-24 * time.Hour)
	previous24hStart := now.Add(-48 * time.Hour)
	previous24hEnd := last24hStart

	// Get last 24h metrics
	supportLast24h, err := s.computeSupportMetrics(ctx, tx, last24hStart, nil)
	if err != nil {
		return nil, err
	}

	// Get previous 24h metrics
	supportPrev24h, err := s.computeSupportMetrics(ctx, tx, previous24hStart, &previous24hEnd)
	if err != nil {
		return nil, err
	}

	// Calculate changes
	responseTimeChange := s.calculatePercentageChange(
		supportLast24h.AvgFirstResponseTime,
		supportPrev24h.AvgFirstResponseTime,
	)
	resolutionTimeChange := s.calculatePercentageChange(
		supportLast24h.AvgResolutionTime,
		supportPrev24h.AvgResolutionTime,
	)
	overdueRateChange := (supportLast24h.OverdueRate - supportPrev24h.OverdueRate) * 100

	return &TrendComparison{
		Last24Hours:          supportLast24h,
		Previous24Hours:      supportPrev24h,
		ResponseTimeChange:   responseTimeChange,
		ResolutionTimeChange: resolutionTimeChange,
		OverdueRateChange:    overdueRateChange,
	}, nil
}

// computeSystemHealth calculates overall system health.
func (s *SLAService) computeSystemHealth(support *SLAMetricBreakdown, admins []AdminPerformanceMetrics) SystemHealthStatus {
	score := 100.0
	issues := []string{}

	// Check support health
	if support != nil {
		if support.OverdueRate > 0.25 {
			score -= 30
			issues = append(issues, "High support overdue rate")
		} else if support.OverdueRate > 0.10 {
			score -= 15
			issues = append(issues, "Elevated support overdue rate")
		}

		if support.ActiveCount > 50 {
			score -= 20
			issues = append(issues, "High active support ticket count")
		}
	}

	// Check admin performance
	for _, admin := range admins {
		if admin.OverdueRate > 0.30 {
			score -= 10
			issues = append(issues, "Some admins with high overdue rates")
			break
		}
	}

	// Determine status
	status := "good"
	if score < 50 {
		status = "critical"
	} else if score < 80 {
		status = "warning"
	}

	if len(issues) == 0 {
		issues = []string{"All systems operating normally"}
	}

	return SystemHealthStatus{
		Status: status,
		Score:  math.Max(0, score),
		Issues: issues,
	}
}

// Helper functions

func (s *SLAService) averageDuration(durations []time.Duration) time.Duration {
	if len(durations) == 0 {
		return 0
	}
	var total time.Duration
	for _, d := range durations {
		total += d
	}
	return total / time.Duration(len(durations))
}

func (s *SLAService) percentileDuration(durations []time.Duration, percentile float64) time.Duration {
	if len(durations) == 0 {
		return 0
	}

	// Sort durations
	sorted := make([]time.Duration, len(durations))
	copy(sorted, durations)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i] < sorted[j]
	})

	// Calculate percentile index
	index := int(math.Ceil(float64(len(sorted))*percentile/100)) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}

	return sorted[index]
}

func (s *SLAService) calculatePercentageChange(current, previous *time.Duration) float64 {
	if current == nil || previous == nil || *previous == 0 {
		return 0
	}
	change := float64(*current-*previous) / float64(*previous) * 100
	return math.Round(change*100) / 100
}

func (s *SLAService) computeMetricHealth(overdueRate float64, avgResolution *time.Duration, slaTarget time.Duration) string {
	if overdueRate > 0.25 {
		return "critical"
	}
	if overdueRate > 0.10 {
		return "warning"
	}
	if avgResolution != nil && *avgResolution > slaTarget*2 {
		return "warning"
	}
	return "good"
}
