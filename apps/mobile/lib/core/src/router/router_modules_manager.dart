import 'package:hishumi/core/src/router/modules/base_module.dart';
import 'package:hishumi/core/src/router/modules/onboarding_module.dart';
import 'package:hishumi/core/src/router/modules/auth_module.dart';
import 'package:hishumi/core/src/router/modules/home_module.dart';
import 'package:hishumi/core/src/router/modules/profile_module.dart';
import 'package:hishumi/core/src/router/modules/chat_module.dart';
import 'package:hishumi/core/src/router/modules/post_module.dart';
import 'package:hishumi/core/src/router/modules/auction_module.dart';
import 'package:hishumi/core/src/router/modules/order_module.dart';
import 'package:hishumi/core/src/router/modules/search_module.dart';
import 'package:hishumi/core/src/router/modules/report_module.dart';
import 'package:hishumi/core/src/router/modules/support_module.dart';
import 'package:hishumi/core/src/router/modules/saved_item_module.dart';
import 'package:hishumi/core/src/router/modules/seller_module.dart';
import 'package:hishumi/core/src/router/modules/for_sale_module.dart';
import 'package:hishumi/domains/commerce/transaction/checkout/presentation/checkout_router_module.dart';
import 'package:go_router/go_router.dart';

class RouterModulesManager {
  /// List module yang digunakan aplikasi
  ///
  /// Setiap module bertanggung jawab atas routes dan dependencies mereka sendiri.
  /// Untuk menambah module baru, tambahkan instance ke list ini.
  final List<BaseModule> _modules = [
    OnboardingModule(), // Splash & Welcome screens
    AuthModule(), // Authentication related routes
    HomeModule(), // Home/Dashboard routes
    ProfileModule(), // Profile related routes (includes seller dashboard)
    PostModule(), // Social Post (universal composer and detail)
    ChatModule(), // Chat & messaging functionality
    AuctionModule(), // Auction management
    OrderModule(), // Order management (buyer & seller)
    SearchModule(), // Global & hybrid search functionality
    ReportModule(), // User reports
    SupportModule(), // Customer support & help
    SavedItemModule(), // Unified saved items (saved For Sale items + watched auctions)
    SellerModule(), // Seller dashboard & management
    ForSaleModule(), // For Sale commerce
    CheckoutModule(), // Direct buy checkout flow
  ];

  /// Initialize all modules
  Future<void> initializeModules() async {
    // Initialize all modules and register their dependencies
    for (final module in _modules) {
      await module.initialize();
    }
  }

  /// Build consolidated routes from all modules
  List<GoRoute> buildRoutes() {
    final allRoutes = <GoRoute>[];

    // Collect routes from all modules
    for (final module in _modules) {
      final moduleRoutes = module.routes;
      allRoutes.addAll(moduleRoutes);
    }

    return allRoutes;
  }

  /// Dispose all modules
  void dispose() {
    for (final module in _modules) {
      module.dispose();
    }
  }
}
