import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:hishumi/core/core.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/auction_providers.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/my_bids_response_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/repositories/my_bids_repository.dart';

final myBidsProvider = FutureProvider.autoDispose
    .family<MyBidsResponseDto, String>((ref, userId) async {
      if (userId.isEmpty) {
        return const MyBidsResponseDto(items: [], activeCount: 0);
      }
      final repository = MyBidsRepository(
        ref.watch(auctionRemoteDatasourceProvider),
        ref.watch(loggerServiceProvider),
      );
      final result = await repository.getMyBids();
      return result.fold(
        (error) => throw Exception(error),
        (response) => response,
      );
    });
