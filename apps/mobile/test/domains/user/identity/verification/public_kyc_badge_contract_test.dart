// Public KYC projection — Mobile wire/mapping contract.
//
// The backend emits `is_kyc_verified` (user_verifications.status == approved)
// on public user cards and the public profile response. Mobile must parse it,
// preserve it, and fail closed on missing/null.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:hishumi/domains/chat/chat/data/dto/chat_dto.dart';
import 'package:hishumi/domains/chat/chat/data/mappers/chat_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/dto/auction_dto.dart';
import 'package:hishumi/domains/commerce/catalog/auction/data/mappers/auction_mapper.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/dto/for_sale_dto.dart';
import 'package:hishumi/domains/commerce/catalog/for_sale/data/mappers/for_sale_dto_mapper.dart';
import 'package:hishumi/domains/social/follow/data/dto/follow_api_models.dart';
import 'package:hishumi/domains/social/follow/data/mappers/follow_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/mappers/user_api_mapper.dart';
import 'package:hishumi/domains/user/profile/data/models/api/user_api_models.dart';
import 'package:hishumi/features/search/search/data/dto/search_dto.dart';
import 'package:hishumi/shared/utils/public_kyc_wire.dart';
import 'package:hishumi/shared/widgets/verified_badge.dart';

Map<String, dynamic> _profileJson({Object? kyc}) => {
  'id': 'user-1',
  'email': 'user@example.com',
  if (kyc != null) 'is_kyc_verified': kyc,
};

Map<String, dynamic> _roomJson({Object? kyc}) => {
  'id': 'room-1',
  'room_type': 'direct',
  'other_user_id': 'peer-1',
  'other_user': {
    'id': 'peer-1',
    'username': 'alice',
    'lifecycle': 'active',
    if (kyc != null) 'is_kyc_verified': kyc,
  },
  'created_at': '2026-01-01T00:00:00.000Z',
};

Map<String, dynamic> _forSaleJson({Object? kyc}) => {
  'id': 'sale-1',
  'product_id': 'product-1',
  'seller_id': 'seller-1',
  'title': 'Showa',
  'description': 'desc',
  'media_urls': <String>[],
  'price': 100000,
  'quantity': 1,
  'inventory_model': 'inventory',
  'negotiation_enabled': false,
  'visibility': 'public',
  'status': 'active',
  'created_at': '2026-01-01T00:00:00.000Z',
  'updated_at': '2026-01-01T00:00:00.000Z',
  'seller_username': 'alice',
  'for_sale': {
    'seller': {
      'user': {
        'id': 'seller-1',
        'username': 'alice',
        'lifecycle': 'active',
        if (kyc != null) 'is_kyc_verified': kyc,
      },
    },
  },
};

Map<String, dynamic> _auctionJson({Object? kyc}) => {
  'id': 'auction-1',
  'seller_id': 'seller-1',
  'title': 'Showa Auction',
  'start_price': 100000,
  'bid_increment': 10000,
  'current_bid': 100000,
  'status': 'active',
  'start_at': '2026-01-01T00:00:00.000Z',
  'end_at': '2026-01-02T00:00:00.000Z',
  'created_at': '2026-01-01T00:00:00.000Z',
  'updated_at': '2026-01-01T00:00:00.000Z',
  'seller_username': 'alice',
  'auction': {
    'seller': {
      'user': {
        'id': 'seller-1',
        'username': 'alice',
        'lifecycle': 'active',
        if (kyc != null) 'is_kyc_verified': kyc,
      },
    },
  },
};

void main() {
  group('wire parser fails closed', () {
    test('true / false / missing / nested identity', () {
      expect(publicKycVerifiedFromUserCard({'is_kyc_verified': true}), isTrue);
      expect(
        publicKycVerifiedFromUserCard({'is_kyc_verified': false}),
        isFalse,
      );
      expect(publicKycVerifiedFromUserCard(<String, dynamic>{}), isFalse);
      expect(
        publicKycVerifiedFromUserCard({'is_kyc_verified': 'true'}),
        isFalse,
      );
      expect(
        publicKycVerifiedFromProfileEnvelope({'is_kyc_verified': true}),
        isTrue,
      );
      expect(
        publicKycVerifiedFromProfileEnvelope({
          'identity': {'is_kyc_verified': true},
        }),
        isTrue,
      );
      expect(
        publicKycVerifiedFromProfileEnvelope(<String, dynamic>{}),
        isFalse,
      );
    });
  });

  group('public profile', () {
    test('true is parsed and mapped to AuthUser', () {
      final response = UserApiResponse.fromJson(_profileJson(kyc: true));
      expect(response.isKycVerified, isTrue);
      expect(UserApiMapper.toAuthUser(response).isKycVerified, isTrue);
    });

    test('false / missing is false', () {
      expect(
        UserApiResponse.fromJson(_profileJson(kyc: false)).isKycVerified,
        isFalse,
      );
      expect(UserApiResponse.fromJson(_profileJson()).isKycVerified, isFalse);
    });
  });

  group('chat participant card', () {
    test('true is parsed through DTO + mapper', () {
      final dto = ChatDto.fromJson(_roomJson(kyc: true));
      expect(dto.participantKycVerified['peer-1'], isTrue);
      final chat = ChatMapper.toDomain(dto);
      expect(chat.getOtherParticipantKycVerified('me'), isTrue);
    });

    test('false/missing is false', () {
      final dto = ChatDto.fromJson(_roomJson());
      expect(dto.participantKycVerified['peer-1'], isNot(true));
      expect(
        ChatMapper.toDomain(dto).getOtherParticipantKycVerified('me'),
        false,
      );
    });
  });

  group('commerce seller/bidder cards', () {
    test('ForSale seller true is parsed through DTO + entity', () {
      final dto = ForSaleResponseDto.fromJson(_forSaleJson(kyc: true));
      expect(dto.sellerIsKycVerified, isTrue);
      expect(ForSaleDtoMapper.toEntity(dto).sellerIsKycVerified, isTrue);
    });

    test('ForSale seller missing is false', () {
      final dto = ForSaleResponseDto.fromJson(_forSaleJson());
      expect(dto.sellerIsKycVerified, isFalse);
    });

    test('Auction seller true is parsed through DTO + entity', () {
      final dto = AuctionDto.fromJson(_auctionJson(kyc: true));
      expect(dto.sellerIsKycVerified, isTrue);
      expect(AuctionMapper.toEntity(dto).sellerIsKycVerified, isTrue);
    });

    test('Auction seller missing is false', () {
      final dto = AuctionDto.fromJson(_auctionJson());
      expect(dto.sellerIsKycVerified, isFalse);
    });

    test('Auction bidder true is parsed through DTO + entity', () {
      final dto = BidDto.fromJson({
        'id': 'bid-1',
        'auction_id': 'auction-1',
        'bidder_id': 'bidder-1',
        'amount': 150000,
        'created_at': '2026-01-01T00:00:00.000Z',
        'bidder': {
          'id': 'bidder-1',
          'username': 'bob',
          'is_kyc_verified': true,
        },
      });
      expect(dto.bidder?.isKycVerified, isTrue);
      final bid = AuctionMapper.toBidEntity(dto);
      expect(bid.bidderIsKycVerified, isTrue);
    });
  });

  group('follow + search user cards', () {
    test('follow card true is parsed through DTO + entity', () {
      final dto = FollowListUserCardDto.fromJson({
        'id': 'user-1',
        'username': 'alice',
        'is_kyc_verified': true,
      });
      expect(dto.isKycVerified, isTrue);
      expect(FollowApiMapper.fromFollowListCard(dto).isKycVerified, isTrue);
    });

    test('search user true is parsed', () {
      final dto = UserSearchResultDto.fromJson({
        'id': 'user-1',
        'username': 'alice',
        'is_kyc_verified': true,
      });
      expect(dto.isKycVerified, isTrue);
      expect(dto.toUserSearch().isKycVerified, isTrue);
    });

    test('search user missing is false', () {
      final dto = UserSearchResultDto.fromJson({
        'id': 'user-1',
        'username': 'alice',
      });
      expect(dto.isKycVerified, isFalse);
    });
  });

  testWidgets('VerifiedBadge renders the canonical glyph only when built', (
    tester,
  ) async {
    await tester.pumpWidget(
      const MaterialApp(home: Scaffold(body: VerifiedBadge())),
    );
    expect(find.byIcon(Icons.verified), findsOneWidget);
  });
}
