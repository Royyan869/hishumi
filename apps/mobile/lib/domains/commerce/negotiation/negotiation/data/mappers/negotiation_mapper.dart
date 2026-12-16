import '../../domain/entities/negotiation.dart';
import '../dto/negotiation_dto.dart';

/// Mapper untuk konversi API DTO → Domain Entity
///
/// **Data Layer** - mapping logic isolated here
///
/// **OWNERSHIP TRUTH:**
/// - Backend API is the single source of truth for negotiation data
/// - This mapper only converts backend response to local entity format
///
/// **FIELDS NOT IN BACKEND RESPONSE:**
/// - chatId: populated from chatRoomId context at call site
/// - forSaleName, forSaleImage: populated from UI context
/// - buyerName, buyerAvatar, sellerAvatar: populated from chat context
/// - originalPrice: not tracked by backend, populated from For Sale context
/// - offers: not provided by backend, reconstructed from chat messages
class NegotiationMapper {
  /// Convert API Response DTO to Domain Entity
  static Negotiation toEntity(
    NegotiationResponseDto dto, {
    String chatRoomId = '',
  }) {
    // Turn/actionability is a COMMERCE projection (`viewer_can_act`). The
    // former client-side reconstruction (proposal_sequence → parity →
    // lastOfferBy) was a duplicate authority and must not be reintroduced.
    return Negotiation(
      id: dto.id,
      chatId: chatRoomId.isNotEmpty ? chatRoomId : (dto.chatRoomId ?? ''),
      forSaleId: dto.forSaleId ?? dto.resourceId,
      forSaleName: '', // POPULATED SEPARATELY from UI context
      originalPrice: dto.currentPrice?.toDouble() ?? 0,
      buyerId: dto.buyerId,
      buyerName: '', // POPULATED SEPARATELY from chat context
      sellerId: dto.sellerId,
      status: NegotiationStatusExtension.fromString(dto.status),
      currentOfferPrice: dto.currentPrice?.toDouble() ?? 0,
      viewerCanAct: dto.viewerCanAct,
      round: dto.proposalSequence,
      offers: [],
      agreedPrice: dto.acceptedPrice?.toDouble(),
      createdAt: dto.createdAt,
      updatedAt: dto.updatedAt,
      completedAt: dto.acceptedAt,
      expiresAt: dto.expiresAt,
    );
  }
}
