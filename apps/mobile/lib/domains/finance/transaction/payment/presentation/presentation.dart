/// Payment Presentation Layer
///
/// Dumb UI widgets and screens.
/// Only render state and delegate actions to Notifiers.
library;

// Widgets
export 'widgets/payment_method_picker_sheet.dart';

// Payment initiation (PAYMENT INITIATION FLOW)
export 'providers/payment_initiation_notifier.dart'
    show
        InitiatePaymentRequest,
        PaymentInitiationNotifier,
        paymentInitiationProvider;
export 'providers/payment_initiation_state.dart';
export 'providers/payment_providers.dart' show paymentRepositoryProvider;

// PASS_18V: canonical payment method + backend-calculated fee (checkout flow)
export '../domain/entities/payment.dart'
    show
        PaymentMethodOption,
        PreOrderPaymentMethodOption,
        PreOrderPaymentPricing;
