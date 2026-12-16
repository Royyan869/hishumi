/// Simple For Sale pager for CommerceResourcePicker.
///
/// Provides paginated access to seller's ForSales with load-more,
/// retry, and dedup semantics. Mirrors SellerAuctionsPagerController pattern.
library;

import 'dart:async';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/domain/domain.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_controller.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/presentation/providers/for_sale_providers.dart';

final sellerForSalePagerProvider =
    NotifierProvider.autoDispose<
      SellerForSalePagerController,
      SellerForSalePagerState
    >(SellerForSalePagerController.new);

class SellerForSalePagerState {
  final List<ForSale> items;
  final bool hasMore;
  final bool isInitialLoading;
  final bool isLoadingMore;
  final bool hasInitialError;
  final bool hasLoadMoreError;
  final String? ownerId;
  final int pageSize;

  const SellerForSalePagerState({
    required this.items,
    required this.hasMore,
    required this.isInitialLoading,
    required this.isLoadingMore,
    required this.hasInitialError,
    required this.hasLoadMoreError,
    required this.ownerId,
    required this.pageSize,
  });

  factory SellerForSalePagerState.initial({
    required String? ownerId,
    int pageSize = 20,
  }) {
    return SellerForSalePagerState(
      items: const [],
      hasMore: true,
      isInitialLoading: ownerId != null,
      isLoadingMore: false,
      hasInitialError: false,
      hasLoadMoreError: false,
      ownerId: ownerId,
      pageSize: pageSize,
    );
  }

  SellerForSalePagerState copyWith({
    List<ForSale>? items,
    bool? hasMore,
    bool? isInitialLoading,
    bool? isLoadingMore,
    bool? hasInitialError,
    bool? hasLoadMoreError,
    String? ownerId,
    int? pageSize,
    bool clearInitialError = false,
    bool clearLoadMoreError = false,
  }) {
    return SellerForSalePagerState(
      items: items ?? this.items,
      hasMore: hasMore ?? this.hasMore,
      isInitialLoading: isInitialLoading ?? this.isInitialLoading,
      isLoadingMore: isLoadingMore ?? this.isLoadingMore,
      hasInitialError: clearInitialError
          ? false
          : (hasInitialError ?? this.hasInitialError),
      hasLoadMoreError: clearLoadMoreError
          ? false
          : (hasLoadMoreError ?? this.hasLoadMoreError),
      ownerId: ownerId ?? this.ownerId,
      pageSize: pageSize ?? this.pageSize,
    );
  }
}

class SellerForSalePagerController extends Notifier<SellerForSalePagerState> {
  int _nextPage = 1;
  int _activeToken = 0;

  ForSaleController get _controller => ref.read(forSaleControllerProvider);

  @override
  SellerForSalePagerState build() {
    final authState = ref.watch(authControllerProvider);
    final user = switch (authState) {
      AuthStateAuthenticated(:final user) => user,
      _ => null,
    };
    final ownerId = user?.id;
    if (ownerId == null) return SellerForSalePagerState.initial(ownerId: null);
    unawaited(Future.microtask(loadInitial));
    return SellerForSalePagerState.initial(ownerId: ownerId);
  }

  Future<void> loadInitial() async {
    final ownerId = state.ownerId;
    if (ownerId == null) return;
    state = state.copyWith(isInitialLoading: true, clearInitialError: true);
    await _fetch(1, replaceExisting: true);
  }

  Future<void> loadMore() async {
    if (!state.hasMore || state.isLoadingMore || state.isInitialLoading) return;
    state = state.copyWith(isLoadingMore: true, clearLoadMoreError: true);
    await _fetch(_nextPage, replaceExisting: false);
  }

  Future<void> retryInitial() => loadInitial();
  Future<void> retryLoadMore() => loadMore();
  Future<void> refresh() async {
    _nextPage = 1;
    state = state.copyWith(
      hasMore: true,
      isInitialLoading: true,
      clearInitialError: true,
    );
    await _fetch(1, replaceExisting: true);
  }

  Future<void> _fetch(int page, {required bool replaceExisting}) async {
    final ownerId = state.ownerId;
    if (ownerId == null) return;
    final token = ++_activeToken;
    final snapshot = List<ForSale>.from(state.items);

    final result = await _controller.getSellerForSales(
      ownerId,
      page: page,
      pageSize: state.pageSize,
    );
    if (!ref.mounted || token != _activeToken) return;

    if (result.isError) {
      if (replaceExisting) {
        state = state.copyWith(
          items: snapshot,
          isInitialLoading: false,
          isLoadingMore: false,
          hasInitialError: true,
        );
      } else {
        state = state.copyWith(
          items: snapshot,
          isLoadingMore: false,
          hasLoadMoreError: true,
        );
      }
      return;
    }

    final incoming = _dedupe(result.data!);
    final merged = replaceExisting ? incoming : _merge(snapshot, incoming);
    final hasMore = incoming.length >= state.pageSize;
    _nextPage = page + 1;

    state = state.copyWith(
      items: merged,
      hasMore: hasMore,
      isInitialLoading: false,
      isLoadingMore: false,
      clearInitialError: true,
      clearLoadMoreError: true,
    );
  }

  List<ForSale> _dedupe(List<ForSale> items) {
    final seen = <String>{};
    return items.where((l) => seen.add(l.forSaleId)).toList();
  }

  List<ForSale> _merge(List<ForSale> existing, List<ForSale> incoming) {
    final seen = existing.map((l) => l.forSaleId).toSet();
    return [...existing, ...incoming.where((l) => seen.add(l.forSaleId))];
  }
}
