// GLOBAL KYC ROUTE CONTRACT (negative + positive).
//
// Proves:
//   * the global KYC route is registered by ProfileModule under Settings;
//   * SellerModule no longer registers any verification route;
//   * the KYC path is not seller-scoped.
import 'package:flutter_test/flutter_test.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/core/src/router/modules/profile_module.dart';
import 'package:hishumi/core/src/router/modules/seller_module.dart';
import 'package:hishumi/core/src/router/route_paths.dart';

void main() {
  test('global KYC route is registered by ProfileModule', () {
    final routes = ProfileModule().routes;
    expect(
      routes.any(
        (route) =>
            route.path == RoutePaths.userVerification &&
            route.name == RouteNames.userVerification,
      ),
      isTrue,
      reason: 'ProfileModule must own the ONE global KYC route',
    );
  });

  test('SellerModule no longer registers a verification route', () {
    final routes = SellerModule().routes;
    expect(
      routes.any((route) => route.path.contains('verification')),
      isFalse,
      reason: 'KYC is account identity, never a seller workspace route',
    );
  });

  test('global KYC path is not seller-scoped', () {
    expect(RoutePaths.userVerification, '/settings/verification');
    expect(RoutePaths.userVerification.startsWith('/seller'), isFalse);
    expect(
      RoutePaths.userVerification.contains('/verification/seller'),
      isFalse,
    );
  });
}
