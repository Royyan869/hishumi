import 'package:go_router/go_router.dart';

import '../route_paths.dart';
import 'base_module.dart';

// Import Search screens from search_refactor module
import 'package:hishumi/features/search/search/search.dart';

/// Canonical `type` query-param → starting Search tab.
///
/// The dedicated Search screen is the Global Search destination: Home passes
/// no type (Global → All). Marketplace suggestions submit inline to their own
/// Commerce Search domain and never navigate here — `type` only seeds the tab
/// for scoped Global Search entries. Unknown/absent values fall back to the
/// All/global default — never an error.
SearchResultType? searchInitialTypeFromParam(String? raw) {
  switch (raw) {
    case 'for-sale':
    case 'forSale':
    case 'for_sale':
      return SearchResultType.forSale;
    case 'auction':
      return SearchResultType.auction;
    case 'user':
      return SearchResultType.user;
    case 'post':
      return SearchResultType.post;
    default:
      return null;
  }
}

/// Search module routing implementation.
class SearchModule extends BaseModule {
  @override
  String get moduleName => 'SearchModule';

  @override
  List<GoRoute> get routes => [
    GoRoute(
      path: RoutePaths.search,
      name: RouteNames.search,
      builder: (context, state) {
        final params = state.uri.queryParameters;
        return SearchResultsScreen(
          query: params['q'] ?? '',
          initialType: searchInitialTypeFromParam(params['type']),
        );
      },
    ),
  ];

  @override
  Future<void> initialize() async {
    // search_refactor uses Riverpod providers - no manual DI needed
  }

  @override
  void registerRoutes(List<GoRoute> mainRoutes) {
    mainRoutes.addAll(routes);
  }

  @override
  void dispose() {
    // Riverpod handles cleanup automatically
  }
}
