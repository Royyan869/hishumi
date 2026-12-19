import { Routes, Route } from 'react-router-dom'
import { MainLayout } from '@/components/layout/MainLayout'
import { RequireCapability } from '@/components/auth/RequireCapability'
import { LoginPage } from '@/pages/LoginPage'
import { DashboardPage } from '@/pages/DashboardPage'
import { OrdersPage } from '@/pages/OrdersPage'
import { ResolutionCasesPage } from '@/pages/ResolutionCasesPage'
import { ResolutionCaseWorkspacePage } from '@/pages/ResolutionCaseWorkspacePage'
import { GovernanceCasesPage } from '@/pages/GovernanceCasesPage'
import { GovernanceCaseDetailPage } from '@/pages/GovernanceCaseDetailPage'
import { AppealsPage } from '@/pages/AppealsPage'
import { WarningsPage } from '@/pages/WarningsPage'
import { WithdrawalsPage } from '@/pages/WithdrawalsPage'
import { UsersPage } from '@/pages/UsersPage'
import { AdminsPage } from '@/pages/AdminsPage'
import { AdminDetailPage } from '@/pages/AdminDetailPage'
import { AuditLogsPage } from '@/pages/AuditLogsPage'
import { SupportTicketsPage } from '@/pages/SupportTicketsPage'
import { SupportTicketDetailPage } from '@/pages/SupportTicketDetailPage'
import { SupportTemplatesPage } from '@/pages/SupportTemplatesPage'
import { SLADashboardPage } from '@/pages/SLADashboardPage'
import { UserVerificationsPage } from '@/pages/UserVerificationsPage'
import { AlertsPage } from '@/pages/AlertsPage'
import { FailedDeliveriesPage } from '@/pages/FailedDeliveriesPage'
import { OutboxDeadLettersPage } from '@/pages/OutboxDeadLettersPage'
import { FinanceVerifierPage } from '@/pages/FinanceVerifierPage'
import { FinanceLedgerPage } from '@/pages/FinanceLedgerPage'
import { FinanceReconciliationPage } from '@/pages/FinanceReconciliationPage'
import { AuctionEmergencyCancelPage } from '@/pages/AuctionEmergencyCancelPage'
import { PayoutWhitelistAuditPage } from '@/pages/PayoutWhitelistAuditPage'
import { PlatformConfigPage } from '@/pages/PlatformConfigPage'
import { PromotionMonitoringPage } from '@/pages/PromotionMonitoringPage'
import { PaymentMethodsPage } from '@/pages/PaymentMethodsPage'
import { SupportOverviewPage } from '@/pages/SupportOverviewPage'
import { PromotionReviewsPage } from '@/pages/PromotionReviewsPage'
import { ProfilePage } from '@/pages/ProfilePage'
import { AdminInboxPage } from '@/pages/AdminInboxPage'

function App() {
  return (
    <Routes>
      {/* Public Routes */}
      <Route path="/login" element={<LoginPage />} />

      {/* Protected Routes (Admin Only) */}
      <Route element={<MainLayout />}>
        <Route path="/profile" element={<ProfilePage />} />
        {/* Admin Work Inbox: scoped to the authenticated admin, no domain
            capability required — each work-item detail route keeps its own
            capability gate. */}
        <Route path="/inbox" element={<AdminInboxPage />} />
        <Route
          path="/"
          element={
            <RequireCapability cap="governance.dashboard.view">
              <DashboardPage />
            </RequireCapability>
          }
        />
        <Route
          path="/orders"
          element={
            <RequireCapability cap="order.read">
              <OrdersPage />
            </RequireCapability>
          }
        />
        <Route
          path="/resolution-cases"
          element={
            <RequireCapability cap="finance.resolution.manage">
              <ResolutionCasesPage />
            </RequireCapability>
          }
        />
        <Route
          path="/resolution-cases/:id"
          element={
            <RequireCapability cap="finance.resolution.manage">
              <ResolutionCaseWorkspacePage />
            </RequireCapability>
          }
        />
        <Route
          path="/finance/withdrawals"
          element={
            <RequireCapability cap="finance.withdraw.read">
              <WithdrawalsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/moderation/cases"
          element={
            <RequireCapability cap="moderation.case.read">
              <GovernanceCasesPage />
            </RequireCapability>
          }
        />
        <Route
          path="/moderation/cases/:id"
          element={
            <RequireCapability cap="moderation.case.read">
              <GovernanceCaseDetailPage />
            </RequireCapability>
          }
        />
        <Route
          path="/moderation/appeals"
          element={
            <RequireCapability cap="moderation.appeal.read">
              <AppealsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/moderation/warnings"
          element={
            <RequireCapability cap="moderation.case.read">
              <WarningsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/users"
          element={
            <RequireCapability cap="governance.user.read">
              <UsersPage />
            </RequireCapability>
          }
        />
        <Route
          path="/users/admins"
          element={
            <RequireCapability cap="governance.user.read">
              <AdminsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/users/admins/:id"
          element={
            <RequireCapability cap="governance.user.read">
              <AdminDetailPage />
            </RequireCapability>
          }
        />
        <Route
          path="/audit-logs"
          element={
            <RequireCapability cap="governance.audit.read">
              <AuditLogsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/support/overview"
          element={
            <RequireCapability cap="support.admin.read">
              <SupportOverviewPage />
            </RequireCapability>
          }
        />
        <Route
          path="/support/tickets"
          element={
            <RequireCapability cap="support.ticket.read">
              <SupportTicketsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/support/tickets/:id"
          element={
            <RequireCapability cap="support.ticket.read">
              <SupportTicketDetailPage />
            </RequireCapability>
          }
        />
        <Route
          path="/support/templates"
          element={
            <RequireCapability cap="support.ticket.read">
              <SupportTemplatesPage />
            </RequireCapability>
          }
        />
        <Route
          path="/analytics/sla"
          element={
            <RequireCapability cap="governance.dashboard.view">
              <SLADashboardPage />
            </RequireCapability>
          }
        />
        <Route
          path="/users/verifications"
          element={
            <RequireCapability cap="seller.verification.review">
              <UserVerificationsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/alerts"
          element={
            <RequireCapability cap="governance.alert.read">
              <AlertsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/notifications/failed-deliveries"
          element={
            <RequireCapability cap="governance.dashboard.view">
              <FailedDeliveriesPage />
            </RequireCapability>
          }
        />
        <Route
          path="/operations/outbox-dead-letters"
          element={
            <RequireCapability cap="governance.outbox.replay">
              <OutboxDeadLettersPage />
            </RequireCapability>
          }
        />
        <Route
          path="/finance/verifier"
          element={
            <RequireCapability cap="finance.withdraw.read">
              <FinanceVerifierPage />
            </RequireCapability>
          }
        />
        <Route
          path="/finance/ledger"
          element={
            <RequireCapability cap="finance.withdraw.read">
              <FinanceLedgerPage />
            </RequireCapability>
          }
        />
        <Route
          path="/finance/reconciliation"
          element={
            <RequireCapability cap="finance.withdraw.read">
              <FinanceReconciliationPage />
            </RequireCapability>
          }
        />
        <Route
          path="/governance/auction-cancel"
          element={
            <RequireCapability cap="governance.auction.cancel">
              <AuctionEmergencyCancelPage />
            </RequireCapability>
          }
        />
        <Route
          path="/payouts/whitelist-audit"
          element={
            <RequireCapability cap="finance.payout_whitelist_audit.read">
              <PayoutWhitelistAuditPage />
            </RequireCapability>
          }
        />
        <Route
          path="/platform/config"
          element={
            <RequireCapability cap="config.view">
              <PlatformConfigPage />
            </RequireCapability>
          }
        />
        <Route
          path="/platform/payment-methods"
          element={
            <RequireCapability cap="finance.payment_method.view">
              <PaymentMethodsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/promotions/reviews"
          element={
            <RequireCapability cap="promotion.contract.review">
              <PromotionReviewsPage />
            </RequireCapability>
          }
        />
        <Route
          path="/promotions/monitoring"
          element={
            <RequireCapability cap="finance.withdraw.read">
              <PromotionMonitoringPage />
            </RequireCapability>
          }
        />
      </Route>
    </Routes>
  )
}

export default App
