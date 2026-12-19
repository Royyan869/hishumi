package serverboot

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type lifecycleFakeWorker struct {
	name   string
	starts *[]string
	stops  *[]string
}

func (w *lifecycleFakeWorker) Start() {
	*w.starts = append(*w.starts, w.name)
}

func (w *lifecycleFakeWorker) Stop() {
	*w.stops = append(*w.stops, w.name)
}

func (w *lifecycleFakeWorker) IsRunning() bool { return false }

func TestStartWorkersAndStopWorkers_PreserveOrders_RetainRecords_Idempotent(t *testing.T) {
	var starts []string
	var stops []string
	a := &lifecycleFakeWorker{name: "a", starts: &starts, stops: &stops}
	b := &lifecycleFakeWorker{name: "b", starts: &starts, stops: &stops}
	c := &lifecycleFakeWorker{name: "c", starts: &starts, stops: &stops}

	// Registration order = startup order: a, b, c.
	// stopOrder = shutdown order: c (1), a (2), b (3).
	deps := &Dependencies{
		workerLifecycle: []workerLifecycleEntry{
			{worker: a, start: a.Start, stopOrder: 2},
			{worker: b, start: b.Start, stopOrder: 3},
			{worker: c, start: c.Start, stopOrder: 1},
		},
	}

	StartWorkers(deps)
	StartWorkers(deps) // idempotent: no duplicate starts
	if got := strings.Join(starts, ","); got != "a,b,c" {
		t.Fatalf("start order = %q, want a,b,c", got)
	}

	// Lifecycle records must remain retained after StartWorkers for shutdown.
	if len(deps.workerLifecycle) != 3 {
		t.Fatalf("workerLifecycle length = %d, want 3", len(deps.workerLifecycle))
	}

	StopWorkers(deps)
	StopWorkers(deps) // idempotent: no duplicate stops
	if got := strings.Join(stops, ","); got != "c,a,b" {
		t.Fatalf("stop order = %q, want c,a,b", got)
	}
	for i, entry := range deps.workerLifecycle {
		if !entry.started || !entry.stopped {
			t.Fatalf("entry %d lifecycle state = started:%v stopped:%v, want started+stopped", i, entry.started, entry.stopped)
		}
	}
	// A later StartWorkers call must remain a no-op after shutdown (single-run lifecycle).
	StartWorkers(deps)
	if got := strings.Join(starts, ","); got != "a,b,c" {
		t.Fatalf("starts after shutdown = %q, want a,b,c (no restart)", got)
	}
}

func TestStopWorkers_SafeBeforeStart_Nil_Unstarted_NilWorker(t *testing.T) {
	StopWorkers(nil)

	var starts []string
	var stops []string
	w := &lifecycleFakeWorker{name: "w", starts: &starts, stops: &stops}
	deps := &Dependencies{
		workerLifecycle: []workerLifecycleEntry{
			{worker: w, start: w.Start, stopOrder: 1},
		},
	}

	// Never started: StopWorkers must not call Stop on unstarted workers.
	StopWorkers(deps)
	if len(stops) != 0 {
		t.Fatalf("stops before StartWorkers = %v, want none", stops)
	}

	StartWorkers(deps)
	if len(starts) != 1 {
		t.Fatalf("starts = %v, want one start", starts)
	}
	StopWorkers(deps)
	if len(stops) != 1 || stops[0] != "w" {
		t.Fatalf("stops = %v, want [w]", stops)
	}

	// A nil worker guard must not panic when an entry is marked started.
	nilWorkerDeps := &Dependencies{
		workerLifecycle: []workerLifecycleEntry{
			{worker: nil, start: func() {}, stopOrder: 1},
		},
	}
	StartWorkers(nilWorkerDeps)
	StopWorkers(nilWorkerDeps)
}

func TestWorkerLifecycle_SingleAuthoritySourceContract(t *testing.T) {
	depsSrcBytes, err := os.ReadFile("dependencies.go")
	if err != nil {
		t.Fatalf("read dependencies.go: %v", err)
	}
	mainSrcBytes, err := os.ReadFile("../../cmd/core_server/main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	corpusSrcBytes, err := os.ReadFile("../../cmd/corpus_driver/main.go")
	if err != nil {
		t.Fatalf("read corpus_driver main.go: %v", err)
	}
	depsSrc := string(depsSrcBytes)
	mainSrc := string(mainSrcBytes)
	corpusSrc := string(corpusSrcBytes)

	if !strings.Contains(corpusSrc, "serverboot.InitServices(") {
		t.Fatal("corpus_driver must continue to call serverboot.InitServices")
	}
	if strings.Contains(corpusSrc, "StartWorkers(") || strings.Contains(corpusSrc, "StopWorkers(") {
		t.Fatal("corpus_driver must remain construction-only (no StartWorkers/StopWorkers calls)")
	}

	if strings.Contains(depsSrc, "workerStartups") {
		t.Fatal("dependencies.go must not contain legacy workerStartups authority")
	}
	if strings.Contains(mainSrc, "serverboot.StopWorkers(deps)") != true {
		t.Fatal("main.go must call serverboot.StopWorkers(deps)")
	}
	if got := strings.Count(mainSrc, "serverboot.StopWorkers(deps)"); got != 1 {
		t.Fatalf("serverboot.StopWorkers(deps) call count = %d, want 1", got)
	}
	if regexp.MustCompile(`deps\.[A-Za-z0-9_]+\.IsRunning\(`).MatchString(mainSrc) {
		t.Fatal("main.go still contains per-worker IsRunning() shutdown guards")
	}
	if regexp.MustCompile(`deps\.[A-Za-z0-9_]+\.Stop\(`).MatchString(mainSrc) {
		t.Fatal("main.go still contains per-worker Stop() shutdown calls")
	}

	stopIdx := strings.Index(mainSrc, "serverboot.StopWorkers(deps)")
	rateIdx := strings.Index(mainSrc, "rateLimiter.Stop()")
	serverIdx := strings.Index(mainSrc, "srv.Shutdown(ctx)")
	if stopIdx < 0 || rateIdx < 0 || serverIdx < 0 || !(stopIdx < rateIdx && rateIdx < serverIdx) {
		t.Fatal("shutdown sequence must remain StopWorkers -> rateLimiter.Stop -> srv.Shutdown")
	}

	callRe := regexp.MustCompile(`addWorkerLifecycle\(&workerLifecycle, (\w+), (\d+), func\(\) \{`)
	calls := callRe.FindAllStringSubmatch(depsSrc, -1)
	if len(calls) != 44 {
		t.Fatalf("workerLifecycle registrations = %d, want 44", len(calls))
	}

	expectedStartOrder := []string{
		"negotiationExpireWorker",
		"innerSweeper",
		"innerSubscriber",
		"paymentExpiryWorker",
		"orderPaymentTimeoutWorker",
		"orderAutoCompleteWorker",
		"outboxWorker",
		"pushRetryWorker",
		"notificationCleanupWorker",
		"idempotencyCleanupWorker",
		"chatMediaCleanupWorker",
		"postTrashPurgeWorker",
		"mediaReadinessWorker",
		"orderOverdueReminderWorker",
		"slaEscalationWorker",
		"projectionWorker",
		"auctionStartWorker",
		"auctionEndWorker",
		"auctionSettlementWorker",
		"sellerSubscriptionExpiryWorker",
		"outboxArchivalWorker",
		"orderOverdueCancelWorker",
		"subscriptionReconciliationWorker",
		"paymentDiscoveryWorker",
		"rec6RefundDispatchWorker",
		"withdrawalMonitoringWorker",
		"sellerReputationRecomputeWorker",
		"payoutWorker",
		"payoutReconciliationWorker",
		"sellerStoreImageReconciliationWorker",
		"mediaOrphanReconciliationWorker",
		"ratingInvalidationWorker",
		"promotionFinalizationWorker",
		"searchUsersReconcileWorker",
		"searchForSaleReconcileWorker",
		"searchAuctionsReconcileWorker",
		"alertDetectionWorker",
		"escrowIntegrityWorker",
		"totalMoneyInvariantWorker",
		"reconciliationWorker",
		"resolutionTimeoutWorker",
		"checkoutRecoveryWorker",
		"promotionFundingRecoveryWorker",
		"promotionQualificationRecoveryWorker",
	}
	expectedStopOrder := map[string]int{
		"paymentExpiryWorker":                  1,
		"orderPaymentTimeoutWorker":            2,
		"paymentDiscoveryWorker":               3,
		"reconciliationWorker":                 4,
		"payoutWorker":                         5,
		"payoutReconciliationWorker":           6,
		"rec6RefundDispatchWorker":             7,
		"orderAutoCompleteWorker":              8,
		"orderOverdueCancelWorker":             9,
		"orderOverdueReminderWorker":           10,
		"negotiationExpireWorker":              11,
		"slaEscalationWorker":                  12,
		"alertDetectionWorker":                 13,
		"resolutionTimeoutWorker":              14,
		"sellerSubscriptionExpiryWorker":       15,
		"subscriptionReconciliationWorker":     16,
		"sellerReputationRecomputeWorker":      17,
		"outboxWorker":                         18,
		"outboxArchivalWorker":                 19,
		"projectionWorker":                     20,
		"auctionStartWorker":                   21,
		"searchUsersReconcileWorker":           22,
		"searchForSaleReconcileWorker":         23,
		"searchAuctionsReconcileWorker":        24,
		"auctionEndWorker":                     25,
		"auctionSettlementWorker":              26,
		"escrowIntegrityWorker":                27,
		"totalMoneyInvariantWorker":            28,
		"innerSweeper":                         29,
		"innerSubscriber":                      30,
		"sellerStoreImageReconciliationWorker": 31,
		"withdrawalMonitoringWorker":           32,
		"pushRetryWorker":                      33,
		"notificationCleanupWorker":            34,
		"chatMediaCleanupWorker":               35,
		"mediaReadinessWorker":                 36,
		"mediaOrphanReconciliationWorker":      37,
		"idempotencyCleanupWorker":             38,
		"ratingInvalidationWorker":             39,
		"promotionFinalizationWorker":          40,
		"postTrashPurgeWorker":                 41,
		"checkoutRecoveryWorker":               42,
		"promotionFundingRecoveryWorker":       43,
		"promotionQualificationRecoveryWorker": 44,
	}

	seenStopOrders := map[int]string{}
	for i, call := range calls {
		workerName := call[1]
		if workerName != expectedStartOrder[i] {
			t.Fatalf("registration[%d] = %q, want %q (startup order changed)", i, workerName, expectedStartOrder[i])
		}
		order, convErr := strconv.Atoi(call[2])
		if convErr != nil {
			t.Fatalf("stopOrder parse for %s: %v", workerName, convErr)
		}
		if want := expectedStopOrder[workerName]; order != want {
			t.Fatalf("stopOrder for %s = %d, want %d (shutdown order changed)", workerName, order, want)
		}
		if prev, ok := seenStopOrders[order]; ok {
			t.Fatalf("duplicate stopOrder %d for %s and %s", order, prev, workerName)
		}
		seenStopOrders[order] = workerName
	}
	if len(seenStopOrders) != 44 {
		t.Fatalf("unique stopOrders = %d, want 44", len(seenStopOrders))
	}

	// SystemMonitoringWorker stays disabled: no lifecycle registration and no active Start call.
	if strings.Contains(depsSrc, "addWorkerLifecycle(&workerLifecycle, systemMonitoringWorker") {
		t.Fatal("SystemMonitoringWorker must not be registered in workerLifecycle")
	}
	for lineNo, line := range strings.Split(depsSrc, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		if strings.Contains(trimmed, "systemMonitoringWorker.Start()") {
			t.Fatalf("dependencies.go:%d activates SystemMonitoringWorker.Start()", lineNo+1)
		}
	}
	if !strings.Contains(depsSrc, "worker.NewSystemMonitoringWorker(") || !strings.Contains(depsSrc, "SystemMonitoringWorker: systemMonitoringWorker") && !strings.Contains(depsSrc, "SystemMonitoringWorker:               systemMonitoringWorker") {
		t.Fatal("SystemMonitoringWorker construction and Dependencies field must remain present")
	}
	if !strings.Contains(depsSrc, "// TEMPORARILY DISABLED: systemMonitoringWorker.Start()") {
		t.Fatal("SystemMonitoringWorker disabled marker comment must remain")
	}
	if !strings.Contains(depsSrc, "addWorkerLifecycle(&workerLifecycle, sellerReputationRecomputeWorker, 17, func() {") {
		t.Fatal("SellerReputationRecomputeWorker must be registered in workerLifecycle")
	}
}
