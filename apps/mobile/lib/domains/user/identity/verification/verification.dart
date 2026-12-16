// Global User Identity Verification (KYC)
//
// One user-scoped authority: `user_verifications.status`. The same lifecycle
// is used by buyers and sellers; there is no seller-scoped verification
// module.
//
// Backend contract: GET /verification/status, POST /verification/submit,
// POST /verification/documents/upload-url.

// =============================================================================
// DATA LAYER
// =============================================================================

export 'data/remote/verification_datasource.dart'
    show
        VerificationStatusDto,
        SubmitKYCRequest,
        SubmitKYCResponse,
        VerificationDatasource;
export 'data/repositories/user_verification_repository.dart'
    show UserVerificationRepository, UserVerificationData;

// Canonical 8-state lifecycle enum — entity is the authority.
export 'domain/entities/user_verification_status.dart'
    show UserVerificationStatus, UserVerificationStatusExtension;

// =============================================================================
// PRESENTATION LAYER
// =============================================================================

export 'presentation/providers/user_verification_provider.dart'
    show
        UserVerificationFetchState,
        UserVerificationState,
        UserVerificationNotifier,
        userVerificationNotifierProvider;

// The ONE global KYC screen lives in
// `presentation/screens/user_verification_screen.dart` and is wired to the
// canonical `/settings/verification` route by ProfileModule.
